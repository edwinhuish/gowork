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

// Create 处理 POST /api/deals，返回 {deal, recommendation}。
func (h *DealHandler) Create(c fuego.ContextWithBody[dto.DealCreateRequest]) (dto.DealCreateResponse, error) {
	p, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.DealCreateResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.DealCreateResponse{}, err
	}
	result, err := h.deals.Create(c.Request().Context(), p, body)
	if err != nil {
		return dto.DealCreateResponse{}, err
	}
	return *result, nil
}

// Update 处理 PATCH /api/deals/{id}，返回 {deal}。
func (h *DealHandler) Update(c fuego.ContextWithBody[dto.DealUpdateRequest]) (dto.DealUpdateResponse, error) {
	p, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.DealUpdateResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.DealUpdateResponse{}, err
	}
	result, err := h.deals.Update(c.Request().Context(), p, c.PathParam("id"), body)
	if err != nil {
		return dto.DealUpdateResponse{}, err
	}
	return *result, nil
}
