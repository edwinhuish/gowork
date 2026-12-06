package service

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/authz"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// PlanTemplateService 负责计划模板列表。
//
// 可见性口径与 GoodJob 一致：按团队取全集后，用 canSeePersonalData 过滤（ownerId == 当前用户）。
// 排序沿用 Node 的 `ORDER BY sort_order ASC, updated_at DESC`；仓储已给出该顺序，
// service 只做一次稳定排序兜底，保证与 Node 在软删除/并发写入场景下也一致。
type PlanTemplateService interface {
	List(ctx context.Context, actor *ctxs.Principal) ([]dto.PlanTemplateResponse, error)

	// Create 新建一条本人模板（契约 6e.1）。
	Create(ctx context.Context, actor *ctxs.Principal, req dto.PlanTemplateCreateRequest) (*dto.PlanTemplateCreateResponse, error)

	// Update 编辑一条本人模板（契约 6e.1）。
	Update(ctx context.Context, actor *ctxs.Principal, id string, req dto.PlanTemplateUpdateRequest) (*dto.PlanTemplateUpdateResponse, error)

	// Delete 删除一条本人模板（契约 6e.1）。
	Delete(ctx context.Context, actor *ctxs.Principal, id string) (*dto.PlanTemplateDeleteResponse, error)
}

type planTemplateService struct {
	templates repository.PlanTemplateRepository
}

// NewPlanTemplateService 构造计划模板服务。
func NewPlanTemplateService(templates repository.PlanTemplateRepository) PlanTemplateService {
	return &planTemplateService{templates: templates}
}

func (s *planTemplateService) List(ctx context.Context, actor *ctxs.Principal) ([]dto.PlanTemplateResponse, error) {
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return nil, err
	}
	teamID := actor.TeamID()
	if teamID == "" {
		return []dto.PlanTemplateResponse{}, nil
	}

	all, err := s.templates.ListByTeam(ctx, teamID)
	if err != nil {
		return nil, fmt.Errorf("读取计划模板列表: %w", err)
	}

	out := make([]dto.PlanTemplateResponse, 0, len(all))
	for i := range all {
		tpl := &all[i]
		if tpl.OwnerID != actor.UserID {
			continue
		}
		out = append(out, planTemplateToResponse(tpl))
	}
	sortPlanTemplates(out)
	return out, nil
}

// sortPlanTemplates 复刻 Node：sort_order ASC，同序内 updated_at DESC。
func sortPlanTemplates(templates []dto.PlanTemplateResponse) {
	sort.SliceStable(templates, func(i, j int) bool {
		a, b := templates[i], templates[j]
		if a.SortOrder != b.SortOrder {
			return a.SortOrder < b.SortOrder
		}
		return strings.Compare(b.UpdatedAt, a.UpdatedAt) < 0
	})
}

// planTemplateToResponse 复刻 Node loadPlanTemplates 的兜底。
func planTemplateToResponse(t *model.PlanTemplate) dto.PlanTemplateResponse {
	section := t.Section
	if section == "" {
		section = "knowledge"
	}
	phase := derefString(t.Phase)
	if phase == "" {
		phase = "计划任务"
	}
	category := derefString(t.Category)
	if category == "" {
		category = "客户开发"
	}
	priority := t.Priority
	if priority == "" {
		priority = "normal"
	}
	return dto.PlanTemplateResponse{
		ID:          t.ID,
		Section:     section,
		Title:       t.Title,
		Summary:     derefString(t.Summary),
		Output:      derefString(t.Output),
		Badge:       derefString(t.Badge),
		BadgeTone:   derefString(t.BadgeTone),
		Phase:       phase,
		Category:    category,
		Priority:    priority,
		Target:      derefString(t.Target),
		Description: derefString(t.Description),
		SortOrder:   t.SortOrder,
		OwnerID:     t.OwnerID,
		TeamID:      t.TeamID,
		UpdatedAt:   formatOptionalTimeOrEmpty(t.UpdatedAt),
	}
}
