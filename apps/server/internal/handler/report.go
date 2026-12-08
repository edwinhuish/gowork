package handler

import (
	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// ReportHandler 处理报表与团队看板的五个端点（契约 8f，TODO D1）：
// 排行榜、徽章、批量跟进待办、经营快照与快照备注。
type ReportHandler struct {
	reports service.ReportService
}

// NewReportHandler 构造报表 handler。
func NewReportHandler(reports service.ReportService) *ReportHandler {
	return &ReportHandler{reports: reports}
}

// Leaderboard 处理 GET /api/dashboard/leaderboard。
func (h *ReportHandler) Leaderboard(c fuego.ContextNoBody) (dto.ReportLeaderboardResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.ReportLeaderboardResponse{}, errs.ErrUnauthorized
	}
	return h.reports.Leaderboard(c.Request().Context(), actor, c.QueryParam("period"))
}

// Badges 处理 GET /api/dashboard/badges。
func (h *ReportHandler) Badges(c fuego.ContextNoBody) (dto.ReportBadgesResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.ReportBadgesResponse{}, errs.ErrUnauthorized
	}
	return h.reports.Badges(c.Request().Context(), actor)
}

// PriorityTasksBatch 处理 POST /api/dashboard/priority-tasks/batch-process。
func (h *ReportHandler) PriorityTasksBatch(c fuego.ContextNoBody) (dto.ReportPriorityBatchResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.ReportPriorityBatchResponse{}, errs.ErrUnauthorized
	}
	return h.reports.PriorityTasksBatch(c.Request().Context(), actor)
}

// Executive 处理 GET /api/reports/executive。
func (h *ReportHandler) Executive(c fuego.ContextNoBody) (dto.ReportExecutiveResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.ReportExecutiveResponse{}, errs.ErrUnauthorized
	}
	return h.reports.Executive(c.Request().Context(), actor)
}

// SaveExecutiveNote 处理 PATCH /api/reports/executive/note。
func (h *ReportHandler) SaveExecutiveNote(c fuego.ContextWithBody[dto.ReportExecutiveNoteRequest]) (dto.ReportExecutiveNoteResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.ReportExecutiveNoteResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.ReportExecutiveNoteResponse{}, err
	}
	return h.reports.SaveExecutiveNote(c.Request().Context(), actor, body.Note)
}
