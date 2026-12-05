package handler

import (
	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// WecomMessageHandler 处理企微消息相关端点。
type WecomMessageHandler struct {
	messages service.WecomMessageService
}

// NewWecomMessageHandler 构造企微消息 handler。
func NewWecomMessageHandler(messages service.WecomMessageService) *WecomMessageHandler {
	return &WecomMessageHandler{messages: messages}
}

// List 处理 GET /api/wecom/messages。
func (h *WecomMessageHandler) List(c fuego.ContextNoBody) (dto.WecomMessageListResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.WecomMessageListResponse{}, errs.ErrUnauthorized
	}
	messages, err := h.messages.List(c.Request().Context(), actor)
	if err != nil {
		return dto.WecomMessageListResponse{}, err
	}
	return dto.WecomMessageListResponse{Messages: messages}, nil
}
