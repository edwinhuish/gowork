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

// 案例写端点（契约 6g.2，Node routes/workspace.ts:1575-1612）。
// 查不到或 canSeeOwner 不通过都按 404「成功案例不存在」。
const caseStudyNotFoundMsg = "成功案例不存在"

// Create 新建案例：title 必填，status ∈ draft/published 缺省 draft，其余缺省 ""。
func (s *caseStudyService) Create(ctx context.Context, actor *ctxs.Principal, req dto.CaseStudyCreateRequest) (*dto.CaseStudyCreateResponse, error) {
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return nil, err
	}
	teamID := actor.TeamID()
	if teamID == "" {
		return nil, errs.ErrForbidden
	}

	status := firstNonEmpty(derefString(req.Status), "draft")
	if !dto.ValidateCaseStudyStatus(status) {
		return nil, errs.BadRequest("status 无效")
	}

	now := time.Now().UTC()
	c := &model.CaseStudy{
		ID:             fmt.Sprintf("cs_%d", now.UnixMilli()),
		Title:          req.Title,
		Customer:       req.Customer,
		Country:        req.Country,
		Product:        req.Product,
		Industry:       req.Industry,
		Result:         req.Result,
		Story:          req.Story,
		ReusablePoints: req.ReusablePoints,
		Status:         ptrS(status),
		OwnerID:        actor.UserID,
		TeamID:         teamID,
		UpdatedAt:      &now,
	}
	if err := s.caseStudies.Create(ctx, c); err != nil {
		return nil, err
	}
	return &dto.CaseStudyCreateResponse{CaseStudy: caseStudyToResponse(c)}, nil
}

// Publish 发布案例：status 置 published、updatedAt 刷新，幂等可重复调用。
func (s *caseStudyService) Publish(ctx context.Context, actor *ctxs.Principal, id string) (*dto.CaseStudyPublishResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	c, err := s.ownCaseStudy(ctx, actor, id)
	if err != nil {
		return nil, err
	}

	c.Status = ptrS("published")
	now := time.Now().UTC()
	c.UpdatedAt = &now

	if err := s.caseStudies.Update(ctx, c); err != nil {
		return nil, err
	}
	return &dto.CaseStudyPublishResponse{CaseStudy: caseStudyToResponse(c)}, nil
}

// ownCaseStudy 取一条 canSeeOwner 可见的案例；查不到或不可见都按 404。
func (s *caseStudyService) ownCaseStudy(ctx context.Context, actor *ctxs.Principal, id string) (*model.CaseStudy, error) {
	c, err := s.caseStudies.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, errs.ErrNotFound) {
			return nil, errs.ErrNotFound.WithMsg(caseStudyNotFoundMsg)
		}
		return nil, err
	}
	if !authz.CanSeeOwner(actor, c.OwnerID, c.TeamID) {
		return nil, errs.ErrNotFound.WithMsg(caseStudyNotFoundMsg)
	}
	return c, nil
}
