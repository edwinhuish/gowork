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

// ---- 批次 2（契约 6a.7-6a.9）：指派 / 社交触达 / 转化 ----

// AssignableMembers 处理 GET /api/leads/assignable-members。
func (h *LeadHandler) AssignableMembers(c fuego.ContextNoBody) (dto.LeadAssignableMembersResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.LeadAssignableMembersResponse{}, errs.ErrUnauthorized
	}
	members, err := h.leads.AssignableMembers(c.Request().Context(), actor)
	if err != nil {
		return dto.LeadAssignableMembersResponse{}, err
	}
	return dto.LeadAssignableMembersResponse{Members: members}, nil
}

// Assignments 处理 GET /api/leads/assignments。
func (h *LeadHandler) Assignments(c fuego.ContextNoBody) (dto.LeadAssignmentsResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.LeadAssignmentsResponse{}, errs.ErrUnauthorized
	}
	rows, err := h.leads.Assignments(c.Request().Context(), actor)
	if err != nil {
		return dto.LeadAssignmentsResponse{}, err
	}
	return dto.LeadAssignmentsResponse{Assignments: rows}, nil
}

// Assign 处理 POST /api/leads/{id}/assign。
func (h *LeadHandler) Assign(c fuego.ContextWithBody[dto.LeadAssignRequest]) (dto.LeadAssignResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.LeadAssignResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.LeadAssignResponse{}, err
	}
	result, err := h.leads.Assign(c.Request().Context(), actor, c.PathParam("id"), body)
	if err != nil {
		return dto.LeadAssignResponse{}, err
	}
	return *result, nil
}

// BulkAssign 处理 POST /api/leads/bulk-assign。
func (h *LeadHandler) BulkAssign(c fuego.ContextWithBody[dto.LeadBulkAssignRequest]) (dto.LeadBulkAssignResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.LeadBulkAssignResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.LeadBulkAssignResponse{}, err
	}
	result, err := h.leads.BulkAssign(c.Request().Context(), actor, body)
	if err != nil {
		return dto.LeadBulkAssignResponse{}, err
	}
	return *result, nil
}

// SocialTouch 处理 POST /api/leads/{id}/social-touch。
func (h *LeadHandler) SocialTouch(c fuego.ContextWithBody[dto.LeadSocialTouchRequest]) (dto.LeadSocialTouchResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.LeadSocialTouchResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.LeadSocialTouchResponse{}, err
	}
	result, err := h.leads.SocialTouch(c.Request().Context(), actor, c.PathParam("id"), body)
	if err != nil {
		return dto.LeadSocialTouchResponse{}, err
	}
	return *result, nil
}

// ConversionPreview 处理 GET /api/leads/{id}/conversion-preview。
func (h *LeadHandler) ConversionPreview(c fuego.ContextNoBody) (dto.LeadConversionPreviewResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.LeadConversionPreviewResponse{}, errs.ErrUnauthorized
	}
	result, err := h.leads.ConversionPreview(c.Request().Context(), actor, c.PathParam("id"))
	if err != nil {
		return dto.LeadConversionPreviewResponse{}, err
	}
	return *result, nil
}

// Convert 处理 POST /api/leads/{id}/convert。
func (h *LeadHandler) Convert(c fuego.ContextWithBody[dto.LeadConvertRequest]) (dto.LeadConvertResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.LeadConvertResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.LeadConvertResponse{}, err
	}
	result, err := h.leads.Convert(c.Request().Context(), actor, c.PathParam("id"), body)
	if err != nil {
		return dto.LeadConvertResponse{}, err
	}
	return *result, nil
}

// SendEmail 处理 POST /api/leads/{id}/send-email（契约 6x 节，批次 F4）。
func (h *LeadHandler) SendEmail(c fuego.ContextWithBody[dto.LeadSendEmailRequest]) (dto.LeadSendEmailResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.LeadSendEmailResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.LeadSendEmailResponse{}, err
	}
	result, err := h.leads.SendEmail(c.Request().Context(), actor, c.PathParam("id"), body)
	if err != nil {
		return dto.LeadSendEmailResponse{}, err
	}
	return *result, nil
}
