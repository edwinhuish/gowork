package handler

import (
	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// KnowledgeAssetHandler 处理知识库素材端点（只读）。
type KnowledgeAssetHandler struct {
	assets service.KnowledgeAssetService
}

// NewKnowledgeAssetHandler 构造知识库素材 handler。
func NewKnowledgeAssetHandler(assets service.KnowledgeAssetService) *KnowledgeAssetHandler {
	return &KnowledgeAssetHandler{assets: assets}
}

// List 处理 GET /api/knowledge/assets。
func (h *KnowledgeAssetHandler) List(c fuego.ContextNoBody) (dto.KnowledgeAssetList, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.KnowledgeAssetList{}, errs.ErrUnauthorized
	}
	return h.assets.List(c.Request().Context(), actor)
}
