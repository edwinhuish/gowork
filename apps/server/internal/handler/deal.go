package handler

import (
	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// DealHandler 处理商机相关端点。目前只含列表。
type DealHandler struct {
	deals service.DealService
}

// NewDealHandler 构造商机 handler。
func NewDealHandler(deals service.DealService) *DealHandler {
	return &DealHandler{deals: deals}
}

// List 处理 GET /api/deals，返回 {deals, events}。
func (h *DealHandler) List(c fuego.ContextNoBody) (dto.DealListResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.DealListResponse{}, errs.ErrUnauthorized
	}

	deals, events, err := h.deals.List(c.Request().Context(), actor)
	if err != nil {
		return dto.DealListResponse{}, err
	}
	return dto.DealListResponse{Deals: deals, Events: events}, nil
}
