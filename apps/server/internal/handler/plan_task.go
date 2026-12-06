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

// Create 处理 POST /api/plan-tasks。
func (h *PlanTaskHandler) Create(c fuego.ContextWithBody[dto.PlanTaskCreateRequest]) (dto.PlanTaskCreateResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.PlanTaskCreateResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.PlanTaskCreateResponse{}, err
	}
	result, err := h.tasks.Create(c.Request().Context(), actor, body)
	if err != nil {
		return dto.PlanTaskCreateResponse{}, err
	}
	return *result, nil
}

// Update 处理 PATCH /api/plan-tasks/{id}。
func (h *PlanTaskHandler) Update(c fuego.ContextWithBody[dto.PlanTaskUpdateRequest]) (dto.PlanTaskUpdateResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.PlanTaskUpdateResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.PlanTaskUpdateResponse{}, err
	}
	result, err := h.tasks.Update(c.Request().Context(), actor, c.PathParam("id"), body)
	if err != nil {
		return dto.PlanTaskUpdateResponse{}, err
	}
	return *result, nil
}

// Complete 处理 POST /api/plan-tasks/{id}/complete。
func (h *PlanTaskHandler) Complete(c fuego.ContextWithBody[dto.PlanTaskCompleteRequest]) (dto.PlanTaskUpdateResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.PlanTaskUpdateResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.PlanTaskUpdateResponse{}, err
	}
	result, err := h.tasks.Complete(c.Request().Context(), actor, c.PathParam("id"), body)
	if err != nil {
		return dto.PlanTaskUpdateResponse{}, err
	}
	return *result, nil
}

// Cancel 处理 POST /api/plan-tasks/{id}/cancel。
func (h *PlanTaskHandler) Cancel(c fuego.ContextWithBody[dto.PlanTaskCancelRequest]) (dto.PlanTaskUpdateResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.PlanTaskUpdateResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.PlanTaskUpdateResponse{}, err
	}
	result, err := h.tasks.Cancel(c.Request().Context(), actor, c.PathParam("id"), body)
	if err != nil {
		return dto.PlanTaskUpdateResponse{}, err
	}
	return *result, nil
}

// Reschedule 处理 POST /api/plan-tasks/{id}/reschedule。
func (h *PlanTaskHandler) Reschedule(c fuego.ContextWithBody[dto.PlanTaskRescheduleRequest]) (dto.PlanTaskUpdateResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.PlanTaskUpdateResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.PlanTaskUpdateResponse{}, err
	}
	result, err := h.tasks.Reschedule(c.Request().Context(), actor, c.PathParam("id"), body)
	if err != nil {
		return dto.PlanTaskUpdateResponse{}, err
	}
	return *result, nil
}

// Delete 处理 DELETE /api/plan-tasks/{id}。
func (h *PlanTaskHandler) Delete(c fuego.ContextNoBody) (dto.PlanTaskDeleteResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.PlanTaskDeleteResponse{}, errs.ErrUnauthorized
	}
	result, err := h.tasks.Delete(c.Request().Context(), actor, c.PathParam("id"))
	if err != nil {
		return dto.PlanTaskDeleteResponse{}, err
	}
	return *result, nil
}
