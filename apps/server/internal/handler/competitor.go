package handler

import (
	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// CompetitorHandler 处理竞争对手端点。
type CompetitorHandler struct {
	competitors service.CompetitorService
}

// NewCompetitorHandler 构造竞争对手 handler。
func NewCompetitorHandler(competitors service.CompetitorService) *CompetitorHandler {
	return &CompetitorHandler{competitors: competitors}
}

// List 处理 GET /api/competitors。
func (h *CompetitorHandler) List(c fuego.ContextNoBody) (dto.CompetitorListResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.CompetitorListResponse{}, errs.ErrUnauthorized
	}
	list, err := h.competitors.List(c.Request().Context(), actor)
	if err != nil {
		return dto.CompetitorListResponse{}, err
	}
	return dto.CompetitorListResponse{Competitors: list}, nil
}

// Create 处理 POST /api/competitors。
func (h *CompetitorHandler) Create(c fuego.ContextWithBody[dto.CompetitorCreateRequest]) (dto.CompetitorWriteResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.CompetitorWriteResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.CompetitorWriteResponse{}, err
	}
	resp, err := h.competitors.Create(c.Request().Context(), actor, body)
	if err != nil {
		return dto.CompetitorWriteResponse{}, err
	}
	return *resp, nil
}

// UpdateThreat 处理 PATCH /api/competitors/{id}/threat。
func (h *CompetitorHandler) UpdateThreat(c fuego.ContextWithBody[dto.CompetitorThreatRequest]) (dto.CompetitorWriteResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.CompetitorWriteResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.CompetitorWriteResponse{}, err
	}
	resp, err := h.competitors.UpdateThreat(c.Request().Context(), actor, c.Request().PathValue("id"), body)
	if err != nil {
		return dto.CompetitorWriteResponse{}, err
	}
	return *resp, nil
}
