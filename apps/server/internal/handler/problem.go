package handler

import (
	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// ProblemHandler 处理问题端点。
type ProblemHandler struct {
	problems service.ProblemService
}

// NewProblemHandler 构造问题 handler。
func NewProblemHandler(problems service.ProblemService) *ProblemHandler {
	return &ProblemHandler{problems: problems}
}

// List 处理 GET /api/problems。
func (h *ProblemHandler) List(c fuego.ContextNoBody) (dto.ProblemListResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.ProblemListResponse{}, errs.ErrUnauthorized
	}
	list, err := h.problems.List(c.Request().Context(), actor)
	if err != nil {
		return dto.ProblemListResponse{}, err
	}
	return dto.ProblemListResponse{Problems: list}, nil
}

// Create 处理 POST /api/problems。
func (h *ProblemHandler) Create(c fuego.ContextWithBody[dto.ProblemCreateRequest]) (dto.ProblemCreateResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.ProblemCreateResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.ProblemCreateResponse{}, err
	}
	result, err := h.problems.Create(c.Request().Context(), actor, body)
	if err != nil {
		return dto.ProblemCreateResponse{}, err
	}
	return *result, nil
}

// Update 处理 PATCH /api/problems/{id}。
func (h *ProblemHandler) Update(c fuego.ContextWithBody[dto.ProblemUpdateRequest]) (dto.ProblemUpdateResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.ProblemUpdateResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.ProblemUpdateResponse{}, err
	}
	result, err := h.problems.Update(c.Request().Context(), actor, c.PathParam("id"), body)
	if err != nil {
		return dto.ProblemUpdateResponse{}, err
	}
	return *result, nil
}

// UpdateStatus 处理 PATCH /api/problems/{id}/status。
func (h *ProblemHandler) UpdateStatus(c fuego.ContextWithBody[dto.ProblemStatusRequest]) (dto.ProblemUpdateResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.ProblemUpdateResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.ProblemUpdateResponse{}, err
	}
	result, err := h.problems.UpdateStatus(c.Request().Context(), actor, c.PathParam("id"), body)
	if err != nil {
		return dto.ProblemUpdateResponse{}, err
	}
	return *result, nil
}

// Delete 处理 DELETE /api/problems/{id}。
func (h *ProblemHandler) Delete(c fuego.ContextNoBody) (dto.ProblemDeleteResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.ProblemDeleteResponse{}, errs.ErrUnauthorized
	}
	result, err := h.problems.Delete(c.Request().Context(), actor, c.PathParam("id"))
	if err != nil {
		return dto.ProblemDeleteResponse{}, err
	}
	return *result, nil
}
