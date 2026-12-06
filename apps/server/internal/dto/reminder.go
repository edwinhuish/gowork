package dto

// ReminderResponse 是提醒列表里的一行，形状对齐 GoodJob 的 Reminder（前端 models.ts 的 Reminder）。
//
// 序列化口径对齐 Node loadReminders（packages/backend/src/mysql-store.ts）：
//   - 用 `||` 兜底的字段恒有键、空值为 ""；整行 `channel` 恒为 "站内"，`dueAt` 透传库值；
//   - 用 `|| undefined` 的字段（ruleType/targetStage/days/timeUnit/targetOwnerId/lastRunBy/
//     lastRunAt/lastError）为可选，空值**省略该键**（omitempty）；
//   - 计数类恒有键，库中 NULL 按 0；
//   - `enabled`/`generateTodo` 恒为布尔；`timeUnit` 空/非法回 "day"、`priority` 空回 "normal"。
type ReminderResponse struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Rule    string `json:"rule"`
	DueAt   string `json:"dueAt"`
	Channel string `json:"channel"`
	Status  string `json:"status"`

	OwnerID string `json:"ownerId"`
	TeamID  string `json:"teamId"`

	RuleType    string `json:"ruleType,omitempty"`
	TargetStage string `json:"targetStage,omitempty"`
	Days        *int   `json:"days,omitempty"`
	TimeUnit    string `json:"timeUnit"`

	TargetCustomerIDs []string `json:"targetCustomerIds"`

	GenerateTodo bool   `json:"generateTodo"`
	Priority     string `json:"priority"`
	Enabled      bool   `json:"enabled"`

	GeneratedCount   int    `json:"generatedCount"`
	TargetOwnerID    string `json:"targetOwnerId,omitempty"`
	LastRunBy        string `json:"lastRunBy,omitempty"`
	LastRunAt        string `json:"lastRunAt,omitempty"`
	LastMatchedCount int    `json:"lastMatchedCount"`
	LastCreatedCount int    `json:"lastCreatedCount"`
	LastSkippedCount int    `json:"lastSkippedCount"`
	LastFailedCount  int    `json:"lastFailedCount"`
	LastError        string `json:"lastError,omitempty"`
	LastSkipReasons  []any  `json:"lastSkipReasons"`
}

// ReminderListResponse 是 GET /api/reminders 的响应体：{reminders: [...]}。
type ReminderListResponse struct {
	Reminders []ReminderResponse `json:"reminders"`
}

// ReminderCreateRequest 是 POST /api/reminders 的请求体。
//
// 对齐 Node routes/workspace.ts:1620-1668 的 zod schema：
//   - dueAt 默认 "今天 17:00"，ruleType 默认 quote_no_reply，targetStage 默认 "已报价"，
//     days 默认 3（0-365）、timeUnit 默认 day、generateTodo 默认 false（契约默认不生成）、
//     priority 默认 medium、enabled 默认 true、targetCustomerIds 默认 []；
//   - title / rule / targetOwnerId 可选。
type ReminderCreateRequest struct {
	Title             *string  `json:"title"`
	Rule              *string  `json:"rule"`
	DueAt             *string  `json:"dueAt"`
	RuleType          *string  `json:"ruleType"`
	TargetStage       *string  `json:"targetStage"`
	Days              *int     `json:"days"`
	TimeUnit          *string  `json:"timeUnit"`
	TargetCustomerIDs []string `json:"targetCustomerIds"`
	GenerateTodo      *bool    `json:"generateTodo"`
	Priority          *string  `json:"priority"`
	Enabled           *bool    `json:"enabled"`
	TargetOwnerID     *string  `json:"targetOwnerId"`
}

// ReminderUpdateRequest 是 PATCH /api/reminders/{id} 的请求体：全部字段可选。
type ReminderUpdateRequest struct {
	Title             *string   `json:"title"`
	Rule              *string   `json:"rule"`
	DueAt             *string   `json:"dueAt"`
	RuleType          *string   `json:"ruleType"`
	TargetStage       *string   `json:"targetStage"`
	Days              *int      `json:"days"`
	TimeUnit          *string   `json:"timeUnit"`
	TargetCustomerIDs *[]string `json:"targetCustomerIds"`
	GenerateTodo      *bool     `json:"generateTodo"`
	Priority          *string   `json:"priority"`
	Enabled           *bool     `json:"enabled"`
	TargetOwnerID     *string   `json:"targetOwnerId"`
}

// ReminderToggleRequest 是 POST /api/reminders/{id}/toggle 的请求体（Node 不读 body，仅占位）。
type ReminderToggleRequest struct{}

// ReminderPreviewResponse 是 GET /api/reminders/{id}/preview 的响应体。
//
// 对齐 Node（routes/workspace.ts:1714-1717）：matchedCount / creatableCount / skippedCount
// 加 preview 前 5 条（customerId/company/dealId/dealTitle/dueAt）。
type ReminderPreviewResponse struct {
	MatchedCount   int                  `json:"matchedCount"`
	CreatableCount int                  `json:"creatableCount"`
	SkippedCount   int                  `json:"skippedCount"`
	Preview        []ReminderPreviewRow `json:"preview"`
}

// ReminderPreviewRow 是预检列表的一行。
type ReminderPreviewRow struct {
	CustomerID string `json:"customerId"`
	Customer   string `json:"customer"`
	DealID     string `json:"dealId"`
	Deal       string `json:"deal"`
	DueAt      string `json:"dueAt"`
}

// ReminderRunResponse 是 POST /api/reminders/{id}/run 的响应体。
//
// 对齐 Node（routes/workspace.ts:1736-1743）：reminder + 四个计数 + 本次新建的待办。
type ReminderRunResponse struct {
	Reminder     ReminderResponse `json:"reminder"`
	CreatedCount int              `json:"createdCount"`
	MatchedCount int              `json:"matchedCount"`
	SkippedCount int              `json:"skippedCount"`
	FailedCount  int              `json:"failedCount"`
	Todos        []TodoResponse   `json:"todos"`
}
