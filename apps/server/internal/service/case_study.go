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

// CaseStudyService 负责案例列表。
//
// 对齐 GoodJob GET /api/case-studies（packages/backend/src/routes/workspace.ts:2129）：
// 团队全集上按 canSeeOwner 过滤。平台身份看不到任何公司业务数据。
type CaseStudyService interface {
	List(ctx context.Context, actor *ctxs.Principal) ([]dto.CaseStudyResponse, error)

	// Create 新建案例（契约 6g.2）。
	Create(ctx context.Context, actor *ctxs.Principal, req dto.CaseStudyCreateRequest) (*dto.CaseStudyCreateResponse, error)

	// Publish 发布案例（契约 6g.2）。
	Publish(ctx context.Context, actor *ctxs.Principal, id string) (*dto.CaseStudyPublishResponse, error)
}

type caseStudyService struct {
	caseStudies repository.CaseStudyRepository
}

// NewCaseStudyService 构造案例服务。
func NewCaseStudyService(caseStudies repository.CaseStudyRepository) CaseStudyService {
	return &caseStudyService{caseStudies: caseStudies}
}

func (s *caseStudyService) List(ctx context.Context, actor *ctxs.Principal) ([]dto.CaseStudyResponse, error) {
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return nil, err
	}
	teamID := actor.TeamID()
	if teamID == "" {
		return []dto.CaseStudyResponse{}, nil
	}

	all, err := s.caseStudies.ListByTeam(ctx, teamID)
	if err != nil {
		return nil, fmt.Errorf("读取案例列表: %w", err)
	}

	out := make([]dto.CaseStudyResponse, 0, len(all))
	for i := range all {
		item := &all[i]
		if !authz.CanSeeOwner(actor, item.OwnerID, item.TeamID) {
			continue
		}
		out = append(out, caseStudyToResponse(item))
	}
	return out, nil
}

// caseStudyToResponse 复刻 Node loadCaseStudies：可空列不做兜底，NULL 原样输出。
func caseStudyToResponse(c *model.CaseStudy) dto.CaseStudyResponse {
	return dto.CaseStudyResponse{
		ID:             c.ID,
		Title:          c.Title,
		Customer:       c.Customer,
		Country:        c.Country,
		Product:        c.Product,
		Industry:       c.Industry,
		Result:         c.Result,
		Story:          c.Story,
		ReusablePoints: c.ReusablePoints,
		Status:         c.Status,
		OwnerID:        c.OwnerID,
		TeamID:         c.TeamID,
		UpdatedAt:      formatOptionalTime(c.UpdatedAt),
	}
}
