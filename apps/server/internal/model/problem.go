package model

import "time"

// Problem 映射 problems 表（迁移自 GoodJob），只做读模型：表由 Node 侧维护。
//
// 可空列用 *string：Node loadProblems 对 category/severity/status/root_cause/solution/
// next_action/due_at 不做 `|| ""` 兜底，NULL 原样输出为 null。
// resolved_at 是 DATETIME NULL，loadProblems 给 `|| ""`，NULL 输出空串。
type Problem struct {
	ID       string  `gorm:"column:id;primaryKey" json:"id"`
	Title    string  `gorm:"column:title" json:"title"`
	Category *string `gorm:"column:category" json:"category"`
	Severity *string `gorm:"column:severity" json:"severity"`
	Status   *string `gorm:"column:status" json:"status"`

	OwnerID string `gorm:"column:owner_id" json:"ownerId"`
	TeamID  string `gorm:"column:team_id" json:"teamId"`

	RelatedCustomer *string `gorm:"column:related_customer" json:"relatedCustomer"`
	RootCause       *string `gorm:"column:root_cause" json:"rootCause"`
	Solution        *string `gorm:"column:solution" json:"solution"`
	NextAction      *string `gorm:"column:next_action" json:"nextAction"`

	// DueAt 在库里是 VARCHAR(100)：允许自然语言文本，不是时间列。
	DueAt *string `gorm:"column:due_at" json:"dueAt"`

	ResolvedAt *time.Time `gorm:"column:resolved_at" json:"resolvedAt"`
	CreatedAt  *time.Time `gorm:"column:created_at" json:"createdAt"`
}

// TableName 固定表名。
func (Problem) TableName() string { return "problems" }
