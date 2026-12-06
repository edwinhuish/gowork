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

// 问题写端点（契约 6g.1，Node routes/workspace.ts:997-1076）。
// 问题是业务数据：查不到或 canSeeOwner 不通过都按 404。
const problemNotFoundMsg = "问题不存在或无权访问"

// Create 新建问题：枚举校验后入库，返回 {problem}。
func (s *problemService) Create(ctx context.Context, actor *ctxs.Principal, req dto.ProblemCreateRequest) (*dto.ProblemCreateResponse, error) {
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return nil, err
	}
	teamID := actor.TeamID()
	if teamID == "" {
		return nil, errs.ErrForbidden
	}

	category := firstNonEmpty(derefString(req.Category), "其它")
	severity := firstNonEmpty(derefString(req.Severity), "medium")
	if !dto.ValidateProblemSeverity(severity) {
		return nil, errs.BadRequest("severity 无效")
	}
	status := firstNonEmpty(derefString(req.Status), "open")
	if !dto.ValidateProblemStatus(status) {
		return nil, errs.BadRequest("status 无效")
	}

	now := time.Now().UTC()
	resolvedAt := (*time.Time)(nil)
	if status == "resolved" {
		resolvedAt = &now
	}
	p := &model.Problem{
		ID:              fmt.Sprintf("p_%d", now.UnixMilli()),
		Title:           req.Title,
		Category:        ptrS(category),
		Severity:        ptrS(severity),
		Status:          ptrS(status),
		OwnerID:         actor.UserID,
		TeamID:          teamID,
		RelatedCustomer: req.RelatedCustomer,
		RootCause:       req.RootCause,
		Solution:        req.Solution,
		NextAction:      req.NextAction,
		DueAt:           req.DueAt,
		ResolvedAt:      resolvedAt,
		CreatedAt:       &now,
	}
	if err := s.problems.Create(ctx, p); err != nil {
		return nil, err
	}
	return &dto.ProblemCreateResponse{Problem: problemToResponse(p)}, nil
}

// Update 编辑问题（PATCH）：全可选但至少改一个字段；status 变更时维护 resolvedAt
// （resolved → 保留已有否则记 now；离开 resolved → 清空）。
func (s *problemService) Update(ctx context.Context, actor *ctxs.Principal, id string, req dto.ProblemUpdateRequest) (*dto.ProblemUpdateResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	if !req.HasChanges() {
		return nil, errs.BadRequest("至少需要修改一个字段")
	}
	p, err := s.ownProblem(ctx, actor, id, problemNotFoundMsg)
	if err != nil {
		return nil, err
	}

	if req.Title != nil {
		p.Title = *req.Title
	}
	if req.Category != nil && *req.Category != "" {
		p.Category = req.Category
	}
	if req.Severity != nil && *req.Severity != "" {
		if !dto.ValidateProblemSeverity(*req.Severity) {
			return nil, errs.BadRequest("severity 无效")
		}
		p.Severity = req.Severity
	}
	if req.Status != nil && *req.Status != "" {
		if !dto.ValidateProblemStatus(*req.Status) {
			return nil, errs.BadRequest("status 无效")
		}
		// Node：`if (body.status) problem.resolvedAt = body.status === "resolved" ? (problem.resolvedAt || now) : ""`。
		if *req.Status == "resolved" {
			if p.ResolvedAt == nil {
				now := time.Now().UTC()
				p.ResolvedAt = &now
			}
		} else {
			p.ResolvedAt = nil
		}
		p.Status = req.Status
	}
	if req.RelatedCustomer != nil {
		p.RelatedCustomer = req.RelatedCustomer
	}
	if req.RootCause != nil {
		p.RootCause = req.RootCause
	}
	if req.Solution != nil {
		p.Solution = req.Solution
	}
	if req.NextAction != nil {
		p.NextAction = req.NextAction
	}
	if req.DueAt != nil {
		p.DueAt = req.DueAt
	}

	if err := s.problems.Update(ctx, p); err != nil {
		return nil, err
	}
	return &dto.ProblemUpdateResponse{Problem: problemToResponse(p)}, nil
}

// UpdateStatus 专用状态端点：只改 status 与 resolvedAt（404 文案是「问题不存在」）。
func (s *problemService) UpdateStatus(ctx context.Context, actor *ctxs.Principal, id string, req dto.ProblemStatusRequest) (*dto.ProblemUpdateResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	if !dto.ValidateProblemStatus(req.Status) {
		return nil, errs.BadRequest("status 无效")
	}
	p, err := s.ownProblem(ctx, actor, id, "问题不存在")
	if err != nil {
		return nil, err
	}

	p.Status = ptrS(req.Status)
	if req.Status == "resolved" {
		if p.ResolvedAt == nil {
			now := time.Now().UTC()
			p.ResolvedAt = &now
		}
	} else {
		p.ResolvedAt = nil
	}

	if err := s.problems.Update(ctx, p); err != nil {
		return nil, err
	}
	return &dto.ProblemUpdateResponse{Problem: problemToResponse(p)}, nil
}

// Delete 删除问题：物理删除，返回 {ok, id}。
func (s *problemService) Delete(ctx context.Context, actor *ctxs.Principal, id string) (*dto.ProblemDeleteResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	p, err := s.ownProblem(ctx, actor, id, problemNotFoundMsg)
	if err != nil {
		return nil, err
	}
	if err := s.problems.Delete(ctx, p.ID); err != nil {
		return nil, err
	}
	return &dto.ProblemDeleteResponse{OK: true, ID: p.ID}, nil
}

// ownProblem 取一条 canSeeOwner 可见的问题；查不到或不可见都按 404。
func (s *problemService) ownProblem(ctx context.Context, actor *ctxs.Principal, id, notFoundMsg string) (*model.Problem, error) {
	p, err := s.problems.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, errs.ErrNotFound) {
			return nil, errs.ErrNotFound.WithMsg(notFoundMsg)
		}
		return nil, err
	}
	if !authz.CanSeeOwner(actor, p.OwnerID, p.TeamID) {
		return nil, errs.ErrNotFound.WithMsg(notFoundMsg)
	}
	return p, nil
}
