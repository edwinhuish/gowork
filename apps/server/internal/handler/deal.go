package handler

import (
	"strconv"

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

// Stage 处理 PATCH /api/deals/{id}/stage，返回 {deal, customer}。
func (h *DealHandler) Stage(c fuego.ContextWithBody[dto.DealStageRequest]) (dto.DealStageResponse, error) {
	p, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.DealStageResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.DealStageResponse{}, err
	}
	result, err := h.deals.Stage(c.Request().Context(), p, c.PathParam("id"), body)
	if err != nil {
		return dto.DealStageResponse{}, err
	}
	return *result, nil
}

// Lost 处理 POST /api/deals/{id}/lost，返回 {deal}。
func (h *DealHandler) Lost(c fuego.ContextWithBody[dto.DealLostRequest]) (dto.DealLostResponse, error) {
	p, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.DealLostResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.DealLostResponse{}, err
	}
	result, err := h.deals.Lost(c.Request().Context(), p, c.PathParam("id"), body)
	if err != nil {
		return dto.DealLostResponse{}, err
	}
	return *result, nil
}

// AddEvent 处理 POST /api/deals/{id}/events，返回 {deal, event}。
func (h *DealHandler) AddEvent(c fuego.ContextWithBody[dto.DealEventCreateRequest]) (dto.DealEventCreateResponse, error) {
	p, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.DealEventCreateResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.DealEventCreateResponse{}, err
	}
	result, err := h.deals.AddEvent(c.Request().Context(), p, c.PathParam("id"), body)
	if err != nil {
		return dto.DealEventCreateResponse{}, err
	}
	return *result, nil
}

// WinProbability 处理 GET /api/deals/{id}/win-probability，返回五因子胜率。
func (h *DealHandler) WinProbability(c fuego.ContextNoBody) (dto.DealWinProbabilityResponse, error) {
	p, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.DealWinProbabilityResponse{}, errs.ErrUnauthorized
	}
	result, err := h.deals.WinProbability(c.Request().Context(), p, c.PathParam("id"))
	if err != nil {
		return dto.DealWinProbabilityResponse{}, err
	}
	return *result, nil
}

// Archive 处理 POST /api/deals/{id}/archive。
func (h *DealHandler) Archive(c fuego.ContextNoBody) (dto.DealActionResponse, error) {
	p, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.DealActionResponse{}, errs.ErrUnauthorized
	}
	result, err := h.deals.Archive(c.Request().Context(), p, c.PathParam("id"))
	if err != nil {
		return dto.DealActionResponse{}, err
	}
	return *result, nil
}

// Restore 处理 POST /api/deals/{id}/restore。
func (h *DealHandler) Restore(c fuego.ContextNoBody) (dto.DealActionResponse, error) {
	p, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.DealActionResponse{}, errs.ErrUnauthorized
	}
	result, err := h.deals.Restore(c.Request().Context(), p, c.PathParam("id"))
	if err != nil {
		return dto.DealActionResponse{}, err
	}
	return *result, nil
}

// Duplicate 处理 POST /api/deals/{id}/duplicate。
func (h *DealHandler) Duplicate(c fuego.ContextNoBody) (dto.DealActionResponse, error) {
	p, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.DealActionResponse{}, errs.ErrUnauthorized
	}
	result, err := h.deals.Duplicate(c.Request().Context(), p, c.PathParam("id"))
	if err != nil {
		return dto.DealActionResponse{}, err
	}
	return *result, nil
}

// ClosedList 处理 GET /api/deals/closed（关闭商机分页列表）。
func (h *DealHandler) ClosedList(c fuego.ContextNoBody) (dto.DealClosedListResponse, error) {
	p, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.DealClosedListResponse{}, errs.ErrUnauthorized
	}
	var q dto.DealClosedQuery
	q.Keyword = c.QueryParam("keyword")
	q.Status = c.QueryParam("status")
	q.Stage = c.QueryParam("stage")
	q.Month = c.QueryParam("month")
	q.Page, _ = strconv.Atoi(c.QueryParam("page"))
	q.PageSize, _ = strconv.Atoi(c.QueryParam("pageSize"))
	result, err := h.deals.ClosedList(c.Request().Context(), p, q)
	if err != nil {
		return dto.DealClosedListResponse{}, err
	}
	return *result, nil
}

// Delete 处理 DELETE /api/deals/{id}（有关联单据 400，级联清事件与待办）。
func (h *DealHandler) Delete(c fuego.ContextNoBody) (dto.DealDeleteResponse, error) {
	p, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.DealDeleteResponse{}, errs.ErrUnauthorized
	}
	result, err := h.deals.Delete(c.Request().Context(), p, c.PathParam("id"))
	if err != nil {
		return dto.DealDeleteResponse{}, err
	}
	return *result, nil
}

// SetPackagingPlan 处理 PATCH /api/deals/{id}/packaging-plan。
func (h *DealHandler) SetPackagingPlan(c fuego.ContextWithBody[dto.DealPackagingPlanRequest]) (dto.DealActionResponse, error) {
	p, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.DealActionResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.DealActionResponse{}, err
	}
	result, err := h.deals.SetPackagingPlan(c.Request().Context(), p, c.PathParam("id"), body)
	if err != nil {
		return dto.DealActionResponse{}, err
	}
	return *result, nil
}

// GenerateCustoms 处理 POST /api/deals/{id}/generate-customs。
func (h *DealHandler) GenerateCustoms(c fuego.ContextNoBody) (dto.DealCustomsResponse, error) {
	p, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.DealCustomsResponse{}, errs.ErrUnauthorized
	}
	result, err := h.deals.GenerateCustoms(c.Request().Context(), p, c.PathParam("id"))
	if err != nil {
		return dto.DealCustomsResponse{}, err
	}
	return *result, nil
}
