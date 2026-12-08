package dto

// IAM 能力快照的响应形状：GET /api/iam/capabilities 返回 {snapshot}，
// 与前端 models.ts 的 IamCapabilitySnapshot 对齐。source 三态（platform / iam /
// legacy_compatibility）是对齐 Node 的设计行为，不是兼容层残留；scope 常量与
// 平台权限码表供 service/iam_snapshot.go 构建快照使用。

// ---------------------------------------------------------------------------
// IAM 能力快照
// ---------------------------------------------------------------------------

// IamScopeMode 是权限作用域（与前端 models.ts 的 scope 联合类型一致）。
const (
	IamScopeSelf       = "self"
	IamScopeOrgUnit    = "org_unit"
	IamScopeOrgSubtree = "org_subtree"
	IamScopeTenant     = "tenant"
	IamScopePublicPool = "public_pool"
)

// IAM 来源标识，与前端 IamCapabilitySnapshot.source 对齐。
const (
	IamSourcePlatform = "platform"
	IamSourceIam      = "iam"
	// IamSourceLegacyCompatibility 是旧角色推导分支的来源标识。
	IamSourceLegacyCompatibility = "legacy_compatibility"
)

// IamPlatformPermissionCodes 对齐 Node iam-foundation.ts 的 PLATFORM_PERMISSION_CODES：
// buildLegacyCapabilitySnapshot 平台分支给全部平台权限 tenant 范围。
var IamPlatformPermissionCodes = []string{
	"platform.dashboard.read", "platform.tenant.metadata.read", "platform.tenant.create",
	"platform.tenant.admin.bootstrap",
	"platform.tenant.suspend", "platform.tenant.restore", "platform.tenant.plan.manage",
	"platform.operator.read", "platform.operator.manage", "platform.role.manage",
	"platform.support.request.create", "platform.support.request.approve",
	"platform.support.session.start", "platform.support.session.terminate",
	"platform.health.read", "platform.job.read", "platform.job.execute",
	"platform.release.manage", "platform.integration.connector.review",
	"platform.audit.read", "platform.audit.export",
}

// IamCapabilitySnapshot 对应前端 models.ts 的 IamCapabilitySnapshot。
// 前端据此决定能力分支；source === "platform" 时会走平台运营分支（refreshPlatformOperations），
// 其余走租户分支（refreshAll 的并行集合）。schemaVersion / revision 是字符串，
// 与 Node 正本一致（"iam-foundation-v1"、"平台:authVersion"、"tenant:member" 形态）。
type IamCapabilitySnapshot struct {
	SchemaVersion string              `json:"schemaVersion"`
	TenantID      string              `json:"tenantId"`
	MembershipID  string              `json:"membershipId"`
	Revision      string              `json:"revision"`
	Source        string              `json:"source"`
	Permissions   map[string][]string `json:"permissions"`
	RoleNames     []string            `json:"roleNames"`
	GeneratedAt   string              `json:"generatedAt"`
}

// IamCapabilitiesResult 是 GET /api/iam/capabilities 的响应体：{snapshot}。
type IamCapabilitiesResult struct {
	Snapshot *IamCapabilitySnapshot `json:"snapshot"`
}
