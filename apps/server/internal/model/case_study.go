package model

import "time"

// CaseStudy 映射 case_studies 表（迁移自 GoodJob）。
//
// 只做读模型：表由 Node 侧维护。
// 除 title/owner_id/team_id 外全部可空，Node loadCaseStudies 不做 `|| ""` 兜底，
// 因此统一用 *string，NULL 输出为 null。注意 result 列名是 result_text。
type CaseStudy struct {
	ID       string  `gorm:"column:id;primaryKey" json:"id"`
	Title    string  `gorm:"column:title" json:"title"`
	Customer *string `gorm:"column:customer" json:"customer"`
	Country  *string `gorm:"column:country" json:"country"`
	Product  *string `gorm:"column:product" json:"product"`
	Industry *string `gorm:"column:industry" json:"industry"`

	Result         *string `gorm:"column:result_text" json:"result"`
	Story          *string `gorm:"column:story" json:"story"`
	ReusablePoints *string `gorm:"column:reusable_points" json:"reusablePoints"`
	Status         *string `gorm:"column:status" json:"status"`

	OwnerID string `gorm:"column:owner_id" json:"ownerId"`
	TeamID  string `gorm:"column:team_id" json:"teamId"`

	UpdatedAt *time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

// TableName 固定表名。
func (CaseStudy) TableName() string { return "case_studies" }
