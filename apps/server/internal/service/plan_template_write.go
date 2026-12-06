package service

import (
	"context"
	"fmt"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/authz"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
)

// 计划模板写端点（契约 6e.1，Node routes/workspace.ts:181-194、762-801）。
// 模板同样是**个人数据**：查不到或不是本人的都按 404「模板不存在」。
const planTemplateNotFoundMsg = "模板不存在"

// CreatePlanTemplate 新建计划模板：section/priority 枚举校验后入库，返回 {template}。
func (s *planTemplateService) Create(ctx context.Context, actor *ctxs.Principal, req dto.PlanTemplateCreateRequest) (*dto.PlanTemplateCreateResponse, error) {
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return nil, err
	}
	teamID := actor.TeamID()
	if teamID == "" {
		return nil, errs.ErrForbidden
	}

	section := firstNonEmpty(derefString(req.Section), "knowledge")
	if !dto.ValidatePlanTemplateSection(section) {
		return nil, errs.BadRequest("section 无效")
	}
	priority := firstNonEmpty(derefString(req.Priority), "normal")
	if !dto.ValidatePlanTemplatePriority(priority) {
		return nil, errs.BadRequest("priority 无效")
	}
	sortOrder := 0
	if req.SortOrder != nil {
		sortOrder = *req.SortOrder
	}

	now := time.Now().UTC()
	tpl := &model.PlanTemplate{
		ID:          fmt.Sprintf("ptpl_%d", now.UnixMilli()),
		Section:     section,
		Title:       req.Title,
		Summary:     req.Summary,
		Output:      req.Output,
		Badge:       req.Badge,
		BadgeTone:   req.BadgeTone,
		Phase:       req.Phase,
		Category:    req.Category,
		Priority:    priority,
		Target:      req.Target,
		Description: req.Description,
		SortOrder:   sortOrder,
		OwnerID:     actor.UserID,
		TeamID:      teamID,
		UpdatedAt:   &now,
	}
	if err := s.templates.Create(ctx, tpl); err != nil {
		return nil, err
	}
	return &dto.PlanTemplateCreateResponse{Template: planTemplateToResponse(tpl)}, nil
}

// Update 编辑计划模板（PATCH）：传了才改（Object.assign 语义），updatedAt 恒刷新。
func (s *planTemplateService) Update(ctx context.Context, actor *ctxs.Principal, id string, req dto.PlanTemplateUpdateRequest) (*dto.PlanTemplateUpdateResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	tpl, err := s.ownPlanTemplate(ctx, actor, id)
	if err != nil {
		return nil, err
	}

	if req.Section != nil && *req.Section != "" {
		if !dto.ValidatePlanTemplateSection(*req.Section) {
			return nil, errs.BadRequest("section 无效")
		}
		tpl.Section = *req.Section
	}
	if req.Title != nil {
		tpl.Title = *req.Title
	}
	if req.Summary != nil {
		tpl.Summary = req.Summary
	}
	if req.Output != nil {
		tpl.Output = req.Output
	}
	if req.Badge != nil {
		tpl.Badge = req.Badge
	}
	if req.BadgeTone != nil {
		tpl.BadgeTone = req.BadgeTone
	}
	if req.Phase != nil {
		tpl.Phase = req.Phase
	}
	if req.Category != nil {
		tpl.Category = req.Category
	}
	if req.Priority != nil && *req.Priority != "" {
		if !dto.ValidatePlanTemplatePriority(*req.Priority) {
			return nil, errs.BadRequest("priority 无效")
		}
		tpl.Priority = *req.Priority
	}
	if req.Target != nil {
		tpl.Target = req.Target
	}
	if req.Description != nil {
		tpl.Description = req.Description
	}
	if req.SortOrder != nil {
		tpl.SortOrder = *req.SortOrder
	}

	now := time.Now().UTC()
	tpl.UpdatedAt = &now
	if err := s.templates.Update(ctx, tpl); err != nil {
		return nil, err
	}
	return &dto.PlanTemplateUpdateResponse{Template: planTemplateToResponse(tpl)}, nil
}

// Delete 删除计划模板：物理删除，返回 {ok, id}。
func (s *planTemplateService) Delete(ctx context.Context, actor *ctxs.Principal, id string) (*dto.PlanTemplateDeleteResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	tpl, err := s.ownPlanTemplate(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	if err := s.templates.Delete(ctx, tpl.ID); err != nil {
		return nil, err
	}
	return &dto.PlanTemplateDeleteResponse{OK: true, ID: tpl.ID}, nil
}

// ownPlanTemplate 取一条本人模板：查不到或不是本人的都按 404「模板不存在」。
func (s *planTemplateService) ownPlanTemplate(ctx context.Context, actor *ctxs.Principal, id string) (*model.PlanTemplate, error) {
	tpl, err := s.templates.GetByID(ctx, id)
	if err != nil {
		return nil, errs.ErrNotFound.WithMsg(planTemplateNotFoundMsg)
	}
	if tpl.OwnerID != actor.UserID {
		return nil, errs.ErrNotFound.WithMsg(planTemplateNotFoundMsg)
	}
	return tpl, nil
}
