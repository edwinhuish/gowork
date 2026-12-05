package handler

import (
	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// OcrJobHandler 处理 OCR 任务端点（当前只读）。
type OcrJobHandler struct {
	jobs service.OcrJobService
}

// NewOcrJobHandler 构造 OCR 任务 handler。
func NewOcrJobHandler(jobs service.OcrJobService) *OcrJobHandler {
	return &OcrJobHandler{jobs: jobs}
}

// Current 处理 GET /api/tools/ocr/jobs/current。
func (h *OcrJobHandler) Current(c fuego.ContextNoBody) (dto.OcrJobEnvelope, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.OcrJobEnvelope{}, errs.ErrUnauthorized
	}
	job, err := h.jobs.Current(c.Request().Context(), actor)
	if err != nil {
		return dto.OcrJobEnvelope{}, err
	}
	// 契约要求 Cache-Control: no-store。
	c.Response().Header().Set("Cache-Control", "no-store")
	return dto.OcrJobEnvelope{Job: job}, nil
}
