package service

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// 本文件是平台管理面（/api/platform/v1/*，TODO F1）的业务逻辑，移植 Node
// platform-operations-service.ts 的 14 个端点。口径要点：
//   - 每个端点先 requirePlatformPermission：platform_operators → 角色分配 →
//     平台角色 → platform_role_permissions，无行（含表缺失）统一 403 降级；
//   - 写端点全在事务里，成功后落 platform_audit_events（id 前缀 paudit，
//     result_status 固定 success）；
//   - 租户创建复用 iamPermissionCatalog × legacyPermissionScope 播种三个模板角色。
const (
	platformForbiddenMsg    = "当前账号没有该平台运维权限"
	platformTenantCodeRegex = `^[a-z0-9][a-z0-9_-]{1,62}$`
	platformEmailRegex      = `^\S+@\S+\.\S+$`
)

// PlatformService 是平台管理面端点的业务入口。
type PlatformService interface {
	Overview(ctx context.Context, actor *ctxs.Principal) (*dto.PlatformOverviewResponse, error)
	TenantList(ctx context.Context, actor *ctxs.Principal) (*dto.PlatformTenantListResponse, error)
	TenantCreate(ctx context.Context, actor *ctxs.Principal, req dto.PlatformTenantCreateRequest, mctx repository.PlatformMutationCtx) (*dto.PlatformTenantCreateResponse, error)
	TenantBootstrapAdmin(ctx context.Context, actor *ctxs.Principal, tenantID string, req dto.PlatformBootstrapAdminRequest, mctx repository.PlatformMutationCtx) (*dto.PlatformBootstrapAdminResponse, error)
	TenantAction(ctx context.Context, actor *ctxs.Principal, tenantID, action string, req dto.PlatformTenantActionRequest, mctx repository.PlatformMutationCtx) (*dto.PlatformTenantActionResponse, error)
	OperatorList(ctx context.Context, actor *ctxs.Principal) (*dto.PlatformOperatorListResponse, error)
	SupportRequestList(ctx context.Context, actor *ctxs.Principal) (*dto.PlatformSupportRequestListResponse, error)
	SupportRequestCreate(ctx context.Context, actor *ctxs.Principal, req dto.PlatformSupportRequestCreateRequest, mctx repository.PlatformMutationCtx) (*dto.PlatformSupportRequestCreateResponse, error)
	SupportSessionStart(ctx context.Context, actor *ctxs.Principal, requestID string, mctx repository.PlatformMutationCtx) (*dto.PlatformSessionStartResponse, error)
	SupportRequestDecision(ctx context.Context, actor *ctxs.Principal, requestID, decision string, req dto.PlatformSupportDecisionRequest, mctx repository.PlatformMutationCtx) (*dto.PlatformSupportDecisionResponse, error)
	SupportSessionTerminate(ctx context.Context, actor *ctxs.Principal, sessionID string, req dto.PlatformSessionTerminateRequest, mctx repository.PlatformMutationCtx) (*dto.PlatformSessionTerminateResponse, error)
	SupportSessionResource(ctx context.Context, actor *ctxs.Principal, sessionID, resource string, mctx repository.PlatformMutationCtx) (*dto.PlatformSupportResourceResponse, error)
	Health(ctx context.Context, actor *ctxs.Principal) (*dto.PlatformHealthResponse, error)
	AuditList(ctx context.Context, actor *ctxs.Principal, limit int) (*dto.PlatformAuditResponse, error)
}

type platformService struct {
	repo repository.PlatformRepository
	txs  repository.TxManager
	auth AuthService
}

// NewPlatformService 构造平台管理面服务。
func NewPlatformService(repo repository.PlatformRepository, txs repository.TxManager, auth AuthService) PlatformService {
	return &platformService{repo: repo, txs: txs, auth: auth}
}

// ---- 公共小件 ----

// requirePlatformPermission 平台权限门禁：查不到（含查询出错、表缺失）一律 403 降级。
// 返回命中的平台运维行，供写端点取 operator id。
func (s *platformService) requirePlatformPermission(ctx context.Context, actor *ctxs.Principal, code string) (*model.PlatformOperator, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	op, err := s.repo.FindOperatorPermission(ctx, actor.UserID, code)
	if err != nil || op == nil {
		return nil, errs.New(errs.ErrForbidden.Status, platformForbiddenMsg)
	}
	return op, nil
}

// platformAudit 落平台审计：id 前缀 paudit，result_status 固定 success。
func (s *platformService) platformAudit(ctx context.Context, operatorID, actionCode, targetType, targetID, tenantID, reason string, summary map[string]any, mctx repository.PlatformMutationCtx, now time.Time) (string, error) {
	id := "paudit_" + iamShortID()
	evt := &model.PlatformAuditEvent{
		ID:              id,
		ActorOperatorID: operatorID,
		ActionCode:      actionCode,
		TargetType:      targetType,
		TargetID:        targetID,
		TenantID:        tenantID,
		ResultStatus:    "success",
		Reason:          reason,
		RequestID:       mctx.RequestID,
		IpHash:          sha256String(mctx.ClientIP),
		SummaryJSON:     mustJSON(summary),
		CreatedAt:       now,
	}
	if err := s.repo.WriteAudit(ctx, evt); err != nil {
		return "", err
	}
	return id, nil
}

// platformTime 统一输出与 Node toISOString 一致的 UTC 毫秒精度字符串。
func platformTime(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

// platformSeedRoles 三个模板角色与权限绑定（Node seedTenantRoles）。
// 角色的 code 用模板 code，Name 用中文名；legacy 角色决定权限范围展开。
func platformSeedRoles(tenantID, operatorID string, now time.Time) ([]*model.Role, []*model.RolePermissionBinding) {
	type tpl struct{ code, legacy, name string }
	templates := []tpl{
		{"company_admin", "admin", "公司管理员"},
		{"sales_manager", "manager", "销售经理"},
		{"sales_rep", "sales", "业务员"},
	}
	roles := make([]*model.Role, 0, len(templates))
	bindings := []*model.RolePermissionBinding{}
	for _, t := range templates {
		roleID := "role_" + iamShortID()
		roles = append(roles, &model.Role{
			ID:          roleID,
			TenantID:    tenantID,
			Code:        t.code,
			Name:        t.name,
			Source:      "template",
			Status:      "active",
			IsProtected: true,
			CreatedAt:   now,
			UpdatedAt:   now,
		})
		for _, def := range iamPermissionCatalog {
			scope := legacyPermissionScope(t.legacy, def.Code)
			if scope == "" {
				continue
			}
			bindings = append(bindings, &model.RolePermissionBinding{
				ID:             "rpb_" + iamShortID(),
				TenantID:       tenantID,
				RoleID:         roleID,
				PermissionCode: def.Code,
				ScopeMode:      scope,
				CreatedBy:      operatorID,
				CreatedAt:      now,
			})
		}
	}
	return roles, bindings
}

// ---- 总览 / 租户 / 运维人员（只读） ----

// Overview GET /api/platform/v1/overview。
func (s *platformService) Overview(ctx context.Context, actor *ctxs.Principal) (*dto.PlatformOverviewResponse, error) {
	if _, err := s.requirePlatformPermission(ctx, actor, "platform.dashboard.read"); err != nil {
		return nil, err
	}
	tenantCount, activeTenants, suspendedTenants, activeMembers, pendingSupport, activeSessions, todayAudit, err := s.repo.OverviewMetrics(ctx)
	if err != nil {
		return nil, err
	}
	return &dto.PlatformOverviewResponse{
		GeneratedAt: platformTime(time.Now()),
		Metrics: dto.PlatformMetrics{
			TenantCount:          tenantCount,
			ActiveTenantCount:    activeTenants,
			SuspendedTenantCount: suspendedTenants,
			ActiveMemberCount:    activeMembers,
			PendingSupportCount:  pendingSupport,
			ActiveSupportCount:   activeSessions,
			TodayAuditCount:      todayAudit,
		},
	}, nil
}

// TenantList GET /api/platform/v1/tenants。
func (s *platformService) TenantList(ctx context.Context, actor *ctxs.Principal) (*dto.PlatformTenantListResponse, error) {
	if _, err := s.requirePlatformPermission(ctx, actor, "platform.tenant.metadata.read"); err != nil {
		return nil, err
	}
	rows, err := s.repo.ListTenants(ctx)
	if err != nil {
		return nil, err
	}
	tenants := make([]dto.PlatformTenantItem, 0, len(rows))
	for _, r := range rows {
		trial := ""
		if r.TrialExpires != nil {
			trial = platformTime(*r.TrialExpires)
		}
		tenants = append(tenants, dto.PlatformTenantItem{
			ID:                    r.ID,
			Code:                  r.Code,
			Name:                  r.Name,
			Status:                r.Status,
			PlanCode:              r.PlanCode,
			SeatLimit:             r.SeatLimit,
			MemberCount:           r.MemberCount,
			ActiveMemberCount:     r.ActiveMembers,
			AuthorizationRevision: r.AuthzRevision,
			TrialExpiresAt:        trial,
			CreatedAt:             platformTime(r.CreatedAt),
		})
	}
	return &dto.PlatformTenantListResponse{Tenants: tenants}, nil
}

// OperatorList GET /api/platform/v1/operators。
func (s *platformService) OperatorList(ctx context.Context, actor *ctxs.Principal) (*dto.PlatformOperatorListResponse, error) {
	if _, err := s.requirePlatformPermission(ctx, actor, "platform.operator.read"); err != nil {
		return nil, err
	}
	rows, err := s.repo.ListOperators(ctx)
	if err != nil {
		return nil, err
	}
	operators := make([]dto.PlatformOperatorItem, 0, len(rows))
	for _, r := range rows {
		roleNames := r.RoleNames
		if strings.TrimSpace(roleNames) == "" {
			roleNames = "未分配"
		}
		operators = append(operators, dto.PlatformOperatorItem{
			ID:          r.ID,
			UserID:      r.UserID,
			Name:        r.Name,
			Email:       r.Email,
			Status:      r.Status,
			MfaRequired: r.MfaRequired,
			RoleNames:   roleNames,
			UpdatedAt:   platformTime(r.UpdatedAt),
		})
	}
	return &dto.PlatformOperatorListResponse{Operators: operators}, nil
}

// ---- 租户写端点 ----

// TenantCreate POST /api/platform/v1/tenants。
// 校验先于权限门禁（Node 的 zod 在路由层先行，400 优先于 403）；
// seatLimit 与 planCode 对齐 Node 的钳制/截断语义，不报错。
func (s *platformService) TenantCreate(ctx context.Context, actor *ctxs.Principal, req dto.PlatformTenantCreateRequest, mctx repository.PlatformMutationCtx) (*dto.PlatformTenantCreateResponse, error) {
	name := strings.TrimSpace(req.Name)
	code := strings.ToLower(strings.TrimSpace(req.Code))
	planCode := []rune("beta")
	if req.PlanCode != nil && strings.TrimSpace(*req.PlanCode) != "" {
		planCode = []rune(strings.TrimSpace(*req.PlanCode))
	}
	if len(planCode) > 40 {
		planCode = planCode[:40]
	}
	seatLimit := 50
	if req.SeatLimit != nil {
		seatLimit = *req.SeatLimit
		if seatLimit < 1 {
			seatLimit = 1
		}
		if seatLimit > 10000 {
			seatLimit = 10000
		}
	}
	reason := "新公司开通"
	if req.Reason != nil {
		reason = strings.TrimSpace(*req.Reason)
		if rn := len([]rune(reason)); rn < 2 || rn > 500 {
			return nil, errs.BadRequest("公司名称或公司编码格式无效")
		}
	}
	if rn := len([]rune(name)); rn < 2 || rn > 200 {
		return nil, errs.BadRequest("公司名称或公司编码格式无效")
	}
	if rc := len([]rune(code)); rc < 2 || rc > 64 || !regexp.MustCompile(platformTenantCodeRegex).MatchString(code) {
		return nil, errs.BadRequest("公司名称或公司编码格式无效")
	}
	operator, err := s.requirePlatformPermission(ctx, actor, "platform.tenant.create")
	if err != nil {
		return nil, err
	}
	if dupe, err := s.repo.FindTenantByCode(ctx, code); err != nil {
		return nil, err
	} else if dupe != nil {
		return nil, errs.ErrConflict.WithMsg("公司编码已被使用")
	}

	now := time.Now().UTC()
	tenantID := "tenant_" + iamShortID()
	plan := string(planCode)
	var (
		tenant          = &model.Tenant{ID: tenantID, Code: code, Name: name, Status: "trial", PlanCode: plan, SeatLimit: seatLimit, Timezone: "Asia/Shanghai", Locale: "zh-CN", AuthzRevision: 1, CreatedAt: now, UpdatedAt: now}
		rootID          = "org_" + iamShortID()
		root            = &model.OrganizationUnit{ID: rootID, TenantID: tenantID, Path: "/" + rootID + "/", Name: name, Code: code, Depth: 0, UnitType: "company", Status: "active", CreatedAt: now, UpdatedAt: now}
		roles, bindings = platformSeedRoles(tenantID, operator.ID, now)
		evt             = &model.TenantLifecycleEvent{ID: "tle_" + iamShortID(), TenantID: tenantID, EventType: "created", NextStatus: "trial", Reason: reason, ActorOperatorID: operator.ID, CreatedAt: now}
	)
	var auditID string
	err = s.txs.Transaction(ctx, func(tx context.Context) error {
		if err := s.repo.InsertTenantTx(tx, tenant, root, roles, bindings, evt); err != nil {
			return err
		}
		var aerr error
		auditID, aerr = s.platformAudit(tx, operator.ID, "platform.tenant.create", "tenant", tenantID, tenantID, reason,
			map[string]any{"tenantId": tenantID, "name": name, "code": code, "planCode": plan, "seatLimit": seatLimit}, mctx, now)
		return aerr
	})
	if err != nil {
		return nil, err
	}
	return &dto.PlatformTenantCreateResponse{
		OK: true,
		Tenant: dto.PlatformTenantCreated{
			ID: tenantID, Name: name, Code: code, Status: "trial", PlanCode: plan, SeatLimit: seatLimit,
		},
		AuditID: auditID,
	}, nil
}

// TenantBootstrapAdmin POST /api/platform/v1/tenants/{id}/bootstrap-admin。
// 校验先于权限门禁（Node zod 在路由层先行）。
func (s *platformService) TenantBootstrapAdmin(ctx context.Context, actor *ctxs.Principal, tenantID string, req dto.PlatformBootstrapAdminRequest, mctx repository.PlatformMutationCtx) (*dto.PlatformBootstrapAdminResponse, error) {
	name := strings.TrimSpace(req.Name)
	email := strings.ToLower(strings.TrimSpace(req.Email))
	reason := "公司管理员初始化"
	if req.Reason != nil && strings.TrimSpace(*req.Reason) != "" {
		reason = strings.TrimSpace(*req.Reason)
		if rn := len([]rune(reason)); rn < 2 || rn > 500 {
			return nil, errs.BadRequest("管理员姓名、邮箱或初始密码不符合要求")
		}
	}
	if name == "" || len([]rune(name)) > 100 || len([]rune(email)) == 0 || len([]rune(email)) > 180 ||
		len(req.Password) < 12 || len(req.Password) > 200 ||
		!regexp.MustCompile(platformEmailRegex).MatchString(email) {
		return nil, errs.BadRequest("管理员姓名、邮箱或初始密码不符合要求")
	}
	operator, err := s.requirePlatformPermission(ctx, actor, "platform.tenant.admin.bootstrap")
	if err != nil {
		return nil, err
	}
	hash, err := s.auth.HashPassword(req.Password)
	if err != nil {
		return nil, err
	}

	var resp *dto.PlatformBootstrapAdminResponse
	err = s.txs.Transaction(ctx, func(tx context.Context) error {
		t, err := s.repo.FindTenantForUpdate(tx, tenantID)
		if err != nil {
			return err
		}
		if t == nil || (t.Status != "trial" && t.Status != "active") {
			return errs.ErrNotFound.WithMsg("公司不存在或当前不可启用成员")
		}
		if existing, err := s.repo.FindActiveAdminMembership(tx, tenantID); err != nil {
			return err
		} else if existing != nil {
			return errs.ErrConflict.WithMsg("该公司已经存在管理员")
		}
		if dupe, err := s.repo.FindUserByEmail(tx, email); err != nil {
			return err
		} else if dupe != nil {
			return errs.ErrConflict.WithMsg("该邮箱已被使用")
		}
		root, err := s.repo.FindRootOrgUnit(tx, tenantID)
		if err != nil {
			return err
		}
		role, err := s.repo.FindAdminRole(tx, tenantID)
		if err != nil {
			return err
		}
		if root == nil || role == nil {
			return errs.ErrConflict.WithMsg("公司组织或管理员角色尚未初始化")
		}

		now := time.Now().UTC()
		userID := "user_" + iamShortID()
		membershipID := "mem_" + iamShortID()
		avatar := iamUpperPrefix(name, 2)
		u := &model.User{
			ID: userID, Name: name, Email: email, PasswordHash: hash,
			Role: "admin", TeamID: tenantID, Avatar: &avatar,
			Status: "active", AuthVersion: 1, Theme: "light", CreatedAt: now,
		}
		m := &model.TenantMembership{
			ID: membershipID, TenantID: tenantID, UserID: userID, Status: "active",
			LegacyRole: "admin", MembershipAuthVersion: 1, Revision: 1, CreatedAt: now, UpdatedAt: now,
		}
		orgRel := &model.OrganizationMembership{
			ID: "orgm_" + iamShortID(), TenantID: tenantID, MembershipID: membershipID,
			OrgUnitID: root.ID, RelationType: "primary", ValidFrom: now, CreatedAt: now,
		}
		assignment := &model.MemberRoleAssignment{
			ID: "mra_" + iamShortID(), TenantID: tenantID, MembershipID: membershipID,
			RoleID: role.ID, Status: "active", Reason: reason,
			GrantedBy: actor.UserID, GrantedAt: now,
		}
		if err := s.repo.InsertAdminTx(tx, u, m, orgRel, assignment); err != nil {
			return err
		}
		auditID, err := s.platformAudit(tx, operator.ID, "platform.tenant.admin.bootstrap", "tenant", tenantID, tenantID, reason,
			map[string]any{"tenantId": tenantID, "administratorId": userID, "email": email}, mctx, now)
		if err != nil {
			return err
		}
		resp = &dto.PlatformBootstrapAdminResponse{
			OK: true,
			Administrator: dto.PlatformAdministrator{
				ID: userID, MembershipID: membershipID, Name: name, Email: email, TenantID: tenantID,
			},
			AuditID: auditID,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// TenantAction POST /api/platform/v1/tenants/{id}/suspend|restore。
// 校验先于权限门禁（Node zod 在路由层先行）。
func (s *platformService) TenantAction(ctx context.Context, actor *ctxs.Principal, tenantID, action string, req dto.PlatformTenantActionRequest, mctx repository.PlatformMutationCtx) (*dto.PlatformTenantActionResponse, error) {
	reason := strings.TrimSpace(req.Reason)
	if rn := len([]rune(reason)); rn < 4 || rn > 500 {
		return nil, errs.BadRequest("请填写本次状态变更原因")
	}
	perm := "platform.tenant.restore"
	nextStatus := "active"
	if action == "suspend" {
		perm = "platform.tenant.suspend"
		nextStatus = "suspended"
	}
	operator, err := s.requirePlatformPermission(ctx, actor, perm)
	if err != nil {
		return nil, err
	}

	var resp *dto.PlatformTenantActionResponse
	err = s.txs.Transaction(ctx, func(tx context.Context) error {
		t, err := s.repo.FindTenantForUpdate(tx, tenantID)
		if err != nil {
			return err
		}
		if t == nil {
			return errs.ErrNotFound.WithMsg("公司不存在")
		}
		if t.Status == "closed" {
			return errs.ErrConflict.WithMsg("已关闭公司不能通过该操作恢复")
		}
		now := time.Now().UTC()
		if err := s.repo.UpdateTenant(tx, tenantID, map[string]any{"status": nextStatus, "updated_at": now}); err != nil {
			return err
		}
		if err := s.repo.InsertLifecycleEvent(tx, &model.TenantLifecycleEvent{
			ID: "tle_" + iamShortID(), TenantID: tenantID, EventType: action,
			PreviousStatus: t.Status, NextStatus: nextStatus, Reason: reason,
			ActorOperatorID: operator.ID, CreatedAt: now,
		}); err != nil {
			return err
		}
		auditID, err := s.platformAudit(tx, operator.ID, "platform.tenant."+action, "tenant", tenantID, tenantID, reason,
			map[string]any{"tenantId": tenantID, "from": t.Status, "to": nextStatus}, mctx, now)
		if err != nil {
			return err
		}
		resp = &dto.PlatformTenantActionResponse{OK: true, TenantID: tenantID, Status: nextStatus, AuditID: auditID}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// ---- 支持申请与会话 ----

// SupportRequestList GET /api/platform/v1/support-requests。
func (s *platformService) SupportRequestList(ctx context.Context, actor *ctxs.Principal) (*dto.PlatformSupportRequestListResponse, error) {
	if _, err := s.requirePlatformPermission(ctx, actor, "platform.support.request.create"); err != nil {
		return nil, err
	}
	if err := s.repo.ExpireStaleSupport(ctx, time.Now().UTC()); err != nil {
		return nil, err
	}
	rows, err := s.repo.ListSupportRequests(ctx)
	if err != nil {
		return nil, err
	}
	requests := make([]dto.PlatformSupportRequestItem, 0, len(rows))
	for _, r := range rows {
		item := dto.PlatformSupportRequestItem{
			ID:                r.ID,
			TenantID:          r.TenantID,
			TenantName:        r.TenantName,
			TicketNo:          r.TicketNo,
			Reason:            r.Reason,
			PermissionCodes:   jsonArr(r.PermissionCodes),
			RequestedMinutes:  r.RequestedMinutes,
			Status:            r.Status,
			RequestedByUserID: r.RequestedBy,
			ReviewNote:        derefStr(r.ReviewNote),
			CreatedAt:         platformTime(r.CreatedAt),
			ExpiresAt:         platformTime(r.ExpiresAt),
		}
		if r.ReviewedBy != nil {
			item.ReviewedByUserID = *r.ReviewedBy
		}
		if r.SessionID != nil && r.SessionStatus != nil {
			brief := dto.PlatformSessionBrief{
				ID:     *r.SessionID,
				Status: *r.SessionStatus,
				// access_count 列 LEFT JOIN 不中时 Scan 会给 0，保持缺省即可。
				StartedAt: platformTimeOrEmpty(r.SessionStartedAt),
				ExpiresAt: platformTimeOrEmpty(r.SessionExpiresAt),
			}
			if r.SessionAccess != nil {
				brief.AccessCount = *r.SessionAccess
			}
			item.Session = &brief
		}
		requests = append(requests, item)
	}
	return &dto.PlatformSupportRequestListResponse{Requests: requests}, nil
}

// SupportRequestCreate POST /api/platform/v1/support-requests。
// 校验先于权限门禁（Node zod 在路由层先行）；requestedMinutes 对齐 Node 的钳制语义。
func (s *platformService) SupportRequestCreate(ctx context.Context, actor *ctxs.Principal, req dto.PlatformSupportRequestCreateRequest, mctx repository.PlatformMutationCtx) (*dto.PlatformSupportRequestCreateResponse, error) {
	tenantID := strings.TrimSpace(req.TenantID)
	ticketNo := strings.TrimSpace(req.TicketNo)
	reason := strings.TrimSpace(req.Reason)
	requestedMinutes := 15
	if req.RequestedMinutes != nil {
		requestedMinutes = *req.RequestedMinutes
		if requestedMinutes < 1 {
			requestedMinutes = 1
		}
		if requestedMinutes > 60 {
			requestedMinutes = 60
		}
	}
	if tenantID == "" || ticketNo == "" || reason == "" ||
		len([]rune(tenantID)) > 64 || len([]rune(ticketNo)) < 3 || len([]rune(ticketNo)) > 120 ||
		len([]rune(reason)) < 6 || len([]rune(reason)) > 500 {
		return nil, errs.BadRequest("公司、工单、原因和访问范围不能为空")
	}
	allowed := []string{"customer.read", "lead.read", "deal.read", "daily_report.read"}
	codes := dedupeStrings(req.PermissionCodes)
	if len(codes) == 0 {
		return nil, errs.BadRequest("公司、工单、原因和访问范围不能为空")
	}
	for _, c := range codes {
		if !contains(allowed, c) {
			return nil, errs.BadRequest("支持访问只允许申请已登记的只读权限")
		}
	}
	operator, err := s.requirePlatformPermission(ctx, actor, "platform.support.request.create")
	if err != nil {
		return nil, err
	}
	t, err := s.repo.FindTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if t == nil || t.Status == "closed" {
		return nil, errs.ErrNotFound.WithMsg("公司不存在或已关闭")
	}

	now := time.Now().UTC()
	requestID := "sar_" + iamShortID()
	reqRow := &model.SupportAccessRequest{
		ID: requestID, TenantID: tenantID, TicketNo: ticketNo, Reason: reason,
		PermissionCodesJSON: mustJSON(codes), RequestedMinutes: requestedMinutes,
		Status: "pending", RequestedBy: operator.ID,
		ExpiresAt: now.Add(24 * time.Hour), CreatedAt: now, UpdatedAt: now,
	}
	var auditID string
	err = s.txs.Transaction(ctx, func(tx context.Context) error {
		if err := s.repo.CreateSupportRequest(tx, reqRow); err != nil {
			return err
		}
		var aerr error
		auditID, aerr = s.platformAudit(tx, operator.ID, "platform.support.request.create", "support_request", requestID, tenantID, reason,
			map[string]any{"requestId": requestID, "tenantId": tenantID, "ticketNo": ticketNo, "permissionCodes": codes}, mctx, now)
		return aerr
	})
	if err != nil {
		return nil, err
	}
	return &dto.PlatformSupportRequestCreateResponse{OK: true, RequestID: requestID, Status: "pending", AuditID: auditID}, nil
}

// SupportSessionStart POST /api/platform/v1/support-requests/{id}/start-session。
func (s *platformService) SupportSessionStart(ctx context.Context, actor *ctxs.Principal, requestID string, mctx repository.PlatformMutationCtx) (*dto.PlatformSessionStartResponse, error) {
	operator, err := s.requirePlatformPermission(ctx, actor, "platform.support.session.start")
	if err != nil {
		return nil, err
	}
	var resp *dto.PlatformSessionStartResponse
	err = s.txs.Transaction(ctx, func(tx context.Context) error {
		req, err := s.repo.FindSupportRequestForUpdate(tx, requestID)
		if err != nil {
			return err
		}
		if req == nil {
			return errs.ErrNotFound.WithMsg("支持访问申请不存在")
		}
		if req.Status != "approved" {
			return errs.ErrConflict.WithMsg("支持访问申请尚未批准")
		}
		if req.RequestedBy != operator.ID {
			return errs.New(errs.ErrForbidden.Status, "只有申请人可以启动该支持会话")
		}
		if existing, err := s.repo.FindSupportSessionByRequest(tx, requestID); err != nil {
			return err
		} else if existing != nil {
			// 复用已有会话：Node 不落审计，auditId 不输出。
			resp = &dto.PlatformSessionStartResponse{
				OK: true, SessionID: existing.ID, Status: existing.Status,
				ExpiresAt: platformTime(existing.ExpiresAt), Reused: true,
			}
			return nil
		}
		now := time.Now().UTC()
		session := &model.SupportSession{
			ID: "ssn_" + iamShortID(), RequestID: requestID, TenantID: req.TenantID,
			OperatorID: operator.ID, PermissionCodesJSON: req.PermissionCodesJSON,
			Status: "active", StartedAt: now, ExpiresAt: now.Add(time.Duration(req.RequestedMinutes) * time.Minute),
			CreatedAt: now,
		}
		if err := s.repo.CreateSupportSession(tx, session); err != nil {
			return err
		}
		auditID, err := s.platformAudit(tx, operator.ID, "platform.support.session.start", "support_session", session.ID, req.TenantID, "",
			map[string]any{"sessionId": session.ID, "requestId": requestID, "expiresAt": platformTime(session.ExpiresAt)}, mctx, now)
		if err != nil {
			return err
		}
		resp = &dto.PlatformSessionStartResponse{
			OK: true, SessionID: session.ID, Status: "active",
			ExpiresAt: platformTime(session.ExpiresAt), AuditID: auditID,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// SupportRequestDecision POST /api/platform/v1/support-requests/{id}/approve|reject。
// 校验先于权限门禁（Node zod 在路由层先行）。
func (s *platformService) SupportRequestDecision(ctx context.Context, actor *ctxs.Principal, requestID, decision string, req dto.PlatformSupportDecisionRequest, mctx repository.PlatformMutationCtx) (*dto.PlatformSupportDecisionResponse, error) {
	if decision != "approve" && decision != "reject" {
		return nil, errs.BadRequest("支持访问审批只支持 approve 或 reject")
	}
	note := strings.TrimSpace(req.ReviewNote)
	if rn := len([]rune(note)); rn < 3 || rn > 500 {
		return nil, errs.BadRequest("请填写审批意见")
	}
	operator, err := s.requirePlatformPermission(ctx, actor, "platform.support.request.approve")
	if err != nil {
		return nil, err
	}
	var resp *dto.PlatformSupportDecisionResponse
	err = s.txs.Transaction(ctx, func(tx context.Context) error {
		r, err := s.repo.FindSupportRequestForUpdate(tx, requestID)
		if err != nil {
			return err
		}
		if r == nil {
			return errs.ErrNotFound.WithMsg("支持访问申请不存在")
		}
		now := time.Now().UTC()
		if r.Status != "pending" || !r.ExpiresAt.IsZero() && r.ExpiresAt.Before(now) {
			return errs.ErrConflict.WithMsg("该申请已失效或已处理")
		}
		if r.RequestedBy == operator.ID {
			return errs.New(errs.ErrForbidden.Status, "申请人不能审批自己的支持访问申请")
		}
		if err := s.repo.UpdateSupportRequest(tx, requestID, map[string]any{
			"status": decision, "reviewed_by": operator.ID, "review_note": note,
			"reviewed_at": now, "updated_at": now,
		}); err != nil {
			return err
		}
		auditID, err := s.platformAudit(tx, operator.ID, "platform.support.request."+decision, "support_request", requestID, r.TenantID, note,
			map[string]any{"requestId": requestID, "decision": decision}, mctx, now)
		if err != nil {
			return err
		}
		resp = &dto.PlatformSupportDecisionResponse{OK: true, RequestID: requestID, Status: decision, AuditID: auditID}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// SupportSessionTerminate POST /api/platform/v1/support-sessions/{id}/terminate。
// 校验先于权限门禁（Node zod 在路由层先行）。
func (s *platformService) SupportSessionTerminate(ctx context.Context, actor *ctxs.Principal, sessionID string, req dto.PlatformSessionTerminateRequest, mctx repository.PlatformMutationCtx) (*dto.PlatformSessionTerminateResponse, error) {
	reason := "主动结束支持访问"
	if req.Reason != nil {
		reason = strings.TrimSpace(*req.Reason)
		if rn := len([]rune(reason)); rn < 2 || rn > 500 {
			return nil, errs.BadRequest("请填写本次结束原因")
		}
	}
	operator, err := s.requirePlatformPermission(ctx, actor, "platform.support.session.terminate")
	if err != nil {
		return nil, err
	}
	var resp *dto.PlatformSessionTerminateResponse
	err = s.txs.Transaction(ctx, func(tx context.Context) error {
		sess, err := s.repo.FindSupportSessionForUpdate(tx, sessionID)
		if err != nil {
			return err
		}
		if sess == nil {
			return errs.ErrNotFound.WithMsg("支持会话不存在")
		}
		now := time.Now().UTC()
		status := sess.Status
		if sess.Status == "active" {
			status = "terminated"
			if err := s.repo.UpdateSupportSession(tx, sessionID, map[string]any{
				"status": "terminated", "terminated_at": now, "terminated_by": operator.ID,
				"termination_reason": reason,
			}); err != nil {
				return err
			}
		}
		auditID, err := s.platformAudit(tx, operator.ID, "platform.support.session.terminate", "support_session", sessionID, sess.TenantID, reason,
			map[string]any{"sessionId": sessionID, "status": status}, mctx, now)
		if err != nil {
			return err
		}
		resp = &dto.PlatformSessionTerminateResponse{OK: true, SessionID: sessionID, Status: status, AuditID: auditID}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// supportResourceCodes 是 resources 路径枚举 → 权限码 → 查询资源名的对照。
var supportResourceCodes = map[string][2]string{
	"customers":     {"customer.read", "customers"},
	"leads":         {"lead.read", "leads"},
	"deals":         {"deal.read", "deals"},
	"daily-reports": {"daily_report.read", "daily-reports"},
}

// SupportSessionResource GET /api/platform/v1/support-sessions/{id}/resources/{resource}。
func (s *platformService) SupportSessionResource(ctx context.Context, actor *ctxs.Principal, sessionID, resource string, mctx repository.PlatformMutationCtx) (*dto.PlatformSupportResourceResponse, error) {
	operator, err := s.requirePlatformPermission(ctx, actor, "platform.support.session.start")
	if err != nil {
		return nil, err
	}
	mapping, ok := supportResourceCodes[resource]
	if !ok {
		return nil, errs.BadRequest("支持读取范围只支持 customers、leads、deals 与 daily-reports")
	}
	sess, err := s.repo.FindSupportSessionForUpdate(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	if sess == nil || sess.Status != "active" || !sess.ExpiresAt.After(now) || sess.OperatorID != operator.ID {
		return nil, errs.New(errs.ErrForbidden.Status, "支持会话不存在、已结束或已过期")
	}
	if !contains(jsonArr(sess.PermissionCodesJSON), mapping[0]) {
		return nil, errs.New(errs.ErrForbidden.Status, "该支持会话未申请此读取范围")
	}
	items, err := s.repo.QueryTenantResource(ctx, mapping[1], sess.TenantID, 50)
	if err != nil {
		return nil, err
	}
	var auditID string
	err = s.txs.Transaction(ctx, func(tx context.Context) error {
		if err := s.repo.IncrementSessionAccess(tx, sessionID, now); err != nil {
			return err
		}
		var aerr error
		auditID, aerr = s.platformAudit(tx, operator.ID, "platform.support.read."+resource, "support_session", sessionID, sess.TenantID, "",
			map[string]any{"sessionId": sessionID, "resource": resource, "count": len(items)}, mctx, now)
		return aerr
	})
	if err != nil {
		return nil, err
	}
	_ = auditID
	return &dto.PlatformSupportResourceResponse{
		SessionID:      sessionID,
		TenantID:       sess.TenantID,
		PermissionCode: mapping[0],
		Items:          items,
		GeneratedAt:    platformTime(now),
	}, nil
}

// ---- 健康检查与审计 ----

// Health GET /api/platform/v1/health。
func (s *platformService) Health(ctx context.Context, actor *ctxs.Principal) (*dto.PlatformHealthResponse, error) {
	if _, err := s.requirePlatformPermission(ctx, actor, "platform.health.read"); err != nil {
		return nil, err
	}
	version, tableCount, err := s.repo.HealthProbe(ctx)
	if err != nil {
		return nil, err
	}
	return &dto.PlatformHealthResponse{
		GeneratedAt: platformTime(time.Now()),
		Services: []dto.PlatformHealthService{
			{Code: "api", Name: "CRM API", Status: "healthy", LatencyMs: 0},
			{Code: "database", Name: "MySQL", Status: "healthy", LatencyMs: 0, Version: version, TableCount: tableCount},
		},
	}, nil
}

// AuditList GET /api/platform/v1/audit。
func (s *platformService) AuditList(ctx context.Context, actor *ctxs.Principal, limit int) (*dto.PlatformAuditResponse, error) {
	if _, err := s.requirePlatformPermission(ctx, actor, "platform.audit.read"); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	rows, err := s.repo.ListAudit(ctx, limit)
	if err != nil {
		return nil, err
	}
	events := make([]dto.PlatformAuditEntry, 0, len(rows))
	for _, r := range rows {
		entry := dto.PlatformAuditEntry{
			ID: r.ID, ActionCode: r.ActionCode, TargetType: r.TargetType, TargetID: r.TargetID,
			ResultStatus: r.ResultStatus, Summary: derefStr(r.SummaryJSON),
			ActorName: r.ActorName, CreatedAt: platformTime(r.CreatedAt),
		}
		if r.TenantID != nil {
			entry.TenantID = *r.TenantID
		}
		entry.Reason = derefStr(r.Reason)
		entry.RequestID = derefStr(r.RequestID)
		events = append(events, entry)
	}
	return &dto.PlatformAuditResponse{Events: events}, nil
}

// ---- 小工具 ----

// dedupeStrings 保序去重（Node 的 [...new Set(codes)]）。
func dedupeStrings(in []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, v := range in {
		if seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

// jsonArr 解析 JSON 字符串数组；解析失败按空数组。
func jsonArr(raw string) []string {
	if raw == "" {
		return []string{}
	}
	var arr []string
	if err := json.Unmarshal([]byte(raw), &arr); err != nil {
		return []string{}
	}
	return arr
}

// platformTimeOrEmpty 时间指针为空时给空串。
func platformTimeOrEmpty(p *time.Time) string {
	if p == nil {
		return ""
	}
	return platformTime(*p)
}
