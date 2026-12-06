package service

import (
	"context"
	"fmt"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/authz"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// CompetitorService 负责竞争对手列表。
//
// 对齐 GoodJob GET /api/competitors（packages/backend/src/routes/workspace.ts:1708）：
// 团队全集上按 canSeeOwner 过滤。平台身份看不到任何公司业务数据。
type CompetitorService interface {
	List(ctx context.Context, actor *ctxs.Principal) ([]dto.CompetitorResponse, error)

	// Create 新建竞品（契约 6g.3）。
	Create(ctx context.Context, actor *ctxs.Principal, req dto.CompetitorCreateRequest) (*dto.CompetitorWriteResponse, error)

	// UpdateThreat 只改威胁等级。
	UpdateThreat(ctx context.Context, actor *ctxs.Principal, id string, req dto.CompetitorThreatRequest) (*dto.CompetitorWriteResponse, error)
}

type competitorService struct {
	competitors repository.CompetitorRepository
}

// NewCompetitorService 构造竞争对手服务。
func NewCompetitorService(competitors repository.CompetitorRepository) CompetitorService {
	return &competitorService{competitors: competitors}
}

func (s *competitorService) List(ctx context.Context, actor *ctxs.Principal) ([]dto.CompetitorResponse, error) {
	if actor == nil || actor.UserID == "" || authz.IsPlatformIdentity(actor) {
		return []dto.CompetitorResponse{}, nil
	}
	teamID := actor.TeamID()
	if teamID == "" {
		return []dto.CompetitorResponse{}, nil
	}

	all, err := s.competitors.ListByTeam(ctx, teamID)
	if err != nil {
		return nil, fmt.Errorf("读取竞争对手列表: %w", err)
	}

	out := make([]dto.CompetitorResponse, 0, len(all))
	for i := range all {
		item := &all[i]
		if !authz.CanSeeOwner(actor, item.OwnerID, item.TeamID) {
			continue
		}
		out = append(out, competitorToResponse(item))
	}
	return out, nil
}

// competitorToResponse 复刻 Node loadCompetitors：可空列不做兜底，NULL 原样输出。
func competitorToResponse(c *model.Competitor) dto.CompetitorResponse {
	return dto.CompetitorResponse{
		ID:                c.ID,
		Company:           c.Company,
		Country:           c.Country,
		Segment:           c.Segment,
		ThreatLevel:       c.ThreatLevel,
		Website:           c.Website,
		Strengths:         c.Strengths,
		Weaknesses:        c.Weaknesses,
		CompetingProducts: c.CompetingProducts,
		OurStrategy:       c.OurStrategy,
		OwnerID:           c.OwnerID,
		TeamID:            c.TeamID,
		UpdatedAt:         formatOptionalTime(c.UpdatedAt),
	}
}
