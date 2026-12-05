package handler

import (
	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// CustomerHandler 处理客户相关端点：列表与写端点（契约 5b 节）。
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

// Create 处理 POST /api/customers。查重与缺省补齐都在 service。
func (h *CustomerHandler) Create(c fuego.ContextWithBody[dto.CustomerCreateRequest]) (dto.CustomerCreateResponse, error) {
	p, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.CustomerCreateResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.CustomerCreateResponse{}, err
	}
	result, err := h.customers.Create(c.Request().Context(), p, body)
	if err != nil {
		return dto.CustomerCreateResponse{}, err
	}
	return *result, nil
}

// Update 处理 PATCH /api/customers/{id}。全部字段可选，语义见契约 5b.2。
func (h *CustomerHandler) Update(c fuego.ContextWithBody[dto.CustomerUpdateRequest]) (dto.CustomerUpdateResponse, error) {
	p, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.CustomerUpdateResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.CustomerUpdateResponse{}, err
	}
	result, err := h.customers.Update(c.Request().Context(), p, c.PathParam("id"), body)
	if err != nil {
		return dto.CustomerUpdateResponse{}, err
	}
	return *result, nil
}

// BulkDelete 处理 POST /api/customers/bulk-delete。删除口径与级联见契约 5b.3。
//
// 注册在 /api/customers 之后的静态段路由；Fuego 的底层 mux 按「静态优先于通配」
// 匹配，不会被 {id} 吞掉。
func (h *CustomerHandler) BulkDelete(c fuego.ContextWithBody[dto.CustomerBulkDeleteRequest]) (dto.CustomerBulkDeleteResponse, error) {
	p, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.CustomerBulkDeleteResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.CustomerBulkDeleteResponse{}, err
	}
	result, err := h.customers.BulkDelete(c.Request().Context(), p, body)
	if err != nil {
		return dto.CustomerBulkDeleteResponse{}, err
	}
	return *result, nil
}

// CreateActivity 处理 POST /api/customers/{id}/activities。
func (h *CustomerHandler) CreateActivity(c fuego.ContextWithBody[dto.CustomerActivityCreateRequest]) (dto.CustomerActivityCreateResponse, error) {
	p, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.CustomerActivityCreateResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.CustomerActivityCreateResponse{}, err
	}
	result, err := h.customers.CreateActivity(c.Request().Context(), p, c.PathParam("id"), body)
	if err != nil {
		return dto.CustomerActivityCreateResponse{}, err
	}
	return *result, nil
}
