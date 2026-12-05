package handler

import (
	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// ExamHandler 处理考试端点。
type ExamHandler struct {
	exams *service.ExamService
}

// NewExamHandler 构造考试 handler。
func NewExamHandler(exams *service.ExamService) *ExamHandler {
	return &ExamHandler{exams: exams}
}

// List 处理 GET /api/exams → {exams, report, canManage, candidates}。
func (h *ExamHandler) List(c fuego.ContextNoBody) (dto.ExamsResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.ExamsResponse{}, errs.ErrUnauthorized
	}
	return h.exams.List(c.Request().Context(), actor)
}
