package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"example.com/app/internal/model"
)

// PlatformTenantRow 是 GET /tenants 的 JOIN 查询载体（tenants LEFT JOIN
// tenant_memberships 聚合成员计数；plan/seat 列在 Node 原库 plan 字段上）。
type PlatformTenantRow struct {
	ID            string     `gorm:"column:id"`
	Code          string     `gorm:"column:code"`
	Name          string     `gorm:"column:name"`
	Status        string     `gorm:"column:status"`
	PlanCode      string     `gorm:"column:plan_code"`
	SeatLimit     int        `gorm:"column:seat_limit"`
	TrialExpires  *time.Time `gorm:"column:trial_expires_at"`
	AuthzRevision int64      `gorm:"column:authz_revision"`
	CreatedAt     time.Time  `gorm:"column:created_at"`
	MemberCount   int64      `gorm:"column:member_count"`
	ActiveMembers int64      `gorm:"column:active_member_count"`
}

// PlatformOperatorRow 是 GET /operators 的 JOIN 查询载体。
type PlatformOperatorRow struct {
	ID          string    `gorm:"column:id"`
	UserID      string    `gorm:"column:user_id"`
	Name        string    `gorm:"column:name"`
	Email       string    `gorm:"column:email"`
	Status      string    `gorm:"column:status"`
	MfaRequired bool      `gorm:"column:mfa_required"`
	RoleNames   string    `gorm:"column:role_names"` // group_concat 后的逗号串
	UpdatedAt   time.Time `gorm:"column:updated_at"`
}

// PlatformSupportRequestRow 是 GET /support-requests 的 JOIN 查询载体。
type PlatformSupportRequestRow struct {
	ID               string     `gorm:"column:id"`
	TenantID         string     `gorm:"column:tenant_id"`
	TenantName       string     `gorm:"column:tenant_name"`
	TicketNo         string     `gorm:"column:ticket_no"`
	Reason           string     `gorm:"column:reason"`
	PermissionCodes  string     `gorm:"column:permission_codes_json"`
	RequestedMinutes int        `gorm:"column:requested_minutes"`
	Status           string     `gorm:"column:status"`
	RequestedBy      string     `gorm:"column:requested_by"`
	ReviewedBy       *string    `gorm:"column:reviewed_by"`
	ReviewNote       *string    `gorm:"column:review_note"`
	ExpiresAt        time.Time  `gorm:"column:expires_at"`
	CreatedAt        time.Time  `gorm:"column:created_at"`
	SessionID        *string    `gorm:"column:session_id"`
	SessionStatus    *string    `gorm:"column:session_status"`
	SessionAccess    *int       `gorm:"column:session_access_count"`
	SessionStartedAt *time.Time `gorm:"column:session_started_at"`
	SessionExpiresAt *time.Time `gorm:"column:session_expires_at"`
}

// PlatformAuditRow 是 GET /audit 的 JOIN 查询载体。
type PlatformAuditRow struct {
	ID           string    `gorm:"column:id"`
	ActionCode   string    `gorm:"column:action_code"`
	TargetType   string    `gorm:"column:target_type"`
	TargetID     string    `gorm:"column:target_id"`
	TenantID     *string   `gorm:"column:tenant_id"`
	ResultStatus string    `gorm:"column:result_status"`
	Reason       *string   `gorm:"column:reason"`
	RequestID    *string   `gorm:"column:request_id"`
	SummaryJSON  *string   `gorm:"column:summary_json"`
	ActorName    string    `gorm:"column:actor_name"`
	CreatedAt    time.Time `gorm:"column:created_at"`
}

// PlatformMutationCtx 是平台写操作落到审计与 request 跟踪的上下文：
// request_id 来自中间件的 X-Request-ID，clientIP 用于哈希落库。
type PlatformMutationCtx struct {
	RequestID string
	ClientIP  string
}

// PlatformRepository 承载平台管理面（/api/platform/v1/*，TODO F1）的数据访问。
// 全部走 dbFor：服务层用 TxManager 包事务时自动加入同一事务。
type PlatformRepository interface {
	// FindOperatorPermission 按 user_id + permission_code 查平台权限：
	// platform_operators(join pora/platform_roles/prp，全 active)。
	// 无行返回 (nil, nil)（不是平台运维或没有该权限）；查询失败（表缺失等）也返回
	// (nil, nil)，由服务层统一降级成 403，与「表缺失降级」惯例一致。
	FindOperatorPermission(ctx context.Context, userID, permissionCode string) (*model.PlatformOperator, error)
	// FindOperatorByID 按 id 查平台运维行，用于写入审计前的身份展示。
	FindOperatorByID(ctx context.Context, operatorID string) (*model.PlatformOperator, error)
	// WriteAudit 落一条 platform_audit_events（id 前缀 paudit，result_status success）。
	WriteAudit(ctx context.Context, evt *model.PlatformAuditEvent) error

	// OverviewMetrics 四组并发计数（Node 的 Promise.all）。
	OverviewMetrics(ctx context.Context) (tenantCount, activeTenants, suspendedTenants, activeMembers, pendingSupport, activeSessions, todayAudit int64, err error)
	// ListTenants JOIN tenant_memberships 聚合成员计数，按 created_at DESC。
	ListTenants(ctx context.Context) ([]PlatformTenantRow, error)
	// FindTenantByCode 查重租户编码（创建租户前的 409 分支）。
	FindTenantByCode(ctx context.Context, code string) (*model.Tenant, error)
	// InsertTenant 一次性写入租户创建事务的全部行（tenant、根组织、模板角色、
	// 角色权限绑定、lifecycle 事件）。行由 service 组装，repo 只负责落库。
	InsertTenantTx(ctx context.Context, tenant *model.Tenant, root *model.OrganizationUnit,
		roles []*model.Role, bindings []*model.RolePermissionBinding, evt *model.TenantLifecycleEvent) error
	// FindTenantForUpdate 锁租户行（suspend/restore/bootstrap-admin）。
	FindTenantForUpdate(ctx context.Context, tenantID string) (*model.Tenant, error)
	// UpdateTenant 写租户行的指定列（status / authz_revision / trial_expires_at）。
	UpdateTenant(ctx context.Context, tenantID string, cols map[string]any) error
	// FindRootOrgUnit 取租户根组织（unit_type='company'）。
	FindRootOrgUnit(ctx context.Context, tenantID string) (*model.OrganizationUnit, error)
	// FindAdminRole 取租户管理员角色：code IN (company_admin, legacy_admin)，优先 company_admin。
	FindAdminRole(ctx context.Context, tenantID string) (*model.Role, error)
	// FindActiveAdminMembership 已有 active 管理员（JOIN users role='admin'）。
	FindActiveAdminMembership(ctx context.Context, tenantID string) (*model.TenantMembership, error)
	// FindUserByEmail 按邮箱查用户（邮箱重复 409）。
	FindUserByEmail(ctx context.Context, email string) (*model.User, error)
	// InsertAdminTx 写 bootstrap-admin 事务的全部行：user、membership、org 关系、
	// 角色分配、authz_revision+1。
	InsertAdminTx(ctx context.Context, u *model.User, m *model.TenantMembership,
		orgRel *model.OrganizationMembership, assignment *model.MemberRoleAssignment) error
	// InsertLifecycleEvent 写 tenant_lifecycle_events。
	InsertLifecycleEvent(ctx context.Context, evt *model.TenantLifecycleEvent) error
	// ListOperators JOIN users + 角色聚合，按 u.name 排序。
	ListOperators(ctx context.Context) ([]PlatformOperatorRow, error)
	// ExpireStaleSupport 两条过期批处理：过期申请与会话置 expired。
	ExpireStaleSupport(ctx context.Context, now time.Time) error
	// ListSupportRequests LEFT JOIN tenants/会话，按 created_at DESC 最多 200 条。
	ListSupportRequests(ctx context.Context) ([]PlatformSupportRequestRow, error)
	// CreateSupportRequest 落一条支持申请。
	CreateSupportRequest(ctx context.Context, req *model.SupportAccessRequest) error
	// FindTenant 取租户行（支持申请的 404/closed 校验）。
	FindTenant(ctx context.Context, tenantID string) (*model.Tenant, error)
	// FindSupportRequestForUpdate 锁申请行。
	FindSupportRequestForUpdate(ctx context.Context, id string) (*model.SupportAccessRequest, error)
	// UpdateSupportRequest 写申请行的指定列。
	UpdateSupportRequest(ctx context.Context, id string, cols map[string]any) error
	// FindSupportSessionByRequest 按申请 id 查会话（start-session 的复用分支）。
	FindSupportSessionByRequest(ctx context.Context, requestID string) (*model.SupportSession, error)
	// CreateSupportSession 落一条支持会话。
	CreateSupportSession(ctx context.Context, s *model.SupportSession) error
	// FindSupportSessionForUpdate 锁会话行。
	FindSupportSessionForUpdate(ctx context.Context, id string) (*model.SupportSession, error)
	// UpdateSupportSession 写会话行的指定列。
	UpdateSupportSession(ctx context.Context, id string, cols map[string]any) error
	// IncrementSessionAccess 事务内 access_count+1 并回写 last_accessed_at。
	IncrementSessionAccess(ctx context.Context, sessionID string, now time.Time) error
	// QueryTenantResource 读租户业务数据（resources 端点），limit 条。
	QueryTenantResource(ctx context.Context, resource, tenantID string, limit int) ([]map[string]any, error)
	// HealthProbe 数据库探活：返回 (版本串, 表数, 错误)。
	HealthProbe(ctx context.Context) (version string, tableCount int64, err error)
	// ListAudit JOIN platform_operators/users，按 created_at DESC, id DESC 取 limit 条。
	ListAudit(ctx context.Context, limit int) ([]PlatformAuditRow, error)
}

type platformRepo struct{ db *gorm.DB }

// NewPlatformRepository 构造。
func NewPlatformRepository(db *gorm.DB) PlatformRepository {
	return &platformRepo{db: db}
}

// FindOperatorPermission 对齐 Node 的 requirePlatformPermission 查询形状。
func (r *platformRepo) FindOperatorPermission(ctx context.Context, userID, permissionCode string) (*model.PlatformOperator, error) {
	var op model.PlatformOperator
	err := dbFor(ctx, r.db).
		Table("platform_operators AS po").
		Joins("JOIN platform_operator_role_assignments AS pora ON pora.operator_id = po.id AND pora.status = 'active'").
		Joins("JOIN platform_roles AS pr ON pr.id = pora.role_id AND pr.status = 'active'").
		Joins("JOIN platform_role_permissions AS prp ON prp.role_id = pr.id").
		Where("po.user_id = ? AND po.status = 'active' AND prp.permission_code = ?", userID, permissionCode).
		Select("po.id, po.user_id, po.status, po.created_at").
		First(&op).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		// 表缺失等查询错误与「无权限」同路降级：不 panic，交给上层 403。
		return nil, nil
	}
	return &op, nil
}

func (r *platformRepo) FindOperatorByID(ctx context.Context, operatorID string) (*model.PlatformOperator, error) {
	var op model.PlatformOperator
	err := dbFor(ctx, r.db).Where("id = ?", operatorID).First(&op).Error
	if err != nil {
		return nil, err
	}
	return &op, nil
}

func (r *platformRepo) WriteAudit(ctx context.Context, evt *model.PlatformAuditEvent) error {
	return dbFor(ctx, r.db).Create(evt).Error
}

func (r *platformRepo) OverviewMetrics(ctx context.Context) (tenantCount, activeTenants, suspendedTenants, activeMembers, pendingSupport, activeSessions, todayAudit int64, err error) {
	db := dbFor(ctx, r.db)
	dayStart := time.Now().UTC().Truncate(24 * time.Hour)
	if e := db.Table("tenants").Count(&tenantCount).Error; e != nil {
		return 0, 0, 0, 0, 0, 0, 0, e
	}
	if e := db.Table("tenants").Where("status IN ('active','trial')").Count(&activeTenants).Error; e != nil {
		return 0, 0, 0, 0, 0, 0, 0, e
	}
	if e := db.Table("tenants").Where("status = 'suspended'").Count(&suspendedTenants).Error; e != nil {
		return 0, 0, 0, 0, 0, 0, 0, e
	}
	if e := db.Table("tenant_memberships").Where("status = 'active'").Count(&activeMembers).Error; e != nil {
		return 0, 0, 0, 0, 0, 0, 0, e
	}
	if e := db.Table("support_access_requests").Where("status = 'pending'").Count(&pendingSupport).Error; e != nil {
		return 0, 0, 0, 0, 0, 0, 0, e
	}
	if e := db.Table("support_sessions").Where("status = 'active'").Count(&activeSessions).Error; e != nil {
		return 0, 0, 0, 0, 0, 0, 0, e
	}
	if e := db.Table("platform_audit_events").Where("created_at >= ?", dayStart).Count(&todayAudit).Error; e != nil {
		return 0, 0, 0, 0, 0, 0, 0, e
	}
	return tenantCount, activeTenants, suspendedTenants, activeMembers, pendingSupport, activeSessions, todayAudit, nil
}

func (r *platformRepo) ListTenants(ctx context.Context) ([]PlatformTenantRow, error) {
	rows := []PlatformTenantRow{}
	err := dbFor(ctx, r.db).
		Table("tenants AS t").
		Select(`t.id, t.code, t.name, t.status, COALESCE(t.plan_code,'') AS plan_code,
			COALESCE(t.seat_limit,0) AS seat_limit, t.trial_expires_at, t.authz_revision, t.created_at,
			COUNT(tm.id) AS member_count,
			COUNT(CASE WHEN tm.status = 'active' THEN 1 END) AS active_member_count`).
		Joins("LEFT JOIN tenant_memberships AS tm ON tm.tenant_id = t.id").
		Group("t.id").
		Order("t.created_at DESC").
		Scan(&rows).Error
	return rows, err
}

func (r *platformRepo) FindTenantByCode(ctx context.Context, code string) (*model.Tenant, error) {
	var t model.Tenant
	err := dbFor(ctx, r.db).Where("code = ?", code).First(&t).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &t, nil
}

func (r *platformRepo) InsertTenantTx(ctx context.Context, tenant *model.Tenant, root *model.OrganizationUnit,
	roles []*model.Role, bindings []*model.RolePermissionBinding, evt *model.TenantLifecycleEvent,
) error {
	db := dbFor(ctx, r.db)
	if err := db.Create(tenant).Error; err != nil {
		return err
	}
	if err := db.Create(root).Error; err != nil {
		return err
	}
	for _, role := range roles {
		if err := db.Create(role).Error; err != nil {
			return err
		}
	}
	for i := range bindings {
		if err := db.Create(&bindings[i]).Error; err != nil {
			return err
		}
	}
	return db.Create(evt).Error
}

func (r *platformRepo) FindTenantForUpdate(ctx context.Context, tenantID string) (*model.Tenant, error) {
	var t model.Tenant
	err := lockTenant(dbFor(ctx, r.db)).Where("id = ?", tenantID).First(&t).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &t, nil
}

func (r *platformRepo) FindTenant(ctx context.Context, tenantID string) (*model.Tenant, error) {
	var t model.Tenant
	err := dbFor(ctx, r.db).Where("id = ?", tenantID).First(&t).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &t, nil
}

func (r *platformRepo) UpdateTenant(ctx context.Context, tenantID string, cols map[string]any) error {
	return dbFor(ctx, r.db).Model(&model.Tenant{}).Where("id = ?", tenantID).Updates(cols).Error
}

func (r *platformRepo) FindRootOrgUnit(ctx context.Context, tenantID string) (*model.OrganizationUnit, error) {
	var u model.OrganizationUnit
	err := dbFor(ctx, r.db).
		Where("tenant_id = ? AND unit_type = 'company'", tenantID).
		Order("created_at ASC").First(&u).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &u, nil
}

func (r *platformRepo) FindAdminRole(ctx context.Context, tenantID string) (*model.Role, error) {
	var role model.Role
	err := dbFor(ctx, r.db).
		Where("tenant_id = ? AND status = 'active' AND code IN ('company_admin','legacy_admin')", tenantID).
		// company_admin 优先：字段序取反后 ASC 让它排在前。
		Order("CASE WHEN code = 'company_admin' THEN 0 ELSE 1 END, created_at ASC").
		First(&role).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &role, nil
}

func (r *platformRepo) FindActiveAdminMembership(ctx context.Context, tenantID string) (*model.TenantMembership, error) {
	var m model.TenantMembership
	err := dbFor(ctx, r.db).
		Table("tenant_memberships AS tm").
		Joins("JOIN users AS u ON u.id = tm.user_id AND u.role = 'admin'").
		Where("tm.tenant_id = ? AND tm.status = 'active'", tenantID).
		Select("tm.*").First(&m).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *platformRepo) FindUserByEmail(ctx context.Context, email string) (*model.User, error) {
	var u model.User
	err := dbFor(ctx, r.db).Where("email = ?", email).First(&u).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &u, nil
}

func (r *platformRepo) InsertAdminTx(ctx context.Context, u *model.User, m *model.TenantMembership,
	orgRel *model.OrganizationMembership, assignment *model.MemberRoleAssignment,
) error {
	db := dbFor(ctx, r.db)
	if err := db.Create(u).Error; err != nil {
		return err
	}
	if err := db.Create(m).Error; err != nil {
		return err
	}
	if orgRel != nil {
		if err := db.Create(orgRel).Error; err != nil {
			return err
		}
	}
	if assignment != nil {
		if err := db.Create(assignment).Error; err != nil {
			return err
		}
	}
	return db.Model(&model.Tenant{}).Where("id = ?", m.TenantID).
		Update("authz_revision", gorm.Expr("authz_revision + 1")).Error
}

func (r *platformRepo) InsertLifecycleEvent(ctx context.Context, evt *model.TenantLifecycleEvent) error {
	return dbFor(ctx, r.db).Create(evt).Error
}

func (r *platformRepo) ListOperators(ctx context.Context) ([]PlatformOperatorRow, error) {
	rows := []PlatformOperatorRow{}
	err := dbFor(ctx, r.db).
		Table("platform_operators AS po").
		Joins("JOIN users AS u ON u.id = po.user_id").
		Joins("LEFT JOIN platform_operator_role_assignments AS pora ON pora.operator_id = po.id AND pora.status = 'active'").
		Joins("LEFT JOIN platform_roles AS pr ON pr.id = pora.role_id AND pr.status = 'active'").
		Select(`po.id, po.user_id, u.name, u.email, po.status,
			COALESCE(po.mfa_required, 0) AS mfa_required,
			COALESCE(GROUP_CONCAT(DISTINCT pr.name), '') AS role_names,
			po.updated_at`).
		Group("po.id").
		Order("u.name ASC").
		Scan(&rows).Error
	return rows, err
}

func (r *platformRepo) ExpireStaleSupport(ctx context.Context, now time.Time) error {
	db := dbFor(ctx, r.db)
	if err := db.Model(&model.SupportAccessRequest{}).
		Where("status = 'pending' AND expires_at <= ?", now).
		Update("status", "expired").Error; err != nil {
		return err
	}
	return db.Model(&model.SupportSession{}).
		Where("status = 'active' AND expires_at <= ?", now).
		Update("status", "expired").Error
}

func (r *platformRepo) ListSupportRequests(ctx context.Context) ([]PlatformSupportRequestRow, error) {
	rows := []PlatformSupportRequestRow{}
	err := dbFor(ctx, r.db).
		Table("support_access_requests AS sar").
		Joins("LEFT JOIN tenants AS t ON t.id = sar.tenant_id").
		Joins("LEFT JOIN support_sessions AS ss ON ss.request_id = sar.id").
		Select(`sar.id, sar.tenant_id, COALESCE(t.name,'') AS tenant_name, sar.ticket_no, sar.reason,
			sar.permission_codes_json, sar.requested_minutes, sar.status, sar.requested_by,
			sar.reviewed_by, sar.review_note, sar.expires_at, sar.created_at,
			ss.id AS session_id, ss.status AS session_status, ss.access_count AS session_access_count,
			ss.started_at AS session_started_at, ss.expires_at AS session_expires_at`).
		Order("sar.created_at DESC").
		Limit(200).
		Scan(&rows).Error
	return rows, err
}

func (r *platformRepo) CreateSupportRequest(ctx context.Context, req *model.SupportAccessRequest) error {
	return dbFor(ctx, r.db).Create(req).Error
}

func (r *platformRepo) FindSupportRequestForUpdate(ctx context.Context, id string) (*model.SupportAccessRequest, error) {
	var req model.SupportAccessRequest
	err := lockTenant(dbFor(ctx, r.db)).Where("id = ?", id).First(&req).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &req, nil
}

func (r *platformRepo) UpdateSupportRequest(ctx context.Context, id string, cols map[string]any) error {
	return dbFor(ctx, r.db).Model(&model.SupportAccessRequest{}).Where("id = ?", id).Updates(cols).Error
}

func (r *platformRepo) FindSupportSessionByRequest(ctx context.Context, requestID string) (*model.SupportSession, error) {
	var s model.SupportSession
	err := dbFor(ctx, r.db).Where("request_id = ?", requestID).First(&s).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &s, nil
}

func (r *platformRepo) CreateSupportSession(ctx context.Context, s *model.SupportSession) error {
	return dbFor(ctx, r.db).Create(s).Error
}

func (r *platformRepo) FindSupportSessionForUpdate(ctx context.Context, id string) (*model.SupportSession, error) {
	var s model.SupportSession
	err := lockTenant(dbFor(ctx, r.db)).Where("id = ?", id).First(&s).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &s, nil
}

func (r *platformRepo) UpdateSupportSession(ctx context.Context, id string, cols map[string]any) error {
	return dbFor(ctx, r.db).Model(&model.SupportSession{}).Where("id = ?", id).Updates(cols).Error
}

func (r *platformRepo) IncrementSessionAccess(ctx context.Context, sessionID string, now time.Time) error {
	return dbFor(ctx, r.db).Model(&model.SupportSession{}).Where("id = ?", sessionID).
		Updates(map[string]any{
			"access_count":     gorm.Expr("access_count + 1"),
			"last_accessed_at": now,
		}).Error
}

func (r *platformRepo) QueryTenantResource(ctx context.Context, resource, tenantID string, limit int) ([]map[string]any, error) {
	db := dbFor(ctx, r.db).Limit(limit)
	switch resource {
	case "customers":
		return scanMaps(db.Table("customers").
			Select("id, company, country, stage, owner_id, created_at").
			Where("team_id = ?", tenantID))
	case "leads":
		return scanMaps(db.Table("leads").
			Select("id, company, country, stage, status, owner_id, created_at, last_activity_at").
			Where("team_id = ? AND deleted_at IS NULL", tenantID))
	case "deals":
		return scanMaps(db.Table("deals").
			Select("id, customer_id, title, stage, product, amount, currency, owner_id, updated_at").
			Where("team_id = ?", tenantID))
	case "daily-reports":
		return scanMaps(db.Table("daily_reports").
			Select("id, report_date, report_status, owner_id, submitted_at").
			Where("team_id = ?", tenantID))
	}
	return nil, fmt.Errorf("unknown resource %s", resource)
}

// scanMaps 把查询结果展开成 map 切片（行内字段名保持 SELECT 的 snake_case）。
func scanMaps(q *gorm.DB) ([]map[string]any, error) {
	rows, err := q.Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		m := make(map[string]any, len(cols))
		for i, c := range cols {
			m[c] = vals[i]
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *platformRepo) HealthProbe(ctx context.Context) (string, int64, error) {
	db := dbFor(ctx, r.db)
	var tables int64
	if err := db.Raw("SELECT COUNT(*) FROM sqlite_master WHERE type = 'table'").Scan(&tables).Error; err != nil {
		// sqlite 之外（MySQL）走 information_schema 兜底。
		if err2 := db.Raw("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE()").Scan(&tables).Error; err2 != nil {
			return "", 0, err2
		}
	}
	var version string
	if err := db.Raw("SELECT sqlite_version()").Scan(&version).Error; err != nil {
		if err2 := db.Raw("SELECT VERSION()").Scan(&version).Error; err2 != nil {
			return "", tables, err2
		}
	}
	return version, tables, nil
}

func (r *platformRepo) ListAudit(ctx context.Context, limit int) ([]PlatformAuditRow, error) {
	rows := []PlatformAuditRow{}
	err := dbFor(ctx, r.db).
		Table("platform_audit_events AS pae").
		Joins("JOIN platform_operators AS po ON po.id = pae.actor_operator_id").
		Joins("JOIN users AS u ON u.id = po.user_id").
		Select(`pae.id, pae.action_code, pae.target_type, pae.target_id, pae.tenant_id,
			pae.result_status, pae.reason, pae.request_id, pae.summary_json, u.name AS actor_name,
			pae.created_at`).
		Order("pae.created_at DESC, pae.id DESC").
		Limit(limit).
		Scan(&rows).Error
	return rows, err
}

// jsonToStrings 还原权限码数组。
func jsonToStrings(raw string) []string {
	if raw == "" {
		return []string{}
	}
	var arr []string
	if err := json.Unmarshal([]byte(raw), &arr); err != nil {
		return []string{}
	}
	return arr
}

// lockTenant FOR UPDATE 锁行（bootstrap-admin / 状态变更的并发防护）。sqlite 不支持
// SELECT ... FOR UPDATE，gorm 会在部分方言报错；这里吞掉锁子句失败，语义由
// sqlite 的单写连接兜底。
func lockTenant(tx *gorm.DB) *gorm.DB {
	return tx.Clauses(clause.Locking{Strength: "UPDATE"})
}

// formatPlatformTime 统一输出 RFC3339（Node 端 toISOString）。
func formatPlatformTime(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}
