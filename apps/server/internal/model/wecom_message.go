package model

import "time"

// WecomMessage 映射 wecom_messages 表（沿用 Node 原库，本服务只读）。
//
// 仪表盘只用 status=="pending" 计未归档数，并按 owner/team 做可见性过滤。
type WecomMessage struct {
	ID         string    `gorm:"column:id;primaryKey" json:"id"`
	CustomerID *string   `gorm:"column:customer_id" json:"customerId"`
	Summary    *string   `gorm:"column:summary" json:"summary"`
	OwnerID    string    `gorm:"column:owner_id" json:"ownerId"`
	TeamID     string    `gorm:"column:team_id" json:"teamId"`
	Status     *string   `gorm:"column:status" json:"status"`
	CreatedAt  time.Time `gorm:"column:created_at" json:"createdAt"`
}

// TableName 固定表名。
func (WecomMessage) TableName() string { return "wecom_messages" }
