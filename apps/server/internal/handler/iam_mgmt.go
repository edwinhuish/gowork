package handler

import (
	"context"
	"strconv"

	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// 本文件是成员与组织端点（TODO C1）的 HTTP 适配：8 条路由共用一个 handler。
// 业务校验与事务都在 service（iam_mgmt.go），这里只做取参、取 actor、调服务。

// IamMgmtHandler 承载成员与组织的全部端点。
type IamMgmtHandler struct {
	svc service.IamMgmtService
}

// NewIamMgmtHandler 构造。
func NewIamMgmtHandler(svc service.IamMgmtService) *IamMgmtHandler {
	return &IamMgmtHandler{svc: svc}
}

// actor 从请求上下文取登录身份。鉴权中间件保证它一定存在；
// 取不到时返回未登录错误，而不是让 service 收到 nil 再兜底。
func actor(ctx context.Context) (*ctxs.Principal, error) {
	p, ok := ctxs.ActorFrom(ctx)
	if !ok || p == nil {
		return nil, errs.ErrUnauthorized
	}
	return p, nil
}

// MemberOverview GET /api/v1/members
func (h *IamMgmtHandler) MemberOverview(c fuego.ContextNoBody) (*dto.IamMemberOverviewResponse, error) {
	p, err := actor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	return h.svc.MemberOverview(c.Request().Context(), p, c.QueryParam("tenantId"))
}

// MemberCreate POST /api/v1/members
func (h *IamMgmtHandler) MemberCreate(c fuego.ContextWithBody[dto.IamMemberCreateRequest]) (*dto.IamMutationResponse, error) {
	p, err := actor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	req, err := c.Body()
	if err != nil {
		return nil, err
	}
	return h.svc.MemberCreate(c.Request().Context(), p, req)
}

// MemberUpdate PATCH /api/v1/members/{id}
func (h *IamMgmtHandler) MemberUpdate(c fuego.ContextWithBody[dto.IamMemberUpdateRequest]) (*dto.IamMutationResponse, error) {
	p, err := actor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	req, err := c.Body()
	if err != nil {
		return nil, err
	}
	return h.svc.MemberUpdate(c.Request().Context(), p, c.PathParam("id"), req)
}

// MemberDelete DELETE /api/v1/members/{id}
func (h *IamMgmtHandler) MemberDelete(c fuego.ContextWithBody[dto.IamMemberDeleteRequest]) (*dto.IamMutationResponse, error) {
	p, err := actor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	req, err := c.Body()
	if err != nil {
		return nil, err
	}
	return h.svc.MemberDelete(c.Request().Context(), p, c.PathParam("id"), req)
}

// MemberAssignOrg PUT /api/v1/members/{id}/organization-memberships
func (h *IamMgmtHandler) MemberAssignOrg(c fuego.ContextWithBody[dto.IamAssignOrgRequest]) (*dto.IamMutationResponse, error) {
	p, err := actor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	req, err := c.Body()
	if err != nil {
		return nil, err
	}
	return h.svc.MemberAssignOrg(c.Request().Context(), p, c.PathParam("id"), req)
}

// OrgList GET /api/v1/organization-units
func (h *IamMgmtHandler) OrgList(c fuego.ContextNoBody) (*dto.IamOrgUnitListResponse, error) {
	p, err := actor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	return h.svc.OrgList(c.Request().Context(), p, c.QueryParam("tenantId"))
}

// OrgCreate POST /api/v1/organization-units
func (h *IamMgmtHandler) OrgCreate(c fuego.ContextWithBody[dto.IamOrgCreateRequest]) (*dto.IamMutationResponse, error) {
	p, err := actor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	req, err := c.Body()
	if err != nil {
		return nil, err
	}
	return h.svc.OrgCreate(c.Request().Context(), p, req)
}

// OrgUpdate PATCH /api/v1/organization-units/{id}
func (h *IamMgmtHandler) OrgUpdate(c fuego.ContextWithBody[dto.IamOrgUpdateRequest]) (*dto.IamMutationResponse, error) {
	p, err := actor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	req, err := c.Body()
	if err != nil {
		return nil, err
	}
	return h.svc.OrgUpdate(c.Request().Context(), p, c.PathParam("id"), req)
}

// ---- 角色与权限（TODO C2） ----

// RoleOverview GET /api/v1/roles
func (h *IamMgmtHandler) RoleOverview(c fuego.ContextNoBody) (*dto.IamRoleOverviewResponse, error) {
	p, err := actor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	return h.svc.RoleOverview(c.Request().Context(), p, c.QueryParam("tenantId"))
}

// RoleCreate POST /api/v1/roles
func (h *IamMgmtHandler) RoleCreate(c fuego.ContextWithBody[dto.IamRoleCreateRequest]) (*dto.IamMutationResponse, error) {
	p, err := actor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	req, err := c.Body()
	if err != nil {
		return nil, err
	}
	return h.svc.RoleCreate(c.Request().Context(), p, req)
}

// RoleUpdate PATCH /api/v1/roles/{id}
func (h *IamMgmtHandler) RoleUpdate(c fuego.ContextWithBody[dto.IamRoleUpdateRequest]) (*dto.IamMutationResponse, error) {
	p, err := actor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	req, err := c.Body()
	if err != nil {
		return nil, err
	}
	return h.svc.RoleUpdate(c.Request().Context(), p, c.PathParam("id"), req)
}

// RoleClone POST /api/v1/roles/{id}/clone
func (h *IamMgmtHandler) RoleClone(c fuego.ContextWithBody[dto.IamRoleCloneRequest]) (*dto.IamMutationResponse, error) {
	p, err := actor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	req, err := c.Body()
	if err != nil {
		return nil, err
	}
	return h.svc.RoleClone(c.Request().Context(), p, c.PathParam("id"), req)
}

// RoleDisable POST /api/v1/roles/{id}/disable
func (h *IamMgmtHandler) RoleDisable(c fuego.ContextNoBody) (*dto.IamMutationResponse, error) {
	p, err := actor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	return h.svc.RoleDisable(c.Request().Context(), p, c.PathParam("id"))
}

// RolePermissionsReplace PUT /api/v1/roles/{id}/permissions
func (h *IamMgmtHandler) RolePermissionsReplace(c fuego.ContextWithBody[dto.IamRolePermissionsRequest]) (*dto.IamMutationResponse, error) {
	p, err := actor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	req, err := c.Body()
	if err != nil {
		return nil, err
	}
	return h.svc.RolePermissionsReplace(c.Request().Context(), p, c.PathParam("id"), req)
}

// MemberRolesReplace PUT /api/v1/members/{id}/role-assignments
func (h *IamMgmtHandler) MemberRolesReplace(c fuego.ContextWithBody[dto.IamMemberRolesRequest]) (*dto.IamMutationResponse, error) {
	p, err := actor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	req, err := c.Body()
	if err != nil {
		return nil, err
	}
	return h.svc.MemberRolesReplace(c.Request().Context(), p, c.PathParam("id"), req)
}

// ---- 临时授权与审计（TODO C3） ----

// evaluatePreviewEnvelope 对齐 Node evaluate-preview 的 {data: {...}} 形状。
type evaluatePreviewEnvelope struct {
	Data *dto.EvaluatePreviewResp `json:"data"`
}

// TemporaryGrantCreate POST /api/v1/members/{id}/temporary-grants
func (h *IamMgmtHandler) TemporaryGrantCreate(c fuego.ContextWithBody[dto.TemporaryGrantCreateReq]) (*dto.IamMutationResponse, error) {
	p, err := actor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	req, err := c.Body()
	if err != nil {
		return nil, err
	}
	return h.svc.TemporaryGrantCreate(c.Request().Context(), p, c.PathParam("id"), req)
}

// TemporaryGrantRevoke DELETE /api/v1/member-temporary-grants/{id}
func (h *IamMgmtHandler) TemporaryGrantRevoke(c fuego.ContextWithBody[dto.GrantRevokeReq]) (*dto.IamMutationResponse, error) {
	p, err := actor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	req, err := c.Body()
	if err != nil {
		return nil, err
	}
	return h.svc.TemporaryGrantRevoke(c.Request().Context(), p, c.PathParam("id"), req)
}

// AuditList GET /api/v1/access-audit-events
func (h *IamMgmtHandler) AuditList(c fuego.ContextNoBody) (*dto.AuditListResp, error) {
	p, err := actor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	limit := 50
	if raw := c.QueryParam("limit"); raw != "" {
		if n, convErr := strconv.Atoi(raw); convErr == nil {
			limit = n
		}
	}
	return h.svc.AuditList(c.Request().Context(), p, c.QueryParam("tenantId"), limit, c.QueryParam("targetType"))
}

// EvaluatePreview POST /api/v1/access/evaluate-preview
// 非 mutation 端点没有统一信封，这里手动包一层 data 对齐 Node 形状。
func (h *IamMgmtHandler) EvaluatePreview(c fuego.ContextWithBody[dto.EvaluatePreviewReq]) (*evaluatePreviewEnvelope, error) {
	p, err := actor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	req, err := c.Body()
	if err != nil {
		return nil, err
	}
	resp, err := h.svc.EvaluatePreview(c.Request().Context(), p, req)
	if err != nil {
		return nil, err
	}
	return &evaluatePreviewEnvelope{Data: resp}, nil
}
