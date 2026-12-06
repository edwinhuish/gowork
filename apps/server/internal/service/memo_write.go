package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/authz"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
)

// 备忘写端点（契约 6i.1，Node routes/workspace.ts:1085-1219）。
// 备忘是个人数据：查不到、非本人或已进回收站都按 404「备忘录不存在」
// （回收站端点用「已删除备忘录不存在」）。
const (
	memoNotFoundMsg        = "备忘录不存在"
	memoTrashedNotFoundMsg = "已删除备忘录不存在"
	memoDealNotFoundMsg    = "关联商机不存在或无权访问"
	memoDealMismatchMsg    = "关联客户与商机不一致"
	memoCustNotFoundMsg    = "关联客户不存在或无权访问"
)

// Create 新建备忘：title 必填；category 缺省「客户备忘」；dealId/customerId 引用校验
// （挂商机时 customerId 归一为 deal.customerId，两轮校验同计划任务但无公池检查）。
func (s *memoService) Create(ctx context.Context, actor *ctxs.Principal, req dto.MemoCreateRequest) (*dto.MemoCreateResponse, error) {
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return nil, err
	}
	teamID := actor.TeamID()
	if teamID == "" {
		return nil, errs.ErrForbidden
	}

	customerID, dealID, err := s.resolveMemoRefs(ctx, actor,
		derefString(req.CustomerID), derefString(req.DealID))
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	m := &model.Memo{
		ID:         fmt.Sprintf("m_%d", now.UnixMilli()),
		Title:      req.Title,
		Content:    req.Content,
		Category:   ptrStrNonEmpty(firstNonEmpty(derefString(req.Category), "客户备忘")),
		Tags:       req.Tags,
		CustomerID: customerID,
		DealID:     dealID,
		Pinned:     boolToIntPtr(derefBool(req.Pinned)),
		Archived:   boolToIntPtr(false),
		OwnerID:    actor.UserID,
		TeamID:     teamID,
		UpdatedAt:  &now,
	}
	if err := s.memos.Create(ctx, m); err != nil {
		return nil, err
	}
	return &dto.MemoCreateResponse{Memo: memoToResponse(m)}, nil
}

// Update 编辑备忘：引用字段传了才组成 requestedRefs 重新校验；archived 也在此端点维护。
func (s *memoService) Update(ctx context.Context, actor *ctxs.Principal, id string, req dto.MemoUpdateRequest) (*dto.MemoUpdateResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	m, err := s.ownMemo(ctx, actor, id, memoNotFoundMsg, false)
	if err != nil {
		return nil, err
	}

	customerID, dealID := m.CustomerID, m.DealID
	if req.CustomerID != nil || req.DealID != nil {
		if req.CustomerID != nil {
			customerID = *req.CustomerID
		}
		if req.DealID != nil {
			dealID = *req.DealID
		}
		if customerID, dealID, err = s.resolveMemoRefs(ctx, actor, customerID, dealID); err != nil {
			return nil, err
		}
	}

	if req.Title != nil {
		m.Title = *req.Title
	}
	if req.Content != nil {
		m.Content = req.Content
	}
	if req.Category != nil {
		m.Category = req.Category
	}
	if req.Tags != nil {
		m.Tags = req.Tags
	}
	if req.CustomerID != nil || req.DealID != nil {
		m.CustomerID = customerID
	}
	if req.DealID != nil {
		m.DealID = dealID
	}
	if req.Pinned != nil {
		m.Pinned = boolToIntPtr(*req.Pinned)
	}
	if req.Archived != nil {
		m.Archived = boolToIntPtr(*req.Archived)
	}

	now := time.Now().UTC()
	m.UpdatedAt = &now
	if err := s.memos.Update(ctx, m); err != nil {
		return nil, err
	}
	return &dto.MemoUpdateResponse{Memo: memoToResponse(m)}, nil
}

// Delete 软删除：已删除的幂等返回当前行；否则置 deletedAt=updatedAt=now。
func (s *memoService) Delete(ctx context.Context, actor *ctxs.Principal, id string) (*dto.MemoDeleteResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	m, err := s.ownMemoAny(ctx, actor, id, memoNotFoundMsg)
	if err != nil {
		return nil, err
	}
	if m.DeletedAt == nil {
		now := time.Now().UTC()
		m.DeletedAt = &now
		m.UpdatedAt = &now
		if err := s.memos.Update(ctx, m); err != nil {
			return nil, err
		}
	}
	return &dto.MemoDeleteResponse{OK: true, ID: m.ID}, nil
}

// Restore 从回收站恢复：deletedAt 置回空。
func (s *memoService) Restore(ctx context.Context, actor *ctxs.Principal, id string) (*dto.MemoUpdateResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	m, err := s.ownMemoTrashed(ctx, actor, id, memoTrashedNotFoundMsg)
	if err != nil {
		return nil, err
	}
	m.DeletedAt = nil
	now := time.Now().UTC()
	m.UpdatedAt = &now
	if err := s.memos.Update(ctx, m); err != nil {
		return nil, err
	}
	return &dto.MemoUpdateResponse{Memo: memoToResponse(m)}, nil
}

// DeletePermanent 物理删除回收站里的备忘。
func (s *memoService) DeletePermanent(ctx context.Context, actor *ctxs.Principal, id string) (*dto.MemoDeleteResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	m, err := s.ownMemoTrashed(ctx, actor, id, memoTrashedNotFoundMsg)
	if err != nil {
		return nil, err
	}
	if err := s.memos.Delete(ctx, m.ID); err != nil {
		return nil, err
	}
	return &dto.MemoDeleteResponse{OK: true, ID: m.ID}, nil
}

// ownMemo 取一条本人未删除的备忘（PATCH 对回收站行也是 404，对齐 Node）。
func (s *memoService) ownMemo(ctx context.Context, actor *ctxs.Principal, id, notFoundMsg string, requireTrashed bool) (*model.Memo, error) {
	m, err := s.memos.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, errs.ErrNotFound) {
			return nil, errs.ErrNotFound.WithMsg(notFoundMsg)
		}
		return nil, err
	}
	if m.OwnerID != actor.UserID || m.DeletedAt != nil {
		return nil, errs.ErrNotFound.WithMsg(notFoundMsg)
	}
	return m, nil
}

// ownMemoAny 取一条本人备忘，不管是否已删除（软删除幂等用）。
func (s *memoService) ownMemoAny(ctx context.Context, actor *ctxs.Principal, id, notFoundMsg string) (*model.Memo, error) {
	m, err := s.memos.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, errs.ErrNotFound) {
			return nil, errs.ErrNotFound.WithMsg(notFoundMsg)
		}
		return nil, err
	}
	if m.OwnerID != actor.UserID {
		return nil, errs.ErrNotFound.WithMsg(notFoundMsg)
	}
	return m, nil
}

// ownMemoTrashed 取一条本人已删除的备忘（restore/permanent 专用，404 文案「已删除备忘录不存在」）。
func (s *memoService) ownMemoTrashed(ctx context.Context, actor *ctxs.Principal, id, notFoundMsg string) (*model.Memo, error) {
	m, err := s.memos.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, errs.ErrNotFound) {
			return nil, errs.ErrNotFound.WithMsg(notFoundMsg)
		}
		return nil, err
	}
	if m.OwnerID != actor.UserID || m.DeletedAt == nil {
		return nil, errs.ErrNotFound.WithMsg(notFoundMsg)
	}
	return m, nil
}

// resolveMemoRefs 对齐 Node 的备忘引用校验（workspace.ts:1097-1113）：
// dealId 须存在且 canSeeOwner（400「关联商机不存在或无权访问」）；customerId 与
// deal.customerId 不一致 400「关联客户与商机不一致」；挂商机时 customerId 归一；
// 单独的 customerId 须存在且 canSeeOwner（400「关联客户不存在或无权访问」）。
// 与计划任务不同：不查公池、没有 leadId。
func (s *memoService) resolveMemoRefs(ctx context.Context, actor *ctxs.Principal, customerID, dealID string) (string, string, error) {
	if dealID != "" {
		deal, err := s.deals.GetByID(ctx, dealID)
		if err != nil || !authz.CanSeeOwner(actor, deal.OwnerID, deal.TeamID) {
			return "", "", errs.BadRequest(memoDealNotFoundMsg)
		}
		if customerID != "" && customerID != deal.CustomerID {
			return "", "", errs.BadRequest(memoDealMismatchMsg)
		}
		customerID = deal.CustomerID
	}
	if customerID != "" {
		customer, err := s.customers.GetByID(ctx, customerID)
		if err != nil || !authz.CanSeeOwner(actor, customer.OwnerID, customer.TeamID) {
			return "", "", errs.BadRequest(memoCustNotFoundMsg)
		}
	}
	return customerID, dealID, nil
}

// derefBool 解引用可选布尔。
func derefBool(b *bool) bool { return b != nil && *b }

// boolToIntPtr 布尔转 0/1 指针（memos 表 pinned/archived 是整型列）。
func boolToIntPtr(v bool) *int {
	if v {
		return ptrInt(1)
	}
	return ptrInt(0)
}

func ptrInt(v int) *int { return &v }
