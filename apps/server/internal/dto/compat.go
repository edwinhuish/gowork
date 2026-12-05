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

// ---------------------------------------------------------------------------
// 仪表盘摘要（GET /api/dashboard/summary）
// ---------------------------------------------------------------------------

// DashboardSummary 对应前端 models.ts 的 DashboardSummary。字段全部给默认零值，
// 前端会在无数据时显示空面板，不会因缺字段报错。
type DashboardSummary struct {
	Period              string                   `json:"period"`
	From                string                   `json:"from"`
	To                  string                   `json:"to"`
	ScopedOwner         string                   `json:"scopedOwner"`
	TotalCustomers      int                      `json:"totalCustomers"`
	NewCustomers        int                      `json:"newCustomers"`
	ActiveLeads         int                      `json:"activeLeads"`
	NewLeads            int                      `json:"newLeads"`
	OpenDeals           int                      `json:"openDeals"`
	WonDeals            int                      `json:"wonDeals"`
	WonAmount           float64                  `json:"wonAmount"`
	PipelineAmount      float64                  `json:"pipelineAmount"`
	ConversionRate      float64                  `json:"conversionRate"`
	PendingReminders    int                      `json:"pendingReminders"`
	OverdueReminders    int                      `json:"overdueReminders"`
	OpenTodos           int                      `json:"openTodos"`
	OverdueTodos        int                      `json:"overdueTodos"`
	MyTodos             int                      `json:"myTodos"`
	UnassignedLeads     int                      `json:"unassignedLeads"`
	PublicPoolCustomers int                      `json:"publicPoolCustomers"`
	NewMemos            int                      `json:"newMemos"`
	OpenProblems        int                      `json:"openProblems"`
	StageBreakdown      []DashboardStageCount    `json:"stageBreakdown"`
	SourceBreakdown     []DashboardSourceCount   `json:"sourceBreakdown"`
	OwnerBreakdown      []DashboardOwnerCount    `json:"ownerBreakdown"`
	Trend               []DashboardTrendPoint    `json:"trend"`
	RecentActivities    []DashboardActivityEntry `json:"recentActivities"`
	UpcomingTasks       []DashboardUpcomingTask  `json:"upcomingTasks"`
	Leaderboard         []DashboardLeaderRow     `json:"leaderboard"`
}

// DashboardStageCount 是成交漏斗里某一阶段的数量与金额。
type DashboardStageCount struct {
	Stage  string  `json:"stage"`
	Label  string  `json:"label"`
	Count  int     `json:"count"`
	Amount float64 `json:"amount"`
}

// DashboardSourceCount 是线索来源分布的一项。
type DashboardSourceCount struct {
	Source string `json:"source"`
	Count  int    `json:"count"`
}

// DashboardOwnerCount 是负责人维度分布的一项。
type DashboardOwnerCount struct {
	OwnerID   string  `json:"ownerId"`
	OwnerName string  `json:"ownerName"`
	Count     int     `json:"count"`
	Amount    float64 `json:"amount"`
}

// DashboardTrendPoint 是趋势折线的一个数据点（按日）。
type DashboardTrendPoint struct {
	Date         string  `json:"date"`
	NewLeads     int     `json:"newLeads"`
	WonDeals     int     `json:"wonDeals"`
	WonAmount    float64 `json:"wonAmount"`
	NewCustomers int     `json:"newCustomers"`
}

// DashboardActivityEntry 是「最近活动」的一条。
type DashboardActivityEntry struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	Detail    string `json:"detail"`
	OwnerName string `json:"ownerName"`
	CreatedAt string `json:"createdAt"`
}

// DashboardUpcomingTask 是「待办提醒」面板的一条。
type DashboardUpcomingTask struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	DueAt     string `json:"dueAt"`
	OwnerName string `json:"ownerName"`
}

// DashboardLeaderRow 是排行榜的一行。
type DashboardLeaderRow struct {
	OwnerID   string  `json:"ownerId"`
	OwnerName string  `json:"ownerName"`
	WonDeals  int     `json:"wonDeals"`
	WonAmount float64 `json:"wonAmount"`
}
