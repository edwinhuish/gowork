package handler

import (
	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// ShipmentHandler 处理发货单端点。
type ShipmentHandler struct {
	shipments service.ShipmentService
}

// NewShipmentHandler 构造发货单 handler。
func NewShipmentHandler(shipments service.ShipmentService) *ShipmentHandler {
	return &ShipmentHandler{shipments: shipments}
}

// List 处理 GET /api/tools/shipments。
func (h *ShipmentHandler) List(c fuego.ContextNoBody) (dto.ShipmentListResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.ShipmentListResponse{}, errs.ErrUnauthorized
	}
	list, err := h.shipments.List(c.Request().Context(), actor)
	if err != nil {
		return dto.ShipmentListResponse{}, err
	}
	return dto.ShipmentListResponse{Shipments: list}, nil
}
