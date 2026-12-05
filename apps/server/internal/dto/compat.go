package dto

// 本文件是「兼容层」的响应形状：前端 refreshAll 一次性并行拉取的 30 余个端点。
// 阶段三只要求这些端点返回 200 且形状被前端接受（多数为空集合），
// 页面里更细的交互后续按需补充。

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
	IamSourcePlatform            = "platform"
	IamSourceIam                 = "iam"
	IamSourceLegacyCompatibility = "legacy_compatibility"
)

// IamCapabilitySnapshot 对应前端 models.ts 的 IamCapabilitySnapshot。
// 前端据此决定能力分支；source === "platform" 时会走平台运营分支（refreshPlatformOperations），
// 其余走租户分支（refreshAll 的并行集合）。
type IamCapabilitySnapshot struct {
	SchemaVersion int                 `json:"schemaVersion"`
	TenantID      string              `json:"tenantId"`
	MembershipID  string              `json:"membershipId"`
	Revision      int                 `json:"revision"`
	Source        string              `json:"source"`
	Permissions   map[string][]string `json:"permissions"`
	RoleNames     []string            `json:"roleNames"`
	GeneratedAt   string              `json:"generatedAt"`
}

// IamCapabilitiesResult 是 GET /api/iam/capabilities 的响应体：{snapshot}。
type IamCapabilitiesResult struct {
	Snapshot *IamCapabilitySnapshot `json:"snapshot"`
}
