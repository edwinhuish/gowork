package model

import "time"

// PlanTask 映射 plan_tasks 表（迁移自 GoodJob，表名与列名沿用 Node 原库）。
//
// 只做读模型：表结构由 Node 侧维护，这里不建表。
// 与 Node loadPlanTasks 对齐：
//   - phase/category/due_at/target/description 是 varchar/text 可空，Node 用 `|| ""` 或常量兜底；
//   - customer_id/lead_id/deal_id/rescheduled_from/reschedule_reason 是 DEFAULT ”；
//   - status/priority 有 NOT NULL 默认值；
//   - completed_at/cancelled_at/rescheduled_at 可空，Node 读出来是空串；
//   - created_at/updated_at 为 timestamp。
type PlanTask struct {
	ID          string  `gorm:"column:id;primaryKey" json:"id"`
	Title       string  `gorm:"column:title" json:"title"`
	Phase       *string `gorm:"column:phase" json:"phase"`
	Category    *string `gorm:"column:category" json:"category"`
	Priority    string  `gorm:"column:priority" json:"priority"`
	Status      string  `gorm:"column:status" json:"status"`
	DueAt       *string `gorm:"column:due_at" json:"dueAt"`
	Target      *string `gorm:"column:target" json:"target"`
	Description *string `gorm:"column:description" json:"description"`

	CustomerID string `gorm:"column:customer_id" json:"customerId"`
	LeadID     string `gorm:"column:lead_id" json:"leadId"`
	DealID     string `gorm:"column:deal_id" json:"dealId"`

	CompletionResult   *string `gorm:"column:completion_result" json:"completionResult"`
	CancellationReason *string `gorm:"column:cancellation_reason" json:"cancellationReason"`

	RescheduledFrom  string     `gorm:"column:rescheduled_from" json:"rescheduledFrom"`
	RescheduleReason string     `gorm:"column:reschedule_reason" json:"rescheduleReason"`
	CompletedAt      *time.Time `gorm:"column:completed_at" json:"completedAt"`
	CancelledAt      *time.Time `gorm:"column:cancelled_at" json:"cancelledAt"`
	RescheduledAt    *time.Time `gorm:"column:rescheduled_at" json:"rescheduledAt"`

	OwnerID   string     `gorm:"column:owner_id" json:"ownerId"`
	TeamID    string     `gorm:"column:team_id" json:"teamId"`
	CreatedAt *time.Time `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt *time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

// TableName 固定表名：Node 原库用的是 plan_tasks。
func (PlanTask) TableName() string { return "plan_tasks" }
