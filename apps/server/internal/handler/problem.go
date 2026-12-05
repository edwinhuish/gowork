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
