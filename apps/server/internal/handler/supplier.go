package handler

import (
	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// SupplierHandler 处理供应商相关端点：列表与写端点（契约 5c 节）。
//
// 与客户域的差异：供应商是团队共享资产，handler 里没有 scope / 可见性参数，
// 也不做公池判断——口径差异在 service 与契约里，HTTP 层只做取参与文档。
type SupplierHandler struct {
	suppliers service.SupplierService
}

// NewSupplierHandler 构造供应商 handler。
func NewSupplierHandler(suppliers service.SupplierService) *SupplierHandler {
	return &SupplierHandler{suppliers: suppliers}
}

// List 处理 GET /api/suppliers：本团队全量，按更新时间倒序。
func (h *SupplierHandler) List(c fuego.ContextNoBody) (dto.SupplierListResponse, error) {
	p, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.SupplierListResponse{}, errs.ErrUnauthorized
	}
	result, err := h.suppliers.List(c.Request().Context(), p)
	if err != nil {
		return dto.SupplierListResponse{}, err
	}
	return *result, nil
}

// Create 处理 POST /api/suppliers。查重、编码清洗与缺省补齐都在 service。
func (h *SupplierHandler) Create(c fuego.ContextWithBody[dto.SupplierCreateRequest]) (dto.SupplierCreateResponse, error) {
	p, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.SupplierCreateResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.SupplierCreateResponse{}, err
	}
	result, err := h.suppliers.Create(c.Request().Context(), p, body)
	if err != nil {
		return dto.SupplierCreateResponse{}, err
	}
	return *result, nil
}

// Update 处理 PATCH /api/suppliers/{id}：未提交字段保留原值，编码留空即保留。
func (h *SupplierHandler) Update(c fuego.ContextWithBody[dto.SupplierUpdateRequest]) (dto.SupplierUpdateResponse, error) {
	p, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.SupplierUpdateResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.SupplierUpdateResponse{}, err
	}
	result, err := h.suppliers.Update(c.Request().Context(), p, c.PathParam("id"), body)
	if err != nil {
		return dto.SupplierUpdateResponse{}, err
	}
	return *result, nil
}

// BulkDelete 处理 POST /api/suppliers/bulk-delete。删除口径见契约 5c.4：
// 只按团队过滤，deleted 是被删 id 数组（与客户域的完整对象数组不同）。
func (h *SupplierHandler) BulkDelete(c fuego.ContextWithBody[dto.SupplierBulkDeleteRequest]) (dto.SupplierBulkDeleteResponse, error) {
	p, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.SupplierBulkDeleteResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.SupplierBulkDeleteResponse{}, err
	}
	result, err := h.suppliers.BulkDelete(c.Request().Context(), p, body)
	if err != nil {
		return dto.SupplierBulkDeleteResponse{}, err
	}
	return *result, nil
}
