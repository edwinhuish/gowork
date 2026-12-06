package handler

import (
	"context"

	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// OrderHandler 处理订单域端点。
type OrderHandler struct {
	orders *service.OrderWriteService
}

// NewOrderHandler 构造订单 handler。
func NewOrderHandler(orders *service.OrderWriteService) *OrderHandler {
	return &OrderHandler{orders: orders}
}

func actorFrom(ctx context.Context) (*ctxs.Principal, error) {
	actor, ok := ctxs.ActorFrom(ctx)
	if !ok {
		return nil, errs.ErrUnauthorized
	}
	return actor, nil
}

// Summary 处理 GET /api/orders/summary。
func (h *OrderHandler) Summary(c fuego.ContextNoBody) (dto.OrderSummaryResponse, error) {
	actor, err := actorFrom(c)
	if err != nil {
		return dto.OrderSummaryResponse{}, err
	}
	resp, err := h.orders.Summary(c.Request().Context(), actor)
	if err != nil {
		return dto.OrderSummaryResponse{}, err
	}
	return *resp, nil
}

// List 处理 GET /api/orders。
func (h *OrderHandler) List(c fuego.ContextNoBody) (dto.OrderListResponse, error) {
	actor, err := actorFrom(c)
	if err != nil {
		return dto.OrderListResponse{}, err
	}
	resp, err := h.orders.List(c.Request().Context(), actor)
	if err != nil {
		return dto.OrderListResponse{}, err
	}
	return *resp, nil
}

// Detail 处理 GET /api/orders/{id}。
func (h *OrderHandler) Detail(c fuego.ContextNoBody) (dto.OrderDetailResponse, error) {
	actor, err := actorFrom(c)
	if err != nil {
		return dto.OrderDetailResponse{}, err
	}
	resp, err := h.orders.Detail(c.Request().Context(), actor, c.Request().PathValue("id"))
	if err != nil {
		return dto.OrderDetailResponse{}, err
	}
	return dto.OrderDetailResponse{
		Order:  resp,
		Events: resp.Events,
		Files:  resp.Files,
	}, nil
}

// Create 处理 POST /api/orders。
func (h *OrderHandler) Create(c fuego.ContextWithBody[dto.OrderCreateRequest]) (dto.OrderWrappedResponse, error) {
	actor, err := actorFrom(c.Request().Context())
	if err != nil {
		return dto.OrderWrappedResponse{}, err
	}
	body, err := c.Body()
	if err != nil {
		return dto.OrderWrappedResponse{}, err
	}
	resp, err := h.orders.Create(c.Request().Context(), actor, body)
	if err != nil {
		return dto.OrderWrappedResponse{}, err
	}
	return *resp, nil
}

// Update 处理 PATCH /api/orders/{id}。
func (h *OrderHandler) Update(c fuego.ContextWithBody[dto.OrderUpdateRequest]) (dto.OrderWrappedResponse, error) {
	actor, err := actorFrom(c.Request().Context())
	if err != nil {
		return dto.OrderWrappedResponse{}, err
	}
	body, err := c.Body()
	if err != nil {
		return dto.OrderWrappedResponse{}, err
	}
	resp, err := h.orders.Update(c.Request().Context(), actor, c.Request().PathValue("id"), body)
	if err != nil {
		return dto.OrderWrappedResponse{}, err
	}
	return *resp, nil
}

// ChangeStatus 处理 POST /api/orders/{id}/status。
func (h *OrderHandler) ChangeStatus(c fuego.ContextWithBody[dto.OrderStatusRequest]) (dto.OrderStatusResponse, error) {
	actor, err := actorFrom(c.Request().Context())
	if err != nil {
		return dto.OrderStatusResponse{}, err
	}
	body, err := c.Body()
	if err != nil {
		return dto.OrderStatusResponse{}, err
	}
	resp, err := h.orders.ChangeStatus(c.Request().Context(), actor, c.Request().PathValue("id"), body)
	if err != nil {
		return dto.OrderStatusResponse{}, err
	}
	return *resp, nil
}

// AddNote 处理 POST /api/orders/{id}/notes。
func (h *OrderHandler) AddNote(c fuego.ContextWithBody[dto.OrderNoteRequest]) (dto.OrderNoteResponse, error) {
	actor, err := actorFrom(c.Request().Context())
	if err != nil {
		return dto.OrderNoteResponse{}, err
	}
	body, err := c.Body()
	if err != nil {
		return dto.OrderNoteResponse{}, err
	}
	resp, err := h.orders.AddNote(c.Request().Context(), actor, c.Request().PathValue("id"), body)
	if err != nil {
		return dto.OrderNoteResponse{}, err
	}
	return *resp, nil
}

// CreateFile 处理 POST /api/orders/{id}/files。
func (h *OrderHandler) CreateFile(c fuego.ContextWithBody[dto.OrderFileCreateRequest]) (dto.OrderFileWrappedResponse, error) {
	actor, err := actorFrom(c.Request().Context())
	if err != nil {
		return dto.OrderFileWrappedResponse{}, err
	}
	body, err := c.Body()
	if err != nil {
		return dto.OrderFileWrappedResponse{}, err
	}
	resp, err := h.orders.CreateFile(c.Request().Context(), actor, c.Request().PathValue("id"), body)
	if err != nil {
		return dto.OrderFileWrappedResponse{}, err
	}
	return dto.OrderFileWrappedResponse{File: *resp}, nil
}

// UpdateFile 处理 PATCH /api/orders/{id}/files/{fileId}。
func (h *OrderHandler) UpdateFile(c fuego.ContextWithBody[dto.OrderFileUpdateRequest]) (dto.OrderFileWrappedResponse, error) {
	actor, err := actorFrom(c.Request().Context())
	if err != nil {
		return dto.OrderFileWrappedResponse{}, err
	}
	body, err := c.Body()
	if err != nil {
		return dto.OrderFileWrappedResponse{}, err
	}
	resp, err := h.orders.UpdateFile(c.Request().Context(), actor,
		c.Request().PathValue("id"), c.Request().PathValue("fileId"), body)
	if err != nil {
		return dto.OrderFileWrappedResponse{}, err
	}
	return dto.OrderFileWrappedResponse{File: *resp}, nil
}

// DeleteFile 处理 DELETE /api/orders/{id}/files/{fileId}。
func (h *OrderHandler) DeleteFile(c fuego.ContextNoBody) (dto.OrderFileDeleteResponse, error) {
	actor, err := actorFrom(c)
	if err != nil {
		return dto.OrderFileDeleteResponse{}, err
	}
	if err := h.orders.DeleteFile(c.Request().Context(), actor,
		c.Request().PathValue("id"), c.Request().PathValue("fileId")); err != nil {
		return dto.OrderFileDeleteResponse{}, err
	}
	return dto.OrderFileDeleteResponse{OK: true}, nil
}

// Recalc 处理 POST /api/orders/{id}/recalc。
func (h *OrderHandler) Recalc(c fuego.ContextNoBody) (dto.OrderRecalcResponse, error) {
	actor, err := actorFrom(c)
	if err != nil {
		return dto.OrderRecalcResponse{}, err
	}
	resp, err := h.orders.Recalc(c.Request().Context(), actor, c.Request().PathValue("id"))
	if err != nil {
		return dto.OrderRecalcResponse{}, err
	}
	return *resp, nil
}

// Backfill 处理 POST /api/orders/backfill。
func (h *OrderHandler) Backfill(c fuego.ContextWithBody[dto.OrderBackfillRequest]) (dto.OrderBackfillResponse, error) {
	actor, err := actorFrom(c.Request().Context())
	if err != nil {
		return dto.OrderBackfillResponse{}, err
	}
	body, err := c.Body()
	if err != nil {
		return dto.OrderBackfillResponse{}, err
	}
	resp, err := h.orders.Backfill(c.Request().Context(), actor, body)
	if err != nil {
		return dto.OrderBackfillResponse{}, err
	}
	return *resp, nil
}
