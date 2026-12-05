package model

import "time"

// Memo 映射 memos 表（迁移自 GoodJob，表名与列名沿用 Node 原库）。
//
// 只做读模型：表结构由 Node 侧维护，这里不建表。
// 映射到 dto 时与 Node loadMemos 对齐的约定：
//   - content/category/tags/customer_id/deal_id 在库里可空，Node 用 `|| ""` 兜底，
//     所以 Go 侧存 *string 或 string 后统一在这里转成空串（见 service）；
//   - pinned/archived 是 tinyint(1)，可空，Node 用 Boolean() 转；
//   - deleted_at 可空；Node 读出来是空串（不是 undefined），所以恒有该键。
type Memo struct {
	ID       string  `gorm:"column:id;primaryKey" json:"id"`
	Title    string  `gorm:"column:title" json:"title"`
	Content  *string `gorm:"column:content" json:"content"`
	Category *string `gorm:"column:category" json:"category"`
	Tags     *string `gorm:"column:tags" json:"tags"`

	CustomerID string `gorm:"column:customer_id" json:"customerId"`
	DealID     string `gorm:"column:deal_id" json:"dealId"`
	OwnerID    string `gorm:"column:owner_id" json:"ownerId"`
	TeamID     string `gorm:"column:team_id" json:"teamId"`

	// tinyint(1) 可空：用 *int 区分 NULL 与 0，Node Boolean(NULL)=false。
	Pinned   *int `gorm:"column:pinned" json:"pinned"`
	Archived *int `gorm:"column:archived" json:"archived"`

	DeletedAt *time.Time `gorm:"column:deleted_at" json:"deletedAt"`
	UpdatedAt *time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

// TableName 固定表名：Node 原库用的是复数 memos。
func (Memo) TableName() string { return "memos" }

// IsDeleted 是否在回收站里（deleted_at 非空）。
func (m *Memo) IsDeleted() bool { return m.DeletedAt != nil }
