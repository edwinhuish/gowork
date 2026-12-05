package handler

import (
	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// DashboardHandler 处理仪表盘摘要与导入导出任务两个端点。
//
// 两者在 Node 中属于不同路由文件，但都属于首屏 refreshAll 的数据源，
// 合在一个 handler 里装配更省一层，服务层仍然各自独立。
type DashboardHandler struct {
	dashboard    service.DashboardService
	importExport service.ImportExportService
}

// NewDashboardHandler 构造仪表盘 handler。
func NewDashboardHandler(dashboard service.DashboardService, importExport service.ImportExportService) *DashboardHandler {
	return &DashboardHandler{dashboard: dashboard, importExport: importExport}
}

// Summary 处理 GET /api/dashboard/summary。
func (h *DashboardHandler) Summary(c fuego.ContextNoBody) (dto.DashboardSummary, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.DashboardSummary{}, errs.ErrUnauthorized
	}
	return h.dashboard.Summary(c.Request().Context(), actor)
}

// Jobs 处理 GET /api/import-export/jobs。
func (h *DashboardHandler) Jobs(c fuego.ContextNoBody) (dto.JobsResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.JobsResponse{}, errs.ErrUnauthorized
	}
	jobs, err := h.importExport.Jobs(c.Request().Context(), actor)
	if err != nil {
		return dto.JobsResponse{}, err
	}
	return dto.JobsResponse{Jobs: jobs}, nil
}
