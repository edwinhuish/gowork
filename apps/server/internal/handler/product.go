package handler

import (
	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// ProductHandler 处理产品端点。
type ProductHandler struct {
	products service.ProductService
}

// NewProductHandler 构造产品 handler。
func NewProductHandler(products service.ProductService) *ProductHandler {
	return &ProductHandler{products: products}
}

// List 处理 GET /api/tools/products。
func (h *ProductHandler) List(c fuego.ContextNoBody) (dto.ProductListResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.ProductListResponse{}, errs.ErrUnauthorized
	}
	return h.products.List(c.Request().Context(), actor)
}
