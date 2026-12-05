package handler

import (
	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// CaseStudyHandler 处理案例端点。
type CaseStudyHandler struct {
	caseStudies service.CaseStudyService
}

// NewCaseStudyHandler 构造案例 handler。
func NewCaseStudyHandler(caseStudies service.CaseStudyService) *CaseStudyHandler {
	return &CaseStudyHandler{caseStudies: caseStudies}
}

// List 处理 GET /api/case-studies。
func (h *CaseStudyHandler) List(c fuego.ContextNoBody) (dto.CaseStudyListResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.CaseStudyListResponse{}, errs.ErrUnauthorized
	}
	list, err := h.caseStudies.List(c.Request().Context(), actor)
	if err != nil {
		return dto.CaseStudyListResponse{}, err
	}
	return dto.CaseStudyListResponse{CaseStudies: list}, nil
}
