package model

import "time"

// Todo 映射 todos 表（迁移自 GoodJob，表名与列名沿用 Node 原库）。
//
// 与 Lead 一样只做读模型：列由 Node 侧建表 / ensureColumn 演进，这里不负责建表。
// 映射到 dto 时有几条必须与 Node 读库（loadTodos）对齐的约定：
//   - 有默认值的列（status/pin_state/sort_order/snooze_count）在 Node 读库时逐列兜底，
//     这里留零值，由 service 补；
//   - 字符串外键列（customer_id 等）空串在 Node 里是 undefined（该键不出现），
//   - 时间列（history_at / completed_at / cancelled_at）为空时不出现该键；
//   - impact_amount 为 NULL 时不出现该键。
type Todo struct {
	ID       string `gorm:"column:id;primaryKey" json:"id"`
	Title    string `gorm:"column:title" json:"title"`
	Type     string `gorm:"column:type" json:"type"`
	Priority string `gorm:"column:priority" json:"priority"`

	Status    string `gorm:"column:status" json:"status"`
	PinState  string `gorm:"column:pin_state" json:"pinState"`
	SortOrder int    `gorm:"column:sort_order" json:"sortOrder"`

	// Node 里的 due_at 是 varchar(100)，可能为空或自然语言文本（"明天" 之类），
	// 不是时间戳，所以保持字符串。created_at 默认 CURRENT_TIMESTAMP。
	DueAt   string `gorm:"column:due_at" json:"dueAt"`
	OwnerID string `gorm:"column:owner_id" json:"ownerId"`
	TeamID  string `gorm:"column:team_id" json:"teamId"`
	Related string `gorm:"column:related" json:"related"`
	Done    bool   `gorm:"column:done" json:"done"`

	// impact_amount 在 Node 里可空：NULL 时该键不出现，这里用指针。
	ImpactAmount *float64 `gorm:"column:impact_amount" json:"impactAmount,omitempty"`

	CreatedAt time.Time  `gorm:"column:created_at" json:"createdAt"`
	HistoryAt *time.Time `gorm:"column:history_at" json:"historyAt,omitempty"`

	// 关联外键：空串在 Node 里是 undefined（该键不出现），所以用 omitempty。
	CustomerID          string `gorm:"column:customer_id" json:"customerId,omitempty"`
	DealID              string `gorm:"column:deal_id" json:"dealId,omitempty"`
	ReminderRuleID      string `gorm:"column:reminder_rule_id" json:"reminderRuleId,omitempty"`
	TriggerKey          string `gorm:"column:trigger_key" json:"triggerKey,omitempty"`
	SnoozedFrom         string `gorm:"column:snoozed_from" json:"snoozedFrom,omitempty"`
	SnoozeReason        string `gorm:"column:snooze_reason" json:"snoozeReason,omitempty"`
	SnoozeCount         int    `gorm:"column:snooze_count" json:"snoozeCount"`
	SnoozedBy           string `gorm:"column:snoozed_by" json:"snoozedBy,omitempty"`
	CompletedBy         string `gorm:"column:completed_by" json:"completedBy,omitempty"`
	CompletionResult    string `gorm:"column:completion_result" json:"completionResult,omitempty"`
	LeadID              string `gorm:"column:lead_id" json:"leadId,omitempty"`
	ProspectCandidateID string `gorm:"column:prospect_candidate_id" json:"prospectCandidateId,omitempty"`
	TenantProspectID    string `gorm:"column:tenant_prospect_id" json:"tenantProspectId,omitempty"`
	OutreachChannel     string `gorm:"column:outreach_channel" json:"outreachChannel,omitempty"`
	TouchpointID        string `gorm:"column:touchpoint_id" json:"touchpointId,omitempty"`
	CancellationReason  string `gorm:"column:cancellation_reason" json:"cancellationReason,omitempty"`

	CompletedAt *time.Time `gorm:"column:completed_at" json:"completedAt,omitempty"`
	CancelledAt *time.Time `gorm:"column:cancelled_at" json:"cancelledAt,omitempty"`
}

// TableName 固定表名：Node 原库用的是复数 todos。
func (Todo) TableName() string { return "todos" }
