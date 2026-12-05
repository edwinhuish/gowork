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
