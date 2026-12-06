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

// 竞品写端点（契约 6g.3，Node routes/workspace.ts:1227-1266）。
// 竞品是业务数据：查不到或 canSeeOwner 不通过都按 404「竞争公司不存在」。
const (
	competitorNotFoundMsg = "竞争公司不存在"
	competitorThreatMsg   = "threatLevel 无效"
)

// Create 新建竞品：company 必填；threatLevel ∈ high/medium/low 缺省 medium，其余缺省 ""。
func (s *competitorService) Create(ctx context.Context, actor *ctxs.Principal, req dto.CompetitorCreateRequest) (*dto.CompetitorWriteResponse, error) {
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return nil, err
	}
	teamID := actor.TeamID()
	if teamID == "" {
		return nil, errs.ErrForbidden
	}

	threatLevel := firstNonEmpty(derefString(req.ThreatLevel), "medium")
	if !dto.ValidateCompetitorThreatLevel(threatLevel) {
		return nil, errs.BadRequest(competitorThreatMsg)
	}

	now := time.Now().UTC()
	c := &model.Competitor{
		ID:                fmt.Sprintf("cp_%d", now.UnixMilli()),
		Company:           req.Company,
		Country:           ptrStrNonEmpty(derefString(req.Country)),
		Segment:           ptrStrNonEmpty(derefString(req.Segment)),
		ThreatLevel:       ptrS(threatLevel),
		Website:           ptrStrNonEmpty(derefString(req.Website)),
		Strengths:         ptrStrNonEmpty(derefString(req.Strengths)),
		Weaknesses:        ptrStrNonEmpty(derefString(req.Weaknesses)),
		CompetingProducts: ptrStrNonEmpty(derefString(req.CompetingProducts)),
		OurStrategy:       ptrStrNonEmpty(derefString(req.OurStrategy)),
		OwnerID:           actor.UserID,
		TeamID:            teamID,
		UpdatedAt:         &now,
	}
	if err := s.competitors.Create(ctx, c); err != nil {
		return nil, err
	}
	return &dto.CompetitorWriteResponse{Competitor: competitorToResponse(c)}, nil
}

// UpdateThreat 只改威胁等级：枚举非法 400；查不到或不可见 404。
func (s *competitorService) UpdateThreat(ctx context.Context, actor *ctxs.Principal, id string, req dto.CompetitorThreatRequest) (*dto.CompetitorWriteResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	if !dto.ValidateCompetitorThreatLevel(req.ThreatLevel) {
		return nil, errs.BadRequest(competitorThreatMsg)
	}
	c, err := s.ownCompetitor(ctx, actor, id)
	if err != nil {
		return nil, err
	}

	c.ThreatLevel = ptrS(req.ThreatLevel)
	now := time.Now().UTC()
	c.UpdatedAt = &now
	if err := s.competitors.Update(ctx, c); err != nil {
		return nil, err
	}
	return &dto.CompetitorWriteResponse{Competitor: competitorToResponse(c)}, nil
}

// ownCompetitor 取一条 canSeeOwner 可见的竞品；查不到或不可见都按 404。
func (s *competitorService) ownCompetitor(ctx context.Context, actor *ctxs.Principal, id string) (*model.Competitor, error) {
	c, err := s.competitors.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, errs.ErrNotFound) {
			return nil, errs.ErrNotFound.WithMsg(competitorNotFoundMsg)
		}
		return nil, err
	}
	if !authz.CanSeeOwner(actor, c.OwnerID, c.TeamID) {
		return nil, errs.ErrNotFound.WithMsg(competitorNotFoundMsg)
	}
	return c, nil
}
