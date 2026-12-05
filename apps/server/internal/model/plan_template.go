package model

import "time"

// PlanTemplate 映射 plan_templates 表（GoodJob 原始表名与列名，注意 section 列名为 section_name、
// output 列名为 output_text）。
//
// 只做读模型：表由 Node 侧维护。列表顺序以 sort_order 为主键外的第一排序字段，
// 最终排序在 service 的 sortPlanTemplates 中给出（与 Node 一致）。
type PlanTemplate struct {
	ID          string     `gorm:"column:id;primaryKey" json:"id"`
	Section     string     `gorm:"column:section_name" json:"section"`
	Title       string     `gorm:"column:title" json:"title"`
	Summary     *string    `gorm:"column:summary" json:"summary"`
	Output      *string    `gorm:"column:output_text" json:"output"`
	Badge       *string    `gorm:"column:badge" json:"badge"`
	BadgeTone   *string    `gorm:"column:badge_tone" json:"badgeTone"`
	Phase       *string    `gorm:"column:phase" json:"phase"`
	Category    *string    `gorm:"column:category" json:"category"`
	Priority    string     `gorm:"column:priority" json:"priority"`
	Target      *string    `gorm:"column:target" json:"target"`
	Description *string    `gorm:"column:description" json:"description"`
	SortOrder   int        `gorm:"column:sort_order" json:"sortOrder"`
	OwnerID     string     `gorm:"column:owner_id" json:"ownerId"`
	TeamID      string     `gorm:"column:team_id" json:"teamId"`
	UpdatedAt   *time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

// TableName 固定表名。
func (PlanTemplate) TableName() string { return "plan_templates" }
