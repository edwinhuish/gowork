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

// ProblemService 负责问题列表。
//
// 对齐 GoodJob GET /api/problems（packages/backend/src/routes/workspace.ts:1417）：
// 团队全集上按 canSeeOwner 过滤。平台身份看不到任何公司业务数据。
type ProblemService interface {
	List(ctx context.Context, actor *ctxs.Principal) ([]dto.ProblemResponse, error)

	// Create 新建问题（契约 6g.1）。
	Create(ctx context.Context, actor *ctxs.Principal, req dto.ProblemCreateRequest) (*dto.ProblemCreateResponse, error)

	// Update 编辑问题（契约 6g.1）。
	Update(ctx context.Context, actor *ctxs.Principal, id string, req dto.ProblemUpdateRequest) (*dto.ProblemUpdateResponse, error)

	// UpdateStatus 专用状态端点（契约 6g.1）。
	UpdateStatus(ctx context.Context, actor *ctxs.Principal, id string, req dto.ProblemStatusRequest) (*dto.ProblemUpdateResponse, error)

	// Delete 删除问题（契约 6g.1）。
	Delete(ctx context.Context, actor *ctxs.Principal, id string) (*dto.ProblemDeleteResponse, error)
}

type problemService struct {
	problems repository.ProblemRepository
}

// NewProblemService 构造问题服务。
func NewProblemService(problems repository.ProblemRepository) ProblemService {
	return &problemService{problems: problems}
}

func (s *problemService) List(ctx context.Context, actor *ctxs.Principal) ([]dto.ProblemResponse, error) {
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return nil, err
	}
	teamID := actor.TeamID()
	if teamID == "" {
		return []dto.ProblemResponse{}, nil
	}

	all, err := s.problems.ListByTeam(ctx, teamID)
	if err != nil {
		return nil, fmt.Errorf("读取问题列表: %w", err)
	}

	out := make([]dto.ProblemResponse, 0, len(all))
	for i := range all {
		item := &all[i]
		if !authz.CanSeeOwner(actor, item.OwnerID, item.TeamID) {
			continue
		}
		out = append(out, problemToResponse(item))
	}
	return out, nil
}

// problemToResponse 复刻 Node loadProblems：可空列不兜底，resolvedAt / createdAt 走时间口径。
func problemToResponse(p *model.Problem) dto.ProblemResponse {
	return dto.ProblemResponse{
		ID:              p.ID,
		Title:           p.Title,
		Category:        p.Category,
		Severity:        p.Severity,
		Status:          p.Status,
		RelatedCustomer: p.RelatedCustomer,
		RootCause:       p.RootCause,
		Solution:        p.Solution,
		NextAction:      p.NextAction,
		DueAt:           derefString(p.DueAt),
		OwnerID:         p.OwnerID,
		TeamID:          p.TeamID,
		CreatedAt:       formatOptionalTime(p.CreatedAt),
		// Node：Date → toISOString，否则 `|| ""`；无值即空串。
		ResolvedAt: formatOptionalTimeOrEmpty(p.ResolvedAt),
	}
}
