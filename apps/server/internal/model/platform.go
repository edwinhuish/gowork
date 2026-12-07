package model

import "time"

// 本文件是平台管理面（TODO F1）的表模型：表名与列名沿用 Node 原库的
// platform / support 表。这些表此前只由 Node 侧维护；Go 侧接管
// /api/platform/v1/* 端点后由本服务建表与读写。
//
// 与 iam_mgmt.go 同一约定：跨表引用一律逻辑外键（只建列与索引，不加 FK 约束），
// 保证 sqlite AutoMigrate 可直接建表。

// PlatformRole 映射 platform_roles 表：平台侧角色（与租户内的 roles 无关）。
type PlatformRole struct {
	ID          string    `gorm:"column:id;primaryKey" json:"id"`
	Name        string    `gorm:"column:name" json:"name"`
	Code        string    `gorm:"column:code" json:"code"`
	Description string    `gorm:"column:description" json:"description"`
	Status      string    `gorm:"column:status" json:"status"`
	CreatedAt   time.Time `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt   time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

func (PlatformRole) TableName() string { return "platform_roles" }

// PlatformRolePermission 映射 platform_role_permissions 表：平台角色 ↔ 权限码。
type PlatformRolePermission struct {
	ID             string    `gorm:"column:id;primaryKey" json:"id"`
	RoleID         string    `gorm:"column:role_id;index" json:"roleId"`
	PermissionCode string    `gorm:"column:permission_code;index" json:"permissionCode"`
	CreatedAt      time.Time `gorm:"column:created_at" json:"createdAt"`
}

func (PlatformRolePermission) TableName() string { return "platform_role_permissions" }

// PlatformOperatorRoleAssignment 映射 platform_operator_role_assignments 表：
// 平台运维人员 ↔ 平台角色。status 取值 active / disabled。
type PlatformOperatorRoleAssignment struct {
	ID         string    `gorm:"column:id;primaryKey" json:"id"`
	OperatorID string    `gorm:"column:operator_id;index" json:"operatorId"`
	RoleID     string    `gorm:"column:role_id;index" json:"roleId"`
	Status     string    `gorm:"column:status" json:"status"`
	CreatedAt  time.Time `gorm:"column:created_at" json:"createdAt"`
}

func (PlatformOperatorRoleAssignment) TableName() string {
	return "platform_operator_role_assignments"
}

// PlatformAuditEvent 映射 platform_audit_events 表：平台管理面的操作审计。
// id 前缀 paudit；result_status 固定 success（失败请求不落审计行，与 Node 一致）。
type PlatformAuditEvent struct {
	ID              string    `gorm:"column:id;primaryKey" json:"id"`
	ActorOperatorID string    `gorm:"column:actor_operator_id;index" json:"actorOperatorId"`
	ActionCode      string    `gorm:"column:action_code" json:"actionCode"`
	TargetType      string    `gorm:"column:target_type" json:"targetType"`
	TargetID        string    `gorm:"column:target_id" json:"targetId"`
	TenantID        string    `gorm:"column:tenant_id;index" json:"tenantId"`
	ResultStatus    string    `gorm:"column:result_status" json:"resultStatus"`
	Reason          string    `gorm:"column:reason" json:"reason"`
	RequestID       string    `gorm:"column:request_id" json:"requestId"`
	IpHash          string    `gorm:"column:ip_hash" json:"ipHash"`
	SummaryJSON     string    `gorm:"column:summary_json" json:"summaryJson"`
	CreatedAt       time.Time `gorm:"column:created_at" json:"createdAt"`
}

func (PlatformAuditEvent) TableName() string { return "platform_audit_events" }

// SupportAccessRequest 映射 support_access_requests 表：租户数据的限时支持访问申请。
// status 取值 pending / approved / rejected / expired；expires_at 是申请本身的
// 有效期（默认 24 小时），与支持会话的到期时间（requested_minutes）是两回事。
type SupportAccessRequest struct {
	ID                  string     `gorm:"column:id;primaryKey" json:"id"`
	TenantID            string     `gorm:"column:tenant_id;index" json:"tenantId"`
	TicketNo            string     `gorm:"column:ticket_no" json:"ticketNo"`
	Reason              string     `gorm:"column:reason" json:"reason"`
	PermissionCodesJSON string     `gorm:"column:permission_codes_json" json:"permissionCodesJson"`
	RequestedMinutes    int        `gorm:"column:requested_minutes" json:"requestedMinutes"`
	Status              string     `gorm:"column:status;index" json:"status"`
	RequestedBy         string     `gorm:"column:requested_by;index" json:"requestedBy"`
	ReviewedBy          string     `gorm:"column:reviewed_by" json:"reviewedBy"`
	ReviewNote          string     `gorm:"column:review_note" json:"reviewNote"`
	ReviewedAt          *time.Time `gorm:"column:reviewed_at" json:"reviewedAt"`
	ExpiresAt           time.Time  `gorm:"column:expires_at" json:"expiresAt"`
	CreatedAt           time.Time  `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt           time.Time  `gorm:"column:updated_at" json:"updatedAt"`
}

func (SupportAccessRequest) TableName() string { return "support_access_requests" }

// SupportSession 映射 support_sessions 表：批准后开启的限时支持会话。
// 一个申请最多一个会话（request_id 唯一）；status 取值 active / terminated / expired。
type SupportSession struct {
	ID                  string     `gorm:"column:id;primaryKey" json:"id"`
	RequestID           string     `gorm:"column:request_id;uniqueIndex" json:"requestId"`
	TenantID            string     `gorm:"column:tenant_id;index" json:"tenantId"`
	OperatorID          string     `gorm:"column:operator_id;index" json:"operatorId"`
	PermissionCodesJSON string     `gorm:"column:permission_codes_json" json:"permissionCodesJson"`
	Status              string     `gorm:"column:status" json:"status"`
	StartedAt           time.Time  `gorm:"column:started_at" json:"startedAt"`
	ExpiresAt           time.Time  `gorm:"column:expires_at" json:"expiresAt"`
	TerminatedAt        *time.Time `gorm:"column:terminated_at" json:"terminatedAt"`
	TerminatedBy        string     `gorm:"column:terminated_by" json:"terminatedBy"`
	TerminationReason   string     `gorm:"column:termination_reason" json:"terminationReason"`
	AccessCount         int        `gorm:"column:access_count" json:"accessCount"`
	LastAccessedAt      *time.Time `gorm:"column:last_accessed_at" json:"lastAccessedAt"`
	CreatedAt           time.Time  `gorm:"column:created_at" json:"createdAt"`
}

func (SupportSession) TableName() string { return "support_sessions" }

// TenantLifecycleEvent 映射 tenant_lifecycle_events 表：租户状态流转留痕
// （created / suspend / restore），previous_status 为空串表示创建。
type TenantLifecycleEvent struct {
	ID              string    `gorm:"column:id;primaryKey" json:"id"`
	TenantID        string    `gorm:"column:tenant_id;index" json:"tenantId"`
	EventType       string    `gorm:"column:event_type" json:"eventType"`
	PreviousStatus  string    `gorm:"column:previous_status" json:"previousStatus"`
	NextStatus      string    `gorm:"column:next_status" json:"nextStatus"`
	Reason          string    `gorm:"column:reason" json:"reason"`
	ActorOperatorID string    `gorm:"column:actor_operator_id" json:"actorOperatorId"`
	CreatedAt       time.Time `gorm:"column:created_at" json:"createdAt"`
}

func (TenantLifecycleEvent) TableName() string { return "tenant_lifecycle_events" }
