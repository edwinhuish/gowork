package handler

import (
	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// DashboardHandler 处理仪表盘摘要端点。
type DashboardHandler struct {
	dashboard service.DashboardService
}

// NewDashboardHandler 构造仪表盘 handler。
func NewDashboardHandler(dashboard service.DashboardService) *DashboardHandler {
	return &DashboardHandler{dashboard: dashboard}
}

// Summary 处理 GET /api/dashboard/summary。
func (h *DashboardHandler) Summary(c fuego.ContextNoBody) (dto.DashboardSummary, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.DashboardSummary{}, errs.ErrUnauthorized
	}
	return h.dashboard.Summary(c.Request().Context(), actor)
}
