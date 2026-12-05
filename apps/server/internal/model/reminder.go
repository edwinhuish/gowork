package model

import "time"

// Reminder 映射 reminders 表（迁移自 GoodJob，表名与列名沿用 Node 原库）。
//
// 只做读模型：表结构由 Node 侧维护，这里不建表。
// 与 Node loadReminders（packages/backend/src/mysql-store.ts）对齐：
//   - rule_text 对外叫 rule，due_at 对外叫 dueAt；
//   - enabled 为空视为启用；days_count 为空表示不限天数；
//   - target_customer_ids_json / last_skip_reasons 是 JSON 文本列，Node 侧原样解析；
//   - generated_count / last_*_count 以 0 兜底；其余字符串可空列用 `||` 兜底。
type Reminder struct {
	ID       string  `gorm:"column:id;primaryKey" json:"id"`
	Title    string  `gorm:"column:title" json:"title"`
	RuleText *string `gorm:"column:rule_text" json:"rule"`
	DueAt    *string `gorm:"column:due_at" json:"dueAt"`

	OwnerID string `gorm:"column:owner_id" json:"ownerId"`
	TeamID  string `gorm:"column:team_id" json:"teamId"`

	Enabled      *int    `gorm:"column:enabled" json:"enabled"`
	RuleType     *string `gorm:"column:rule_type" json:"ruleType"`
	TargetStage  *string `gorm:"column:target_stage" json:"targetStage"`
	DaysCount    *int    `gorm:"column:days_count" json:"days"`
	TimeUnit     *string `gorm:"column:time_unit" json:"timeUnit"`
	GenerateTodo *int    `gorm:"column:generate_todo" json:"generateTodo"`
	Priority     *string `gorm:"column:priority" json:"priority"`

	TargetCustomerIDsJSON *string `gorm:"column:target_customer_ids_json" json:"targetCustomerIdsJson"`
	TargetOwnerID         *string `gorm:"column:target_owner_id" json:"targetOwnerId"`

	GeneratedCount   int        `gorm:"column:generated_count" json:"generatedCount"`
	LastRunBy        *string    `gorm:"column:last_run_by" json:"lastRunBy"`
	LastRunAt        *time.Time `gorm:"column:last_run_at" json:"lastRunAt"`
	LastMatchedCount int        `gorm:"column:last_matched_count" json:"lastMatchedCount"`
	LastCreatedCount int        `gorm:"column:last_created_count" json:"lastCreatedCount"`
	LastSkippedCount int        `gorm:"column:last_skipped_count" json:"lastSkippedCount"`
	LastFailedCount  int        `gorm:"column:last_failed_count" json:"lastFailedCount"`
	LastError        *string    `gorm:"column:last_error" json:"lastError"`
	LastSkipReasons  *string    `gorm:"column:last_skip_reasons" json:"lastSkipReasons"`
}

// TableName 固定表名。
func (Reminder) TableName() string { return "reminders" }
