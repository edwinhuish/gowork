package handler

import (
	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// CustomerHandler 处理客户相关端点。目前只有列表。
type CustomerHandler struct {
	customers service.CustomerService
}

// NewCustomerHandler 构造客户 handler。
func NewCustomerHandler(customers service.CustomerService) *CustomerHandler {
	return &CustomerHandler{customers: customers}
}

// List 处理 GET /api/customers?scope=mine|public|team。
//
// scope 缺省为 "mine"：Node 侧是 `req.query.scope || "mine"`，空串也按 mine 处理。
// 非法值不在 handler 里判，交给 service 统一回 400「客户范围参数无效」。
func (h *CustomerHandler) List(c fuego.ContextNoBody) (dto.CustomerListResponse, error) {
	p, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.CustomerListResponse{}, errs.ErrUnauthorized
	}

	scope := c.QueryParam("scope")
	if scope == "" {
		scope = service.CustomerScopeMine
	}

	result, err := h.customers.List(c.Request().Context(), p, scope)
	if err != nil {
		return dto.CustomerListResponse{}, err
	}
	return *result, nil
}
