package model

import "time"

// 本文件是成员与组织域（TODO C1）的表模型：表名与列名沿用 Node 原库的 IAM 表。
// 这些表之前由 Node 侧维护；Go 侧接管成员与组织端点后由本服务建表与读写。

// Tenant 映射 tenants 表：租户（公司）主档，authz_revision 是授权版本号，
// 每次成员/组织变更后 +1（Node 的 bumpRevision）。
type Tenant struct {
	ID            string    `gorm:"column:id;primaryKey" json:"id"`
	Name          string    `gorm:"column:name" json:"name"`
	Status        string    `gorm:"column:status" json:"status"`
	AuthzRevision int       `gorm:"column:authz_revision" json:"authzRevision"`
	CreatedAt     time.Time `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt     time.Time `gorm:"column:updated_at" json:"updatedAt"`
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
	TenantID     string     `gorm:"column:tenant_id;uniqueIndex:uk_org_membership;index" json:"tenantId"`
	MembershipID string     `gorm:"column:membership_id;uniqueIndex:uk_org_membership;index" json:"membershipId"`
	OrgUnitID    string     `gorm:"column:org_unit_id;uniqueIndex:uk_org_membership;index" json:"orgUnitId"`
	RelationType string     `gorm:"column:relation_type;uniqueIndex:uk_org_membership" json:"relationType"`
	ValidFrom    time.Time  `gorm:"column:valid_from" json:"validFrom"`
	ValidUntil   *time.Time `gorm:"column:valid_until" json:"validUntil"`
	CreatedAt    time.Time  `gorm:"column:created_at" json:"createdAt"`
}

func (OrganizationMembership) TableName() string { return "organization_memberships" }

// Role 映射 roles 表：租户内角色。
type Role struct {
	ID        string    `gorm:"column:id;primaryKey" json:"id"`
	TenantID  string    `gorm:"column:tenant_id;index" json:"tenantId"`
	Code      string    `gorm:"column:code" json:"code"`
	Name      string    `gorm:"column:name" json:"name"`
	Status    string    `gorm:"column:status" json:"status"`
	CreatedAt time.Time `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

func (Role) TableName() string { return "roles" }

// MemberRoleAssignment 映射 member_role_assignments 表：成员的角色分配。
type MemberRoleAssignment struct {
	ID           string     `gorm:"column:id;primaryKey" json:"id"`
	TenantID     string     `gorm:"column:tenant_id;index" json:"tenantId"`
	MembershipID string     `gorm:"column:membership_id;index" json:"membershipId"`
	RoleID       string     `gorm:"column:role_id" json:"roleId"`
	Status       string     `gorm:"column:status" json:"status"`
	Reason       string     `gorm:"column:reason" json:"reason"`
	GrantedBy    string     `gorm:"column:granted_by" json:"grantedBy"`
	GrantedAt    time.Time  `gorm:"column:granted_at" json:"grantedAt"`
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
	ResultStatus string    `gorm:"column:result_status" json:"resultStatus"`
	Impact       string    `gorm:"column:impact" json:"impact"`
	SessionHash  string    `gorm:"column:session_hash" json:"sessionHash"`
	IpHash       string    `gorm:"column:ip_hash" json:"ipHash"`
	After        string    `gorm:"column:after" json:"after"`
	CreatedAt    time.Time `gorm:"column:created_at" json:"createdAt"`
}

func (AuthorizationAuditEvent) TableName() string { return "authorization_audit_events" }

// PlatformOperator 映射 platform_operators 表：平台运维账号。
// 成员删除前要检查目标是否同时是平台运维（是则拒绝）。
type PlatformOperator struct {
	ID        string    `gorm:"column:id;primaryKey" json:"id"`
	UserID    string    `gorm:"column:user_id;index" json:"userId"`
	Status    string    `gorm:"column:status" json:"status"`
	CreatedAt time.Time `gorm:"column:created_at" json:"createdAt"`
}

func (PlatformOperator) TableName() string { return "platform_operators" }

// ApprovalTask 映射 approval_tasks 表：审批任务。
// 成员删除前要检查待处理任务数。
type ApprovalTask struct {
	ID        string    `gorm:"column:id;primaryKey" json:"id"`
	TenantID  string    `gorm:"column:tenant_id;index" json:"tenantId"`
	Assignee  string    `gorm:"column:assignee_id;index" json:"assigneeId"`
	Status    string    `gorm:"column:status" json:"status"`
	CreatedAt time.Time `gorm:"column:created_at" json:"createdAt"`
}

func (ApprovalTask) TableName() string { return "approval_tasks" }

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
