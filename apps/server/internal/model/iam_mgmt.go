package model

import "time"

// 本文件是成员与组织域（TODO C1）的表模型：表名与列名沿用 Node 原库的 IAM 表。
// 这些表之前由 Node 侧维护；Go 侧接管成员与组织端点后由本服务建表与读写。

// Tenant 映射 tenants 表：租户（公司）主档，authz_revision 是授权版本号，
// 每次成员/组织变更后 +1（Node 的 bumpRevision）。
type Tenant struct {
	ID            string     `gorm:"column:id;primaryKey" json:"id"`
	Code          string     `gorm:"column:code;uniqueIndex" json:"code"`
	Name          string     `gorm:"column:name" json:"name"`
	Status        string     `gorm:"column:status" json:"status"`
	PlanCode      string     `gorm:"column:plan_code" json:"planCode"`
	SeatLimit     int        `gorm:"column:seat_limit" json:"seatLimit"`
	TrialExpires  *time.Time `gorm:"column:trial_expires_at" json:"trialExpiresAt"`
	DataRegion    string     `gorm:"column:data_region" json:"dataRegion"`
	Timezone      string     `gorm:"column:timezone" json:"timezone"`
	Locale        string     `gorm:"column:locale" json:"locale"`
	AuthzRevision int64      `gorm:"column:authz_revision" json:"authzRevision"`
	CreatedAt     time.Time  `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt     time.Time  `gorm:"column:updated_at" json:"updatedAt"`
}

func (Tenant) TableName() string { return "tenants" }

// TenantMembership 映射 tenant_memberships 表：用户在某租户下的成员身份。
// status 取值 active / invited / disabled。
type TenantMembership struct {
	ID string `gorm:"column:id;primaryKey" json:"id"`
	// TenantID 与 UserID 是逻辑外键（Node 原库靠触发器维护完整性，
	// Go 侧只建列与索引，不加 FK 约束，保证 sqlite AutoMigrate 可直接建表）。
	TenantID              string    `gorm:"column:tenant_id;index" json:"tenantId"`
	UserID                string    `gorm:"column:user_id;index" json:"userId"`
	Status                string    `gorm:"column:status" json:"status"`
	LegacyRole            string    `gorm:"column:legacy_role" json:"legacyRole"`
	PrimaryOrgUnitID      *string   `gorm:"column:primary_org_unit_id" json:"primaryOrgUnitId"`
	MembershipAuthVersion int       `gorm:"column:membership_auth_version" json:"membershipAuthVersion"`
	Revision              int       `gorm:"column:revision" json:"revision"`
	CreatedAt             time.Time `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt             time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

func (TenantMembership) TableName() string { return "tenant_memberships" }

// OrganizationMembership 映射 organization_memberships 表：成员与组织节点的归属关系。
// relation_type 取值 primary / secondary；valid_until 非空表示关系已关闭。
type OrganizationMembership struct {
	ID string `gorm:"column:id;primaryKey" json:"id"`
	// 唯一索引对齐 Node 的 uk(tenant_id, membership_id, org_unit_id, relation_type)，
	// upsert 语义靠它支撑。
	TenantID     string `gorm:"column:tenant_id;uniqueIndex:uk_org_membership;index" json:"tenantId"`
	MembershipID string `gorm:"column:membership_id;uniqueIndex:uk_org_membership;index" json:"membershipId"`
	OrgUnitID    string `gorm:"column:org_unit_id;uniqueIndex:uk_org_membership;index" json:"orgUnitId"`
	RelationType string `gorm:"column:relation_type;uniqueIndex:uk_org_membership" json:"relationType"`
	// IsLeader：该成员是否是组织节点的负责人（审批人解析 requester_manager 用）。
	IsLeader   bool       `gorm:"column:is_leader" json:"isLeader"`
	ValidFrom  time.Time  `gorm:"column:valid_from" json:"validFrom"`
	ValidUntil *time.Time `gorm:"column:valid_until" json:"validUntil"`
	CreatedAt  time.Time  `gorm:"column:created_at" json:"createdAt"`
}

func (OrganizationMembership) TableName() string { return "organization_memberships" }

// Role 映射 roles 表：租户内角色。
// is_protected 是系统预设角色（legacy_admin 等），不能停用、改权限要做基线校验。
type Role struct {
	ID          string    `gorm:"column:id;primaryKey" json:"id"`
	TenantID    string    `gorm:"column:tenant_id;index" json:"tenantId"`
	Code        string    `gorm:"column:code" json:"code"`
	Name        string    `gorm:"column:name" json:"name"`
	Description string    `gorm:"column:description" json:"description"`
	Source      string    `gorm:"column:source" json:"source"`
	Status      string    `gorm:"column:status" json:"status"`
	IsProtected bool      `gorm:"column:is_protected" json:"isProtected"`
	VersionNo   int64     `gorm:"column:version_no" json:"versionNo"`
	CreatedBy   string    `gorm:"column:created_by" json:"createdBy"`
	UpdatedBy   string    `gorm:"column:updated_by" json:"updatedBy"`
	CreatedAt   time.Time `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt   time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

func (Role) TableName() string { return "roles" }

// Permission 映射 permissions 表：租户无关的权限目录（种子来自 iam-foundation.ts 的
// IAM_PERMISSION_CATALOG，见 service 包的 iamPermissionSeedCatalog 与 bootstrap 的播种）。
type Permission struct {
	Code              string    `gorm:"column:code;primaryKey" json:"code"`
	DomainName        string    `gorm:"column:domain_name" json:"domainName"`
	ModuleName        string    `gorm:"column:module_name" json:"module"`
	ResourceName      string    `gorm:"column:resource_name" json:"resourceName"`
	ActionName        string    `gorm:"column:action_name" json:"actionName"`
	Name              string    `gorm:"column:name" json:"name"`
	Description       string    `gorm:"column:description" json:"description"`
	RiskLevel         string    `gorm:"column:risk_level" json:"riskLevel"`
	ScopeModesJSON    string    `gorm:"column:scope_modes_json" json:"scopeModes"`
	Status            string    `gorm:"column:status" json:"status"`
	IntroducedVersion string    `gorm:"column:introduced_version" json:"introducedVersion"`
	UpdatedAt         time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

func (Permission) TableName() string { return "permissions" }

// RolePermissionBinding 映射 role_permission_bindings 表：角色 ↔ 权限码 + 作用域。
// uk(tenant_id, role_id, permission_code, scope_mode) 与 Node 原库一致。
type RolePermissionBinding struct {
	ID              string    `gorm:"column:id;primaryKey" json:"id"`
	TenantID        string    `gorm:"column:tenant_id;uniqueIndex:uk_rpb;index" json:"tenantId"`
	RoleID          string    `gorm:"column:role_id;uniqueIndex:uk_rpb" json:"roleId"`
	PermissionCode  string    `gorm:"column:permission_code;uniqueIndex:uk_rpb;index" json:"permissionCode"`
	ScopeMode       string    `gorm:"column:scope_mode;uniqueIndex:uk_rpb" json:"scopeMode"`
	ScopeConfigJSON *string   `gorm:"column:scope_config_json" json:"scopeConfigJson"`
	CreatedBy       string    `gorm:"column:created_by" json:"createdBy"`
	CreatedAt       time.Time `gorm:"column:created_at" json:"createdAt"`
}

func (RolePermissionBinding) TableName() string { return "role_permission_bindings" }

// MemberRoleAssignment 映射 member_role_assignments 表：成员的角色分配。
// uk(tenant_id, membership_id, role_id) 支撑 member.roles.replace 的 upsert 语义。
type MemberRoleAssignment struct {
	ID           string     `gorm:"column:id;primaryKey" json:"id"`
	TenantID     string     `gorm:"column:tenant_id;uniqueIndex:uk_mra;index" json:"tenantId"`
	MembershipID string     `gorm:"column:membership_id;uniqueIndex:uk_mra;index" json:"membershipId"`
	RoleID       string     `gorm:"column:role_id;uniqueIndex:uk_mra" json:"roleId"`
	Status       string     `gorm:"column:status" json:"status"`
	Reason       string     `gorm:"column:reason" json:"reason"`
	GrantedBy    string     `gorm:"column:granted_by" json:"grantedBy"`
	GrantedAt    time.Time  `gorm:"column:granted_at" json:"grantedAt"`
	RevokedBy    string     `gorm:"column:revoked_by" json:"revokedBy"`
	RevokedAt    *time.Time `gorm:"column:revoked_at" json:"revokedAt"`
}

func (MemberRoleAssignment) TableName() string { return "member_role_assignments" }

// AuthorizationRevision 映射 authorization_revisions 表：每个成员的授权版本号。
// 主键 (tenant_id, membership_id)；membership_id 为空串的行是租户级版本。
type AuthorizationRevision struct {
	TenantID     string    `gorm:"column:tenant_id;primaryKey" json:"tenantId"`
	MembershipID string    `gorm:"column:membership_id;primaryKey" json:"membershipId"`
	Revision     int       `gorm:"column:revision" json:"revision"`
	UpdatedAt    time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

func (AuthorizationRevision) TableName() string { return "authorization_revisions" }

// AuthorizationAuditEvent 映射 authorization_audit_events 表：授权变更审计。
type AuthorizationAuditEvent struct {
	ID           string    `gorm:"column:id;primaryKey" json:"id"`
	TenantID     string    `gorm:"column:tenant_id;index" json:"tenantId"`
	ActorID      string    `gorm:"column:actor_id" json:"actorId"`
	TargetType   string    `gorm:"column:target_type" json:"targetType"`
	TargetID     string    `gorm:"column:target_id" json:"targetId"`
	Action       string    `gorm:"column:action" json:"action"`
	Reason       string    `gorm:"column:reason" json:"reason"`
	TicketNo     string    `gorm:"column:ticket_no" json:"ticketNo"`
	ResultStatus string    `gorm:"column:result_status" json:"resultStatus"`
	Impact       string    `gorm:"column:impact" json:"impact"`
	SessionHash  string    `gorm:"column:session_hash" json:"sessionHash"`
	IpHash       string    `gorm:"column:ip_hash" json:"ipHash"`
	After        string    `gorm:"column:after" json:"after"`
	CreatedAt    time.Time `gorm:"column:created_at" json:"createdAt"`
}

func (AuthorizationAuditEvent) TableName() string { return "authorization_audit_events" }

// MemberPermissionGrant 映射 member_permission_grants 表：成员临时授权。
// status 取值 active / revoked / expired；valid_until 是授权截止时间。
type MemberPermissionGrant struct {
	ID string `gorm:"column:id;primaryKey" json:"id"`
	// uk 语义对齐 Node 的 idx_member_permission_active(tenant_id, membership_id, status, valid_until)。
	TenantID        string     `gorm:"column:tenant_id;index:idx_mpg_member,priority:1" json:"tenantId"`
	MembershipID    string     `gorm:"column:membership_id;index:idx_mpg_member,priority:2" json:"membershipId"`
	PermissionCode  string     `gorm:"column:permission_code;index" json:"permissionCode"`
	ScopeMode       string     `gorm:"column:scope_mode" json:"scopeMode"`
	ScopeConfigJSON *string    `gorm:"column:scope_config_json" json:"scopeConfigJson"`
	ValidUntil      time.Time  `gorm:"column:valid_until;index:idx_mpg_member,priority:4" json:"validUntil"`
	Reason          string     `gorm:"column:reason" json:"reason"`
	TicketNo        string     `gorm:"column:ticket_no" json:"ticketNo"`
	GrantedBy       string     `gorm:"column:granted_by" json:"grantedBy"`
	Status          string     `gorm:"column:status;index:idx_mpg_member,priority:3" json:"status"`
	RevokedBy       string     `gorm:"column:revoked_by" json:"revokedBy"`
	RevokedAt       *time.Time `gorm:"column:revoked_at" json:"revokedAt"`
	CreatedAt       time.Time  `gorm:"column:created_at" json:"createdAt"`
}

func (MemberPermissionGrant) TableName() string { return "member_permission_grants" }

// PlatformOperator 映射 platform_operators 表：平台运维账号。
// 成员删除前要检查目标是否同时是平台运维（是则拒绝）。
// MfaRequired / UpdatedAt 由 TODO F1（平台管理面）补齐：列表端点输出
// mfaRequired 与 updatedAt，列沿用 Node 原库。
type PlatformOperator struct {
	ID          string    `gorm:"column:id;primaryKey" json:"id"`
	UserID      string    `gorm:"column:user_id;index" json:"userId"`
	Status      string    `gorm:"column:status" json:"status"`
	MfaRequired bool      `gorm:"column:mfa_required" json:"mfaRequired"`
	CreatedAt   time.Time `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt   time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

func (PlatformOperator) TableName() string { return "platform_operators" }

// ApprovalTask 已随 TODO C4 移到 approval.go，按 Node 正本扩成全列模型。

// OrganizationUnit 映射 organization_units 表：组织树节点。
// root 节点 parent_id 为空串，path 形如 /<id>/（根）或 <父path><id>/。
type OrganizationUnit struct {
	ID        string    `gorm:"column:id;primaryKey" json:"id"`
	TenantID  string    `gorm:"column:tenant_id;index" json:"tenantId"`
	ParentID  string    `gorm:"column:parent_id;index" json:"parentId"`
	Path      string    `gorm:"column:path" json:"path"`
	Name      string    `gorm:"column:name" json:"name"`
	Code      string    `gorm:"column:code" json:"code"`
	Depth     int       `gorm:"column:depth" json:"depth"`
	SortOrder int       `gorm:"column:sort_order" json:"sortOrder"`
	UnitType  string    `gorm:"column:unit_type" json:"unitType"`
	Status    string    `gorm:"column:status" json:"status"`
	VersionNo int       `gorm:"column:version_no" json:"versionNo"`
	CreatedAt time.Time `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

func (OrganizationUnit) TableName() string { return "organization_units" }
