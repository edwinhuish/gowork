package handler

import (
	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// LeadHandler 处理线索相关端点（列表 + 写端点，契约 6/6a 节）。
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

// Create 处理 POST /api/leads。
func (h *LeadHandler) Create(c fuego.ContextWithBody[dto.LeadCreateRequest]) (dto.LeadCreateResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.LeadCreateResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.LeadCreateResponse{}, err
	}
	result, err := h.leads.Create(c.Request().Context(), actor, body)
	if err != nil {
		return dto.LeadCreateResponse{}, err
	}
	return *result, nil
}

// Update 处理 PATCH /api/leads/{id}。
func (h *LeadHandler) Update(c fuego.ContextWithBody[dto.LeadUpdateRequest]) (dto.LeadUpdateResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.LeadUpdateResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.LeadUpdateResponse{}, err
	}
	result, err := h.leads.Update(c.Request().Context(), actor, c.PathParam("id"), body)
	if err != nil {
		return dto.LeadUpdateResponse{}, err
	}
	return *result, nil
}

// Delete 处理 DELETE /api/leads/{id}（移入回收站）。
//
// Node 的请求体可空（reason 缺省空串）；Go 侧 Body 解析失败或没有 body 时按空请求处理。
func (h *LeadHandler) Delete(c fuego.ContextWithBody[dto.LeadDeleteRequest]) (dto.LeadDeleteResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.LeadDeleteResponse{}, errs.ErrUnauthorized
	}
	req := dto.LeadDeleteRequest{}
	if body, err := c.Body(); err == nil {
		req = body
	}
	result, err := h.leads.Delete(c.Request().Context(), actor, c.PathParam("id"), req)
	if err != nil {
		return dto.LeadDeleteResponse{}, err
	}
	return *result, nil
}

// Restore 处理 POST /api/leads/{id}/restore。
func (h *LeadHandler) Restore(c fuego.ContextNoBody) (dto.LeadRestoreResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.LeadRestoreResponse{}, errs.ErrUnauthorized
	}
	result, err := h.leads.Restore(c.Request().Context(), actor, c.PathParam("id"))
	if err != nil {
		return dto.LeadRestoreResponse{}, err
	}
	return *result, nil
}

// PermanentDelete 处理 DELETE /api/leads/{id}/permanent。
func (h *LeadHandler) PermanentDelete(c fuego.ContextNoBody) (dto.LeadPermanentDeleteResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.LeadPermanentDeleteResponse{}, errs.ErrUnauthorized
	}
	result, err := h.leads.PermanentDelete(c.Request().Context(), actor, c.PathParam("id"))
	if err != nil {
		return dto.LeadPermanentDeleteResponse{}, err
	}
	return *result, nil
}

// CreateActivity 处理 POST /api/leads/{id}/activities。
func (h *LeadHandler) CreateActivity(c fuego.ContextWithBody[dto.LeadActivityCreateRequest]) (dto.LeadActivityCreateResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.LeadActivityCreateResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.LeadActivityCreateResponse{}, err
	}
	result, err := h.leads.CreateActivity(c.Request().Context(), actor, c.PathParam("id"), body)
	if err != nil {
		return dto.LeadActivityCreateResponse{}, err
	}
	return *result, nil
}
