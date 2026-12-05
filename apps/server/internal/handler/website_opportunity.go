package handler

import (
	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// WebsiteOpportunityHandler 处理网站商机端点（只读）。
type WebsiteOpportunityHandler struct {
	opportunities service.WebsiteOpportunityService
}

// NewWebsiteOpportunityHandler 构造网站商机 handler。
func NewWebsiteOpportunityHandler(opportunities service.WebsiteOpportunityService) *WebsiteOpportunityHandler {
	return &WebsiteOpportunityHandler{opportunities: opportunities}
}

// List 处理 GET /api/tools/website-opportunities。
func (h *WebsiteOpportunityHandler) List(c fuego.ContextNoBody) (dto.WebsiteOpportunityList, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.WebsiteOpportunityList{}, errs.ErrUnauthorized
	}
	return h.opportunities.List(c.Request().Context(), actor)
}
