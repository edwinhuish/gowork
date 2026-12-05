package model

import "time"

// LeadActivity 映射 lead_activities 表（线索跟进/系统留痕）。
//
// 迁移自 GoodJob，列名与 Node 建表（mysql-store.ts:2850-2858）一致：
// id、lead_id、type、content、operator_id、next_follow_at、created_at。
// created_at 由数据库默认值填充。
type LeadActivity struct {
	ID           string    `gorm:"column:id;primaryKey" json:"id"`
	LeadID       string    `gorm:"column:lead_id" json:"leadId"`
	Type         string    `gorm:"column:type" json:"type"`
	Content      string    `gorm:"column:content" json:"content"`
	OperatorID   string    `gorm:"column:operator_id" json:"operatorId"`
	NextFollowAt string    `gorm:"column:next_follow_at" json:"nextFollowAt"`
	CreatedAt    time.Time `gorm:"column:created_at" json:"createdAt"`
}

// TableName 固定表名。
func (LeadActivity) TableName() string { return "lead_activities" }

// LeadSourceEvent 映射 lead_source_events 表（线索来源事件）。
//
// 迁移自 GoodJob，列名与 Node 建表（mysql-store.ts:2860-2875）一致。
// 库里有 (owner_id, channel, external_id) 唯一键：线索来源查重用
// 「同一操作人 + 同一渠道 + 同一外部 ID」命中即视为重复。
type LeadSourceEvent struct {
	ID         string    `gorm:"column:id;primaryKey" json:"id"`
	LeadID     string    `gorm:"column:lead_id" json:"leadId"`
	SourceType string    `gorm:"column:source_type" json:"sourceType"`
	Channel    string    `gorm:"column:channel" json:"channel"`
	Campaign   string    `gorm:"column:campaign" json:"campaign"`
	ExternalID string    `gorm:"column:external_id" json:"externalId"`
	SourceURL  string    `gorm:"column:source_url" json:"sourceUrl"`
	OccurredAt time.Time `gorm:"column:occurred_at" json:"occurredAt"`
	ReceivedAt time.Time `gorm:"column:received_at" json:"receivedAt"`
	// Node 的 rawPayload 是 JSON.stringify 后的字符串。
	RawPayload string `gorm:"column:raw_payload" json:"rawPayload"`
	OwnerID    string `gorm:"column:owner_id" json:"ownerId"`
	TeamID     string `gorm:"column:team_id" json:"teamId"`
}

// TableName 固定表名。
func (LeadSourceEvent) TableName() string { return "lead_source_events" }
