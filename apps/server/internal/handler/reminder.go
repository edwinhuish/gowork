package handler

import (
	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// ReminderHandler 处理提醒相关端点。
type ReminderHandler struct {
	reminders service.ReminderWriteService
}

// NewReminderHandler 构造提醒 handler。
func NewReminderHandler(reminders service.ReminderWriteService) *ReminderHandler {
	return &ReminderHandler{reminders: reminders}
}

// List 处理 GET /api/reminders。
func (h *ReminderHandler) List(c fuego.ContextNoBody) (dto.ReminderListResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.ReminderListResponse{}, errs.ErrUnauthorized
	}
	reminders, err := h.reminders.List(c.Request().Context(), actor)
	if err != nil {
		return dto.ReminderListResponse{}, err
	}
	return dto.ReminderListResponse{Reminders: reminders}, nil
}

// Create 处理 POST /api/reminders。
func (h *ReminderHandler) Create(c fuego.ContextWithBody[dto.ReminderCreateRequest]) (dto.ReminderResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.ReminderResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.ReminderResponse{}, err
	}
	resp, err := h.reminders.Create(c.Request().Context(), actor, body)
	if err != nil {
		return dto.ReminderResponse{}, err
	}
	return *resp, nil
}

// Update 处理 PATCH /api/reminders/{id}。
func (h *ReminderHandler) Update(c fuego.ContextWithBody[dto.ReminderUpdateRequest]) (dto.ReminderResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.ReminderResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.ReminderResponse{}, err
	}
	resp, err := h.reminders.Update(c.Request().Context(), actor, c.Request().PathValue("id"), body)
	if err != nil {
		return dto.ReminderResponse{}, err
	}
	return *resp, nil
}

// Preview 处理 GET /api/reminders/{id}/preview。
func (h *ReminderHandler) Preview(c fuego.ContextNoBody) (dto.ReminderPreviewResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.ReminderPreviewResponse{}, errs.ErrUnauthorized
	}
	resp, err := h.reminders.Preview(c.Request().Context(), actor, c.Request().PathValue("id"))
	if err != nil {
		return dto.ReminderPreviewResponse{}, err
	}
	return *resp, nil
}

// Run 处理 POST /api/reminders/{id}/run。
func (h *ReminderHandler) Run(c fuego.ContextNoBody) (dto.ReminderRunResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.ReminderRunResponse{}, errs.ErrUnauthorized
	}
	resp, err := h.reminders.Run(c.Request().Context(), actor, c.Request().PathValue("id"))
	if err != nil {
		return dto.ReminderRunResponse{}, err
	}
	return *resp, nil
}

// Toggle 处理 POST /api/reminders/{id}/toggle。
func (h *ReminderHandler) Toggle(c fuego.ContextNoBody) (dto.ReminderResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.ReminderResponse{}, errs.ErrUnauthorized
	}
	resp, err := h.reminders.Toggle(c.Request().Context(), actor, c.Request().PathValue("id"))
	if err != nil {
		return dto.ReminderResponse{}, err
	}
	return *resp, nil
}
