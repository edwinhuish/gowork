package handler

import (
	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// LeadHandler 处理线索相关端点。目前只含列表。
type LeadHandler struct {
	leads service.LeadService
}

// NewLeadHandler 构造线索 handler。
func NewLeadHandler(leads service.LeadService) *LeadHandler {
	return &LeadHandler{leads: leads}
}

// List 处理 GET /api/leads（含 ?trash=true）。
//
// trash 严格与 Node 一致，只认字符串 "true"；其它取值（含 "1"、缺省）都按未回收处理。
func (h *LeadHandler) List(c fuego.ContextNoBody) (dto.LeadListResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.LeadListResponse{}, errs.ErrUnauthorized
	}
	trash := c.QueryParam("trash") == "true"

	leads, err := h.leads.List(c.Request().Context(), actor, trash)
	if err != nil {
		return dto.LeadListResponse{}, err
	}
	return dto.LeadListResponse{Leads: leads}, nil
}
