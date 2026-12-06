package dto

// 本文件是成员与组织端点（TODO C1）的对外形状。
//
// 字段名对齐 Node 参考实现 iam-management-service.ts 的返回体：
// GET 端点回 {data, metrics?}，mutation 回 {ok, data, auditId, authorizationRevision, requestId}。
// 这些端点带自己的信封（不是全局裸 JSON 那一套），是刻意保持与 Node 原形状一致。

// ---- 公共信封 ----

// IamMutationResponse 是成员与组织全部 mutation 的统一响应体。
// Data 字段用 map 承载：各操作的 after 形状不同且前端只做展示消费。
type IamMutationResponse struct {
	OK                    bool           `json:"ok"`
	Data                  map[string]any `json:"data"`
	AuditID               string         `json:"auditId"`
	AuthorizationRevision int            `json:"authorizationRevision"`
	RequestID             string         `json:"requestId"`
}

// ---- 成员 ----

// MemberOverviewItem 是 GET /api/v1/members 里 data 数组的元素。
type MemberOverviewItem struct {
	ID                             string   `json:"id"`
	MembershipID                   string   `json:"membershipId"`
	Name                           string   `json:"name"`
	Email                          string   `json:"email"`
	Avatar                         string   `json:"avatar"`
	Status                         string   `json:"status"`
	RoleID                         string   `json:"roleId"`
	RoleCode                       string   `json:"roleCode"`
	RoleName                       string   `json:"roleName"`
	EmployeeNo                     string   `json:"employeeNo"`
	Title                          string   `json:"title"`
	OrganizationUnitID             string   `json:"organizationUnitId"`
	OrganizationUnitName           string   `json:"organizationUnitName"`
	OrganizationUnitIDs            []string `json:"organizationUnitIds"`
	SecondaryOrganizationUnitIDs   []string `json:"secondaryOrganizationUnitIds"`
	SecondaryOrganizationUnitNames []string `json:"secondaryOrganizationUnitNames"`
	RoleIDs                        []string `json:"roleIds"`
	TemporaryGrants                []any    `json:"temporaryGrants"`
}

// IamMemberMetrics 是 GET /api/v1/members 的 metrics。
type IamMemberMetrics struct {
	MemberCount           int `json:"memberCount"`
	ActiveMemberCount     int `json:"activeMemberCount"`
	RoleCount             int `json:"roleCount"`
	OrganizationUnitCount int `json:"organizationUnitCount"`
	UnassignedMemberCount int `json:"unassignedMemberCount"`
}

// IamMemberOverviewResponse 是 GET /api/v1/members 的响应体。
type IamMemberOverviewResponse struct {
	Data    []MemberOverviewItem `json:"data"`
	Metrics IamMemberMetrics     `json:"metrics"`
}

// IamMemberCreateRequest 是 POST /api/v1/members 的入参。
type IamMemberCreateRequest struct {
	TenantID string `json:"tenantId" binding:"omitempty,max=64"`
	Name     string `json:"name" binding:"required,max=120"`
	Email    string `json:"email" binding:"required,email,max=160"`
	// 密码与角色是否非空由 service 校验（文案要逐字对齐 Node，binding 只管格式）。
	Password string `json:"password" binding:"max=128"`
	RoleID   string `json:"roleId" binding:"max=64"`
	Reason   string `json:"reason" binding:"omitempty,max=500"`
}

// IamMemberUpdateRequest 是 PATCH /api/v1/members/{id} 的入参：字段全部可选。
type IamMemberUpdateRequest struct {
	TenantID           *string `json:"tenantId" binding:"omitempty,max=64"`
	Status             *string `json:"status" binding:"omitempty,oneof=active suspended"`
	OrganizationUnitID *string `json:"organizationUnitId" binding:"omitempty,max=64"`
	Reason             *string `json:"reason" binding:"omitempty,max=500"`
}

// IamMemberDeleteRequest 是 DELETE /api/v1/members/{id} 的入参。
type IamMemberDeleteRequest struct {
	TenantID    *string `json:"tenantId" binding:"omitempty,max=64"`
	ConfirmName string  `json:"confirmName" binding:"required,max=120"`
	Reason      *string `json:"reason" binding:"omitempty,max=500"`
}

// IamAssignOrgRequest 是 PUT /api/v1/members/{id}/organization-memberships 的入参。
type IamAssignOrgRequest struct {
	TenantID                     *string  `json:"tenantId" binding:"omitempty,max=64"`
	OrganizationUnitID           string   `json:"organizationUnitId" binding:"required,max=64"`
	SecondaryOrganizationUnitIDs []string `json:"secondaryOrganizationUnitIds" binding:"omitempty,max=20,dive,max=64"`
	Reason                       *string  `json:"reason" binding:"omitempty,max=500"`
}

// ---- 组织 ----

// OrgUnitItem 是 GET /api/v1/organization-units 里 data 数组的元素。
type OrgUnitItem struct {
	ID          string `json:"id"`
	ParentID    string `json:"parentId"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	MemberCount int    `json:"memberCount"`
	Status      string `json:"status"`
	Code        string `json:"code"`
}

// IamOrgUnitListResponse 是 GET /api/v1/organization-units 的响应体。
type IamOrgUnitListResponse struct {
	Data []OrgUnitItem `json:"data"`
}

// IamOrgCreateRequest 是 POST /api/v1/organization-units 的入参。
type IamOrgCreateRequest struct {
	TenantID string  `json:"tenantId" binding:"omitempty,max=64"`
	ParentID *string `json:"parentId" binding:"omitempty,max=64"`
	Name     string  `json:"name" binding:"required,max=120"`
	Code     *string `json:"code" binding:"omitempty,max=120"`
	Reason   *string `json:"reason" binding:"omitempty,max=500"`
}

// IamOrgUpdateRequest 是 PATCH /api/v1/organization-units/{id} 的入参：字段全部可选。
type IamOrgUpdateRequest struct {
	TenantID *string `json:"tenantId" binding:"omitempty,max=64"`
	Name     *string `json:"name" binding:"omitempty,max=120"`
	ParentID *string `json:"parentId" binding:"omitempty,max=64"`
	Status   *string `json:"status" binding:"omitempty,oneof=active disabled"`
	Reason   *string `json:"reason" binding:"omitempty,max=500"`
}

// ---- 角色与权限（TODO C2） ----

// RoleOverviewItem 是 GET /api/v1/roles 里 data 数组的元素。
type RoleOverviewItem struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Code            string `json:"code"`
	Description     string `json:"description"`
	Source          string `json:"source"`
	Status          string `json:"status"`
	IsProtected     bool   `json:"isProtected"`
	VersionNo       int64  `json:"versionNo"`
	MemberCount     int64  `json:"memberCount"`
	PermissionCount int64  `json:"permissionCount"`
	ModuleCount     int64  `json:"moduleCount"`
}

// RolePermissionItem 是 GET /api/v1/roles 里 permissions 数组的元素。
// grants / protectedScopes 的 key 是 roleId，value 是最高 scope 或 "none"。
type RolePermissionItem struct {
	Code              string            `json:"code"`
	Module            string            `json:"module"`
	Name              string            `json:"name"`
	RiskLevel         string            `json:"riskLevel"`
	ScopeModes        []string          `json:"scopeModes"`
	IntroducedVersion string            `json:"introducedVersion"`
	Grants            map[string]string `json:"grants"`
	ProtectedScopes   map[string]string `json:"protectedScopes"`
}

// IamRoleOverviewResponse 是 GET /api/v1/roles 的响应体。
type IamRoleOverviewResponse struct {
	Data        []RoleOverviewItem   `json:"data"`
	Permissions []RolePermissionItem `json:"permissions"`
}

// IamRoleCreateRequest 是 POST /api/v1/roles 的入参：name 必填，code 可选。
type IamRoleCreateRequest struct {
	Name        string  `json:"name" binding:"required,min=1,max=120"`
	Code        *string `json:"code" binding:"omitempty,max=80"`
	Description string  `json:"description" binding:"omitempty,max=500"`
	Reason      string  `json:"reason" binding:"omitempty,max=500"`
}

// IamRoleUpdateRequest 是 PATCH /api/v1/roles/{id} 的入参：字段全部可选。
type IamRoleUpdateRequest struct {
	Name        *string `json:"name" binding:"omitempty,min=1,max=120"`
	Description *string `json:"description" binding:"omitempty,max=500"`
	Status      *string `json:"status" binding:"omitempty,oneof=draft active"`
}

// IamRoleCloneRequest 是 POST /api/v1/roles/{id}/clone 的入参。
type IamRoleCloneRequest struct {
	Name string  `json:"name" binding:"omitempty,min=1,max=120"`
	Code *string `json:"code" binding:"omitempty,max=80"`
}

// IamRolePermissionEntry 是 PUT /api/v1/roles/{id}/permissions 里 bindings 数组的元素。
type IamRolePermissionEntry struct {
	PermissionCode string `json:"permissionCode" binding:"required,min=3,max=120"`
	ScopeMode      string `json:"scopeMode" binding:"required,oneof=self org_unit org_subtree tenant public_pool"`
}

// IamRolePermissionsRequest 是 PUT /api/v1/roles/{id}/permissions 的入参。
type IamRolePermissionsRequest struct {
	Bindings []IamRolePermissionEntry `json:"bindings" binding:"omitempty,max=200,dive"`
}

// IamMemberRolesRequest 是 PUT /api/v1/members/{id}/role-assignments 的入参。
type IamMemberRolesRequest struct {
	RoleIDs []string `json:"roleIds" binding:"required,min=1,max=20,dive,min=1,max=64"`
}

// ---- 临时授权与审计（TODO C3） ----

// TemporaryGrantCreateReq 对齐 Node POST /api/v1/members/:id/temporary-grants。
type TemporaryGrantCreateReq struct {
	TenantID       string `json:"tenantId"`
	PermissionCode string `json:"permissionCode" binding:"required,min=3,max=120"`
	ScopeMode      string `json:"scopeMode" binding:"required,oneof=self org_unit org_subtree tenant public_pool"`
	ValidUntil     string `json:"validUntil" binding:"required"`
	Reason         string `json:"reason" binding:"required,max=500"`
	TicketNo       string `json:"ticketNo" binding:"omitempty,max=120"`
}

// GrantRevokeReq 对齐 Node DELETE /api/v1/member-temporary-grants/:id。
type GrantRevokeReq struct {
	TenantID string `json:"tenantId"`
	Reason   string `json:"reason" binding:"omitempty,max=500"`
}

// GrantDTO 对齐 Node GET /api/v1/members 里的 temporaryGrants 元素。
type GrantDTO struct {
	ID             string `json:"id"`
	PermissionCode string `json:"permissionCode"`
	ScopeMode      string `json:"scopeMode"`
	ValidUntil     string `json:"validUntil"`
	Reason         string `json:"reason"`
	TicketNo       string `json:"ticketNo"`
	Status         string `json:"status"`
	GrantedBy      string `json:"grantedBy"`
	CreatedAt      string `json:"createdAt"`
}

// AuditEventDTO 对齐 Node GET /api/v1/access-audit-events 的 events 元素。
type AuditEventDTO struct {
	ID              string `json:"id"`
	ActorIdentityID string `json:"actorIdentityId"`
	TargetType      string `json:"targetType"`
	TargetID        string `json:"targetId"`
	ActionCode      string `json:"actionCode"`
	ImpactSummary   string `json:"impactSummary"`
	Reason          string `json:"reason"`
	TicketNo        string `json:"ticketNo"`
	ResultStatus    string `json:"resultStatus"`
	CreatedAt       string `json:"createdAt"`
}

// AuditListResp 对齐 Node GET /api/v1/access-audit-events 的 data。
type AuditListResp struct {
	TenantID string          `json:"tenantId"`
	Events   []AuditEventDTO `json:"events"`
}

// EvaluatePreviewReq 对齐 Node POST /api/v1/access/evaluate-preview。
type EvaluatePreviewReq struct {
	PermissionCode string `json:"permissionCode" binding:"required,min=3,max=120"`
	ObjectTenantID string `json:"objectTenantId" binding:"omitempty,max=64"`
	OwnerID        string `json:"ownerId" binding:"omitempty,max=64"`
	ScopeMode      string `json:"scopeMode" binding:"omitempty,oneof=self org_unit org_subtree tenant public_pool"`
}

// EvaluatePreviewResp 对齐 Node evaluate-preview 的 data。
type EvaluatePreviewResp struct {
	Allowed        bool     `json:"allowed"`
	PermissionCode string   `json:"permissionCode"`
	RequestedScope string   `json:"requestedScope"`
	MatchedScopes  []string `json:"matchedScopes"`
	TenantID       string   `json:"tenantId"`
	Reason         string   `json:"reason"`
}
