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

// Create 处理 POST /api/memos。
func (h *MemoHandler) Create(c fuego.ContextWithBody[dto.MemoCreateRequest]) (dto.MemoCreateResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.MemoCreateResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.MemoCreateResponse{}, err
	}
	result, err := h.memos.Create(c.Request().Context(), actor, body)
	if err != nil {
		return dto.MemoCreateResponse{}, err
	}
	return *result, nil
}

// Update 处理 PATCH /api/memos/{id}。
func (h *MemoHandler) Update(c fuego.ContextWithBody[dto.MemoUpdateRequest]) (dto.MemoUpdateResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.MemoUpdateResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.MemoUpdateResponse{}, err
	}
	result, err := h.memos.Update(c.Request().Context(), actor, c.PathParam("id"), body)
	if err != nil {
		return dto.MemoUpdateResponse{}, err
	}
	return *result, nil
}

// Delete 处理 DELETE /api/memos/{id}（软删除，进回收站；幂等）。
func (h *MemoHandler) Delete(c fuego.ContextNoBody) (dto.MemoDeleteResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.MemoDeleteResponse{}, errs.ErrUnauthorized
	}
	result, err := h.memos.Delete(c.Request().Context(), actor, c.PathParam("id"))
	if err != nil {
		return dto.MemoDeleteResponse{}, err
	}
	return *result, nil
}

// Restore 处理 POST /api/memos/{id}/restore。
func (h *MemoHandler) Restore(c fuego.ContextNoBody) (dto.MemoUpdateResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.MemoUpdateResponse{}, errs.ErrUnauthorized
	}
	result, err := h.memos.Restore(c.Request().Context(), actor, c.PathParam("id"))
	if err != nil {
		return dto.MemoUpdateResponse{}, err
	}
	return *result, nil
}

// DeletePermanent 处理 DELETE /api/memos/{id}/permanent。
func (h *MemoHandler) DeletePermanent(c fuego.ContextNoBody) (dto.MemoDeleteResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.MemoDeleteResponse{}, errs.ErrUnauthorized
	}
	result, err := h.memos.DeletePermanent(c.Request().Context(), actor, c.PathParam("id"))
	if err != nil {
		return dto.MemoDeleteResponse{}, err
	}
	return *result, nil
}
