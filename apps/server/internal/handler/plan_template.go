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
