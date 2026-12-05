package model

import "time"

// Competitor 映射 competitors 表（迁移自 GoodJob）。
//
// 只做读模型：表由 Node 侧维护。
// 除 company/owner_id/team_id 外全部可空，且 Node loadCompetitors 不做 `|| ""` 兜底，
// 因此统一用 *string，NULL 输出为 null。
type Competitor struct {
	ID      string  `gorm:"column:id;primaryKey" json:"id"`
	Company string  `gorm:"column:company" json:"company"`
	Country *string `gorm:"column:country" json:"country"`
	Segment *string `gorm:"column:segment" json:"segment"`

	ThreatLevel *string `gorm:"column:threat_level" json:"threatLevel"`
	Website     *string `gorm:"column:website" json:"website"`

	Strengths  *string `gorm:"column:strengths" json:"strengths"`
	Weaknesses *string `gorm:"column:weaknesses" json:"weaknesses"`

	CompetingProducts *string `gorm:"column:competing_products" json:"competingProducts"`
	OurStrategy       *string `gorm:"column:our_strategy" json:"ourStrategy"`

	OwnerID string `gorm:"column:owner_id" json:"ownerId"`
	TeamID  string `gorm:"column:team_id" json:"teamId"`

	UpdatedAt *time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

// TableName 固定表名。
func (Competitor) TableName() string { return "competitors" }
