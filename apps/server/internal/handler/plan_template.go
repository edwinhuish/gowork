package handler

import (
	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// PlanTemplateHandler 处理计划模板相关端点。
type PlanTemplateHandler struct {
	templates service.PlanTemplateService
}

// NewPlanTemplateHandler 构造计划模板 handler。
func NewPlanTemplateHandler(templates service.PlanTemplateService) *PlanTemplateHandler {
	return &PlanTemplateHandler{templates: templates}
}

// List 处理 GET /api/plan-templates。
func (h *PlanTemplateHandler) List(c fuego.ContextNoBody) (dto.PlanTemplateListResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.PlanTemplateListResponse{}, errs.ErrUnauthorized
	}
	list, err := h.templates.List(c.Request().Context(), actor)
	if err != nil {
		return dto.PlanTemplateListResponse{}, err
	}
	return dto.PlanTemplateListResponse{Templates: list}, nil
}

// Create 处理 POST /api/plan-templates。
func (h *PlanTemplateHandler) Create(c fuego.ContextWithBody[dto.PlanTemplateCreateRequest]) (dto.PlanTemplateCreateResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.PlanTemplateCreateResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.PlanTemplateCreateResponse{}, err
	}
	result, err := h.templates.Create(c.Request().Context(), actor, body)
	if err != nil {
		return dto.PlanTemplateCreateResponse{}, err
	}
	return *result, nil
}

// Update 处理 PATCH /api/plan-templates/{id}。
func (h *PlanTemplateHandler) Update(c fuego.ContextWithBody[dto.PlanTemplateUpdateRequest]) (dto.PlanTemplateUpdateResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.PlanTemplateUpdateResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.PlanTemplateUpdateResponse{}, err
	}
	result, err := h.templates.Update(c.Request().Context(), actor, c.PathParam("id"), body)
	if err != nil {
		return dto.PlanTemplateUpdateResponse{}, err
	}
	return *result, nil
}

// Delete 处理 DELETE /api/plan-templates/{id}。
func (h *PlanTemplateHandler) Delete(c fuego.ContextNoBody) (dto.PlanTemplateDeleteResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.PlanTemplateDeleteResponse{}, errs.ErrUnauthorized
	}
	result, err := h.templates.Delete(c.Request().Context(), actor, c.PathParam("id"))
	if err != nil {
		return dto.PlanTemplateDeleteResponse{}, err
	}
	return *result, nil
}
