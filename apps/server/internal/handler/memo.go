package handler

import (
	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// MemoHandler 处理备忘相关端点。
type MemoHandler struct {
	memos service.MemoService
}

// NewMemoHandler 构造备忘 handler。
func NewMemoHandler(memos service.MemoService) *MemoHandler {
	return &MemoHandler{memos: memos}
}

// List 处理 GET /api/memos（回收站 ?trash=true，只认字符串 "true"）。
func (h *MemoHandler) List(c fuego.ContextNoBody) (dto.MemoListResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.MemoListResponse{}, errs.ErrUnauthorized
	}
	trash := c.QueryParam("trash") == "true"
	memos, err := h.memos.List(c.Request().Context(), actor, trash)
	if err != nil {
		return dto.MemoListResponse{}, err
	}
	return dto.MemoListResponse{Memos: memos}, nil
}
