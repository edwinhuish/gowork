package dto

// TodoResponse 是待办列表里的一行，形状对齐 GoodJob 的 Todo（前端 models.ts 的 Todo）。
//
// Node 的 GET /api/todos 直接原样返回整条 Todo（loadTodos），不做字段裁剪、不补姓名。
// 序列化约定必须与 Node 一致：
//   - status / pinState / sortOrder / snoozeCount 恒有值（Node 读库逐列兜底）；
//   - 字符串外键（customerId 等）空串在 Node 里是 undefined，这里用 omitempty；
//   - historyAt / completedAt / cancelledAt 为空时不出现该键；
//   - impactAmount 为 NULL 时不出现该键；
//   - 必填字符串列（title/type/priority/related 等）空串照常输出。
type TodoResponse struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Type     string `json:"type"`
	Priority string `json:"priority"`

	Status    string `json:"status"`
	PinState  string `json:"pinState"`
	SortOrder int    `json:"sortOrder"`

	DueAt   string `json:"dueAt"`
	OwnerID string `json:"ownerId"`
	TeamID  string `json:"teamId"`
	Related string `json:"related"`
	Done    bool   `json:"done"`

	ImpactAmount *float64 `json:"impactAmount,omitempty"`

	CreatedAt string  `json:"createdAt"`
	HistoryAt *string `json:"historyAt,omitempty"`

	CustomerID          string `json:"customerId,omitempty"`
	DealID              string `json:"dealId,omitempty"`
	ReminderRuleID      string `json:"reminderRuleId,omitempty"`
	TriggerKey          string `json:"triggerKey,omitempty"`
	SnoozedFrom         string `json:"snoozedFrom,omitempty"`
	SnoozeReason        string `json:"snoozeReason,omitempty"`
	SnoozeCount         int    `json:"snoozeCount"`
	SnoozedBy           string `json:"snoozedBy,omitempty"`
	CompletedBy         string `json:"completedBy,omitempty"`
	CompletionResult    string `json:"completionResult,omitempty"`
	LeadID              string `json:"leadId,omitempty"`
	ProspectCandidateID string `json:"prospectCandidateId,omitempty"`
	TenantProspectID    string `json:"tenantProspectId,omitempty"`
	OutreachChannel     string `json:"outreachChannel,omitempty"`
	TouchpointID        string `json:"touchpointId,omitempty"`
	CancellationReason  string `json:"cancellationReason,omitempty"`

	CompletedAt *string `json:"completedAt,omitempty"`
	CancelledAt *string `json:"cancelledAt,omitempty"`
}

// TodoListResponse 是 GET /api/todos 的响应体：{todos: [...]}。
type TodoListResponse struct {
	Todos []TodoResponse `json:"todos"`
}
