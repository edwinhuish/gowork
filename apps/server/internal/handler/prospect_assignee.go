package handler

import (
	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// ProspectAssigneeHandler 处理公海负责人下拉端点。
type ProspectAssigneeHandler struct {
	assignees service.ProspectAssigneeService
}

// NewProspectAssigneeHandler 构造公海负责人 handler。
func NewProspectAssigneeHandler(assignees service.ProspectAssigneeService) *ProspectAssigneeHandler {
	return &ProspectAssigneeHandler{assignees: assignees}
}

// List 处理 GET /api/prospect-list/assignees。
func (h *ProspectAssigneeHandler) List(c fuego.ContextNoBody) (dto.ProspectAssigneesResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.ProspectAssigneesResponse{}, errs.ErrUnauthorized
	}
	assignees, err := h.assignees.List(c.Request().Context(), actor)
	if err != nil {
		return dto.ProspectAssigneesResponse{}, err
	}
	return dto.ProspectAssigneesResponse{Assignees: assignees}, nil
}
