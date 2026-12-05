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
	reminders service.ReminderService
}

// NewReminderHandler 构造提醒 handler。
func NewReminderHandler(reminders service.ReminderService) *ReminderHandler {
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
