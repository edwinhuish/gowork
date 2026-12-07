package handler

import (
	"strconv"

	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// 本文件是平台管理面（/api/platform/v1/*，TODO F1）的 HTTP 适配。
// 校验在 service（Node zod 的 400 分支在 service 里手判），这里只做取参、
// 取 actor、拼 PlatformMutationCtx（request_id / 客户端 IP）。
// suspend/restore 与 approve/reject 共享路径模板，非法枚举值在这里 400。

// PlatformHandler 承载平台管理面的全部端点。
type PlatformHandler struct {
	svc service.PlatformService
}

// NewPlatformHandler 构造。
func NewPlatformHandler(svc service.PlatformService) *PlatformHandler {
	return &PlatformHandler{svc: svc}
}

// mutationCtx 取审计上下文：request_id 来自中间件注入的 header，IP 取直连地址。
func mutationCtx[B any](c fuego.ContextWithBody[B]) repository.PlatformMutationCtx {
	mctx := repository.PlatformMutationCtx{}
	if c.Request() == nil {
		return mctx
	}
	mctx.RequestID = c.Request().Header.Get("X-Request-ID")
	if mctx.RequestID == "" {
		mctx.RequestID = c.Request().Header.Get("X-Correlation-ID")
	}
	mctx.ClientIP = c.Request().RemoteAddr
	return mctx
}

// noBodyCtx 供 ContextNoBody 场景取审计上下文。
func mutationCtxNoBody(c fuego.ContextNoBody) repository.PlatformMutationCtx {
	mctx := repository.PlatformMutationCtx{}
	if c.Request() == nil {
		return mctx
	}
	mctx.RequestID = c.Request().Header.Get("X-Request-ID")
	if mctx.RequestID == "" {
		mctx.RequestID = c.Request().Header.Get("X-Correlation-ID")
	}
	mctx.ClientIP = c.Request().RemoteAddr
	return mctx
}

// platformActor 从请求上下文取登录身份。泛型是因为 fuego 的
// ContextWithBody[T] 与 ContextNoBody 不共享接口，函数体内只用 Request。
func platformActor[B any](c fuego.ContextWithBody[B]) (*ctxs.Principal, error) {
	return actor(c.Request().Context())
}

// platformActorNoBody 同上，无请求体的端点用。
func platformActorNoBody(c fuego.ContextNoBody) (*ctxs.Principal, error) {
	return actor(c.Request().Context())
}

// PlatformOverview GET /api/platform/v1/overview
func (h *PlatformHandler) PlatformOverview(c fuego.ContextNoBody) (*dto.PlatformOverviewResponse, error) {
	p, err := platformActorNoBody(c)
	if err != nil {
		return nil, err
	}
	return h.svc.Overview(c.Request().Context(), p)
}

// PlatformTenantList GET /api/platform/v1/tenants
func (h *PlatformHandler) PlatformTenantList(c fuego.ContextNoBody) (*dto.PlatformTenantListResponse, error) {
	p, err := platformActorNoBody(c)
	if err != nil {
		return nil, err
	}
	return h.svc.TenantList(c.Request().Context(), p)
}

// PlatformTenantCreate POST /api/platform/v1/tenants
func (h *PlatformHandler) PlatformTenantCreate(c fuego.ContextWithBody[dto.PlatformTenantCreateRequest]) (*dto.PlatformTenantCreateResponse, error) {
	p, err := platformActor(c)
	if err != nil {
		return nil, err
	}
	req, err := c.Body()
	if err != nil {
		return nil, err
	}
	return h.svc.TenantCreate(c.Request().Context(), p, req, mutationCtx(c))
}

// PlatformTenantBootstrapAdmin POST /api/platform/v1/tenants/{id}/bootstrap-admin
func (h *PlatformHandler) PlatformTenantBootstrapAdmin(c fuego.ContextWithBody[dto.PlatformBootstrapAdminRequest]) (*dto.PlatformBootstrapAdminResponse, error) {
	p, err := platformActor(c)
	if err != nil {
		return nil, err
	}
	req, err := c.Body()
	if err != nil {
		return nil, err
	}
	return h.svc.TenantBootstrapAdmin(c.Request().Context(), p, c.PathParam("id"), req, mutationCtx(c))
}

// PlatformTenantAction POST /api/platform/v1/tenants/{id}/suspend|restore
func (h *PlatformHandler) PlatformTenantAction(c fuego.ContextWithBody[dto.PlatformTenantActionRequest], action string) (*dto.PlatformTenantActionResponse, error) {
	p, err := platformActor(c)
	if err != nil {
		return nil, err
	}
	if action != "suspend" && action != "restore" {
		return nil, errs.BadRequest("公司状态操作只支持 suspend 或 restore")
	}
	req, err := c.Body()
	if err != nil {
		return nil, err
	}
	return h.svc.TenantAction(c.Request().Context(), p, c.PathParam("id"), action, req, mutationCtx(c))
}

// PlatformTenantSuspend POST /api/platform/v1/tenants/{id}/suspend
func (h *PlatformHandler) PlatformTenantSuspend(c fuego.ContextWithBody[dto.PlatformTenantActionRequest]) (*dto.PlatformTenantActionResponse, error) {
	return h.PlatformTenantAction(c, "suspend")
}

// PlatformTenantRestore POST /api/platform/v1/tenants/{id}/restore
func (h *PlatformHandler) PlatformTenantRestore(c fuego.ContextWithBody[dto.PlatformTenantActionRequest]) (*dto.PlatformTenantActionResponse, error) {
	return h.PlatformTenantAction(c, "restore")
}

// PlatformOperatorList GET /api/platform/v1/operators
func (h *PlatformHandler) PlatformOperatorList(c fuego.ContextNoBody) (*dto.PlatformOperatorListResponse, error) {
	p, err := platformActorNoBody(c)
	if err != nil {
		return nil, err
	}
	return h.svc.OperatorList(c.Request().Context(), p)
}

// PlatformSupportRequestList GET /api/platform/v1/support-requests
func (h *PlatformHandler) PlatformSupportRequestList(c fuego.ContextNoBody) (*dto.PlatformSupportRequestListResponse, error) {
	p, err := platformActorNoBody(c)
	if err != nil {
		return nil, err
	}
	return h.svc.SupportRequestList(c.Request().Context(), p)
}

// PlatformSupportRequestCreate POST /api/platform/v1/support-requests
func (h *PlatformHandler) PlatformSupportRequestCreate(c fuego.ContextWithBody[dto.PlatformSupportRequestCreateRequest]) (*dto.PlatformSupportRequestCreateResponse, error) {
	p, err := platformActor(c)
	if err != nil {
		return nil, err
	}
	req, err := c.Body()
	if err != nil {
		return nil, err
	}
	return h.svc.SupportRequestCreate(c.Request().Context(), p, req, mutationCtx(c))
}

// PlatformSupportSessionStart POST /api/platform/v1/support-requests/{id}/start-session
func (h *PlatformHandler) PlatformSupportSessionStart(c fuego.ContextNoBody) (*dto.PlatformSessionStartResponse, error) {
	p, err := platformActorNoBody(c)
	if err != nil {
		return nil, err
	}
	return h.svc.SupportSessionStart(c.Request().Context(), p, c.PathParam("id"), mutationCtxNoBody(c))
}

// PlatformSupportDecision POST /api/platform/v1/support-requests/{id}/approve|reject
func (h *PlatformHandler) PlatformSupportDecision(c fuego.ContextWithBody[dto.PlatformSupportDecisionRequest], decision string) (*dto.PlatformSupportDecisionResponse, error) {
	p, err := platformActor(c)
	if err != nil {
		return nil, err
	}
	if decision != "approve" && decision != "reject" {
		return nil, errs.BadRequest("支持访问审批只支持 approve 或 reject")
	}
	req, err := c.Body()
	if err != nil {
		return nil, err
	}
	return h.svc.SupportRequestDecision(c.Request().Context(), p, c.PathParam("id"), decision, req, mutationCtx(c))
}

// PlatformSupportApprove POST /api/platform/v1/support-requests/{id}/approve
func (h *PlatformHandler) PlatformSupportApprove(c fuego.ContextWithBody[dto.PlatformSupportDecisionRequest]) (*dto.PlatformSupportDecisionResponse, error) {
	return h.PlatformSupportDecision(c, "approve")
}

// PlatformSupportReject POST /api/platform/v1/support-requests/{id}/reject
func (h *PlatformHandler) PlatformSupportReject(c fuego.ContextWithBody[dto.PlatformSupportDecisionRequest]) (*dto.PlatformSupportDecisionResponse, error) {
	return h.PlatformSupportDecision(c, "reject")
}

// PlatformSessionTerminate POST /api/platform/v1/support-sessions/{id}/terminate
func (h *PlatformHandler) PlatformSessionTerminate(c fuego.ContextWithBody[dto.PlatformSessionTerminateRequest]) (*dto.PlatformSessionTerminateResponse, error) {
	p, err := platformActor(c)
	if err != nil {
		return nil, err
	}
	req, err := c.Body()
	if err != nil {
		return nil, err
	}
	return h.svc.SupportSessionTerminate(c.Request().Context(), p, c.PathParam("id"), req, mutationCtx(c))
}

// PlatformSessionResource GET /api/platform/v1/support-sessions/{id}/resources/{resource}
func (h *PlatformHandler) PlatformSessionResource(c fuego.ContextNoBody) (*dto.PlatformSupportResourceResponse, error) {
	p, err := platformActorNoBody(c)
	if err != nil {
		return nil, err
	}
	return h.svc.SupportSessionResource(c.Request().Context(), p, c.PathParam("id"), c.PathParam("resource"), mutationCtxNoBody(c))
}

// PlatformHealth GET /api/platform/v1/health
func (h *PlatformHandler) PlatformHealth(c fuego.ContextNoBody) (*dto.PlatformHealthResponse, error) {
	p, err := platformActorNoBody(c)
	if err != nil {
		return nil, err
	}
	return h.svc.Health(c.Request().Context(), p)
}

// PlatformAuditList GET /api/platform/v1/audit
func (h *PlatformHandler) PlatformAuditList(c fuego.ContextNoBody) (*dto.PlatformAuditResponse, error) {
	p, err := platformActorNoBody(c)
	if err != nil {
		return nil, err
	}
	limit := 100
	if raw := c.QueryParam("limit"); raw != "" {
		if n, convErr := strconv.Atoi(raw); convErr == nil {
			limit = n
		}
	}
	return h.svc.AuditList(c.Request().Context(), p, limit)
}
