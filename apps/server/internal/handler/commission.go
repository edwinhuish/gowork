package handler

import (
	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// CommissionHandler 处理提成模块的查询端点。
type CommissionHandler struct {
	commission service.CommissionService
}

// NewCommissionHandler 构造提成 handler。
func NewCommissionHandler(commission service.CommissionService) *CommissionHandler {
	return &CommissionHandler{commission: commission}
}

// Products 处理 GET /api/commission/products。
func (h *CommissionHandler) Products(c fuego.ContextNoBody) (dto.CommissionProductsResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.CommissionProductsResponse{}, errs.ErrUnauthorized
	}
	return h.commission.ListProducts(c.Request().Context(), actor)
}

// SalesRecords 处理 GET /api/commission/sales-records：?month 缺省当月，?ownerId 缺省全团队。
func (h *CommissionHandler) SalesRecords(c fuego.ContextNoBody) (dto.CommissionSalesRecordsResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.CommissionSalesRecordsResponse{}, errs.ErrUnauthorized
	}
	return h.commission.ListSalesRecords(
		c.Request().Context(), actor, c.QueryParam("month"), c.QueryParam("ownerId"))
}

// Calculations 处理 GET /api/commission/calculations：?month 缺省当月，?ownerId 缺省全团队。
func (h *CommissionHandler) Calculations(c fuego.ContextNoBody) (dto.CommissionCalculationsResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.CommissionCalculationsResponse{}, errs.ErrUnauthorized
	}
	return h.commission.ListCalculations(
		c.Request().Context(), actor, c.QueryParam("month"), c.QueryParam("ownerId"))
}
