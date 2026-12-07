package dto

// 平台管理面（/api/platform/v1/*，TODO F1）的请求/响应结构。
// 字段名沿用 Node 正本 platform-operations-service.ts 的 camelCase 输出，
// 文案与状态码与 Node 一致（契约见 docs/contracts/api.md 的「平台管理面」节）。

// ---- 总览 ----

// PlatformOverviewResponse GET /api/platform/v1/overview。
type PlatformOverviewResponse struct {
	GeneratedAt string          `json:"generatedAt"`
	Metrics     PlatformMetrics `json:"metrics"`
}

// PlatformMetrics 总览的七项计数。
type PlatformMetrics struct {
	TenantCount          int64 `json:"tenantCount"`
	ActiveTenantCount    int64 `json:"activeTenantCount"`
	SuspendedTenantCount int64 `json:"suspendedTenantCount"`
	ActiveMemberCount    int64 `json:"activeMemberCount"`
	PendingSupportCount  int64 `json:"pendingSupportCount"`
	ActiveSupportCount   int64 `json:"activeSupportCount"`
	TodayAuditCount      int64 `json:"todayAuditCount"`
}

// ---- 租户 ----

// PlatformTenantItem GET /tenants 的租户条目。
type PlatformTenantItem struct {
	ID                    string `json:"id"`
	Code                  string `json:"code"`
	Name                  string `json:"name"`
	Status                string `json:"status"`
	PlanCode              string `json:"planCode"`
	SeatLimit             int    `json:"seatLimit"`
	MemberCount           int64  `json:"memberCount"`
	ActiveMemberCount     int64  `json:"activeMemberCount"`
	AuthorizationRevision int64  `json:"authorizationRevision"`
	TrialExpiresAt        string `json:"trialExpiresAt"`
	CreatedAt             string `json:"createdAt"`
}

// PlatformTenantListResponse GET /api/platform/v1/tenants。
type PlatformTenantListResponse struct {
	Tenants []PlatformTenantItem `json:"tenants"`
}

// PlatformTenantCreateRequest POST /api/platform/v1/tenants。
type PlatformTenantCreateRequest struct {
	Name      string  `json:"name" binding:"required"`
	Code      string  `json:"code" binding:"required"`
	PlanCode  *string `json:"planCode"`
	SeatLimit *int    `json:"seatLimit"`
	Reason    *string `json:"reason"`
}

// PlatformTenantCreated 创建成功后回显的租户概要。
type PlatformTenantCreated struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Code      string `json:"code"`
	Status    string `json:"status"`
	PlanCode  string `json:"planCode"`
	SeatLimit int    `json:"seatLimit"`
}

// PlatformTenantCreateResponse POST /tenants 的响应。
type PlatformTenantCreateResponse struct {
	OK      bool                  `json:"ok"`
	Tenant  PlatformTenantCreated `json:"tenant"`
	AuditID string                `json:"auditId"`
}

// PlatformBootstrapAdminRequest POST /tenants/{id}/bootstrap-admin。
type PlatformBootstrapAdminRequest struct {
	Name     string  `json:"name" binding:"required"`
	Email    string  `json:"email" binding:"required"`
	Password string  `json:"password" binding:"required"`
	Reason   *string `json:"reason"`
}

// PlatformAdministrator bootstrap-admin 回显的管理员概要。
type PlatformAdministrator struct {
	ID           string `json:"id"`
	MembershipID string `json:"membershipId"`
	Name         string `json:"name"`
	Email        string `json:"email"`
	TenantID     string `json:"tenantId"`
}

// PlatformBootstrapAdminResponse POST /tenants/{id}/bootstrap-admin 的响应。
type PlatformBootstrapAdminResponse struct {
	OK            bool                  `json:"ok"`
	Administrator PlatformAdministrator `json:"administrator"`
	AuditID       string                `json:"auditId"`
}

// PlatformTenantActionRequest POST /tenants/{id}/suspend|restore。
type PlatformTenantActionRequest struct {
	Reason string `json:"reason" binding:"required"`
}

// PlatformTenantActionResponse 状态变更的响应。
type PlatformTenantActionResponse struct {
	OK       bool   `json:"ok"`
	TenantID string `json:"tenantId"`
	Status   string `json:"status"`
	AuditID  string `json:"auditId"`
}

// ---- 平台运维人员 ----

// PlatformOperatorItem GET /operators 的条目。
type PlatformOperatorItem struct {
	ID          string `json:"id"`
	UserID      string `json:"userId"`
	Name        string `json:"name"`
	Email       string `json:"email"`
	Status      string `json:"status"`
	MfaRequired bool   `json:"mfaRequired"`
	RoleNames   string `json:"roleNames"`
	UpdatedAt   string `json:"updatedAt"`
}

// PlatformOperatorListResponse GET /api/platform/v1/operators。
type PlatformOperatorListResponse struct {
	Operators []PlatformOperatorItem `json:"operators"`
}

// ---- 支持申请与会话 ----

// PlatformSupportRequestCreateRequest POST /support-requests。
type PlatformSupportRequestCreateRequest struct {
	TenantID         string   `json:"tenantId" binding:"required"`
	TicketNo         string   `json:"ticketNo" binding:"required"`
	Reason           string   `json:"reason" binding:"required"`
	PermissionCodes  []string `json:"permissionCodes"`
	RequestedMinutes *int     `json:"requestedMinutes"`
}

// PlatformSessionBrief 支持申请条目内嵌的会话概要（无会话时为 null）。
type PlatformSessionBrief struct {
	ID          string `json:"id"`
	Status      string `json:"status"`
	AccessCount int    `json:"accessCount"`
	StartedAt   string `json:"startedAt"`
	ExpiresAt   string `json:"expiresAt"`
}

// PlatformSupportRequestItem GET /support-requests 的条目。
type PlatformSupportRequestItem struct {
	ID                string                `json:"id"`
	TenantID          string                `json:"tenantId"`
	TenantName        string                `json:"tenantName"`
	TicketNo          string                `json:"ticketNo"`
	Reason            string                `json:"reason"`
	PermissionCodes   []string              `json:"permissionCodes"`
	RequestedMinutes  int                   `json:"requestedMinutes"`
	Status            string                `json:"status"`
	RequestedByUserID string                `json:"requestedByUserId"`
	ReviewedByUserID  string                `json:"reviewedByUserId"`
	ReviewNote        string                `json:"reviewNote"`
	Session           *PlatformSessionBrief `json:"session"`
	CreatedAt         string                `json:"createdAt"`
	ExpiresAt         string                `json:"expiresAt"`
}

// PlatformSupportRequestListResponse GET /api/platform/v1/support-requests。
type PlatformSupportRequestListResponse struct {
	Requests []PlatformSupportRequestItem `json:"requests"`
}

// PlatformSupportRequestCreateResponse POST /support-requests 的响应。
type PlatformSupportRequestCreateResponse struct {
	OK        bool   `json:"ok"`
	RequestID string `json:"requestId"`
	Status    string `json:"status"`
	AuditID   string `json:"auditId"`
}

// PlatformSessionStartResponse POST /support-requests/{id}/start-session 的响应。
// 复用已有会话时没有审计（auditId 为空串且 omitempty 不输出）。
type PlatformSessionStartResponse struct {
	OK        bool   `json:"ok"`
	SessionID string `json:"sessionId"`
	Status    string `json:"status"`
	ExpiresAt string `json:"expiresAt"`
	Reused    bool   `json:"reused"`
	AuditID   string `json:"auditId,omitempty"`
}

// PlatformSupportDecisionRequest POST /support-requests/{id}/approve|reject。
type PlatformSupportDecisionRequest struct {
	ReviewNote string `json:"reviewNote" binding:"required"`
}

// PlatformSupportDecisionResponse 审批的响应。
type PlatformSupportDecisionResponse struct {
	OK        bool   `json:"ok"`
	RequestID string `json:"requestId"`
	Status    string `json:"status"`
	AuditID   string `json:"auditId"`
}

// PlatformSessionTerminateRequest POST /support-sessions/{id}/terminate。
type PlatformSessionTerminateRequest struct {
	Reason *string `json:"reason"`
}

// PlatformSessionTerminateResponse 结束会话的响应。
type PlatformSessionTerminateResponse struct {
	OK        bool   `json:"ok"`
	SessionID string `json:"sessionId"`
	Status    string `json:"status"`
	AuditID   string `json:"auditId"`
}

// PlatformSupportResourceResponse GET /support-sessions/{id}/resources/{resource}。
// items 原样透传租户业务数据的行（map），不在此处固化列结构。
type PlatformSupportResourceResponse struct {
	SessionID      string           `json:"sessionId"`
	TenantID       string           `json:"tenantId"`
	PermissionCode string           `json:"permissionCode"`
	Items          []map[string]any `json:"items"`
	GeneratedAt    string           `json:"generatedAt"`
}

// ---- 健康检查与审计 ----

// PlatformHealthService GET /health 的服务条目。
type PlatformHealthService struct {
	Code       string `json:"code"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	LatencyMs  int64  `json:"latencyMs"`
	Version    string `json:"version,omitempty"`
	TableCount int64  `json:"tableCount,omitempty"`
}

// PlatformHealthResponse GET /api/platform/v1/health。
type PlatformHealthResponse struct {
	GeneratedAt string                  `json:"generatedAt"`
	Services    []PlatformHealthService `json:"services"`
}

// PlatformAuditEntry GET /audit 的条目。summary 保持 summary_json 原样字符串。
type PlatformAuditEntry struct {
	ID           string `json:"id"`
	ActionCode   string `json:"actionCode"`
	TargetType   string `json:"targetType"`
	TargetID     string `json:"targetId"`
	TenantID     string `json:"tenantId"`
	ResultStatus string `json:"resultStatus"`
	Reason       string `json:"reason"`
	RequestID    string `json:"requestId"`
	Summary      string `json:"summary"`
	ActorName    string `json:"actorName"`
	CreatedAt    string `json:"createdAt"`
}

// PlatformAuditResponse GET /api/platform/v1/audit。
type PlatformAuditResponse struct {
	Events []PlatformAuditEntry `json:"events"`
}
