package handler

import (
	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// PlanTaskHandler 处理计划任务相关端点。
type PlanTaskHandler struct {
	tasks service.PlanTaskService
}

// NewPlanTaskHandler 构造计划任务 handler。
func NewPlanTaskHandler(tasks service.PlanTaskService) *PlanTaskHandler {
	return &PlanTaskHandler{tasks: tasks}
}

// List 处理 GET /api/plan-tasks。
func (h *PlanTaskHandler) List(c fuego.ContextNoBody) (dto.PlanTaskListResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.PlanTaskListResponse{}, errs.ErrUnauthorized
	}
	tasks, err := h.tasks.List(c.Request().Context(), actor)
	if err != nil {
		return dto.PlanTaskListResponse{}, err
	}
	return dto.PlanTaskListResponse{Tasks: tasks}, nil
}
