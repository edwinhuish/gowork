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

// Create 处理 POST /api/case-studies。
func (h *CaseStudyHandler) Create(c fuego.ContextWithBody[dto.CaseStudyCreateRequest]) (dto.CaseStudyCreateResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.CaseStudyCreateResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.CaseStudyCreateResponse{}, err
	}
	result, err := h.caseStudies.Create(c.Request().Context(), actor, body)
	if err != nil {
		return dto.CaseStudyCreateResponse{}, err
	}
	return *result, nil
}

// Publish 处理 PATCH /api/case-studies/{id}/publish。
func (h *CaseStudyHandler) Publish(c fuego.ContextNoBody) (dto.CaseStudyPublishResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.CaseStudyPublishResponse{}, errs.ErrUnauthorized
	}
	result, err := h.caseStudies.Publish(c.Request().Context(), actor, c.PathParam("id"))
	if err != nil {
		return dto.CaseStudyPublishResponse{}, err
	}
	return *result, nil
}
