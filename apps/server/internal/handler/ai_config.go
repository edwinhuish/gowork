package handler

import (
	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// AiConfigHandler 处理 AI 模型配置端点。
type AiConfigHandler struct {
	configs service.AiConfigService
}

// NewAiConfigHandler 构造 AI 配置 handler。
func NewAiConfigHandler(configs service.AiConfigService) *AiConfigHandler {
	return &AiConfigHandler{configs: configs}
}

// Get 处理 GET /api/tools/ai-config。
func (h *AiConfigHandler) Get(c fuego.ContextNoBody) (dto.AiConfigResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.AiConfigResponse{}, errs.ErrUnauthorized
	}
	return h.configs.Get(c.Request().Context(), actor)
}
