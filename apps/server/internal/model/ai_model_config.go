package model

import "time"

// AiModelConfig 映射 ai_model_configs 表（沿用 Node 原库，本服务只读）。
//
// 布尔列在既有库里是 NULL 可空（建表默认值只是 DDL 缺省，历史行可能为 NULL），
// 所以一律用指针承接，由 service 复刻 Node 的 NULL → 默认值语义：
// useLeadFinder/useWebsiteParse/useScoring/useEmailDraft 的 NULL 视为 true，
// useExam 的 NULL 视为 false（Node 用 Boolean(row.use_exam)）。
type AiModelConfig struct {
	ID                     string     `gorm:"column:id;primaryKey" json:"id"`
	Provider               string     `gorm:"column:provider" json:"provider"`
	Protocol               *string    `gorm:"column:protocol" json:"protocol"`
	Name                   string     `gorm:"column:name" json:"name"`
	BaseURL                string     `gorm:"column:base_url" json:"baseUrl"`
	Model                  string     `gorm:"column:model" json:"model"`
	APIKey                 *string    `gorm:"column:api_key" json:"-"`
	Enabled                *bool      `gorm:"column:enabled" json:"enabled"`
	Temperature            *float64   `gorm:"column:temperature" json:"temperature"`
	UseLeadFinder          *bool      `gorm:"column:use_lead_finder" json:"useLeadFinder"`
	UseWebsiteParse        *bool      `gorm:"column:use_website_parse" json:"useWebsiteParse"`
	UseScoring             *bool      `gorm:"column:use_scoring" json:"useScoring"`
	UseEmailDraft          *bool      `gorm:"column:use_email_draft" json:"useEmailDraft"`
	UseExam                *bool      `gorm:"column:use_exam" json:"useExam"`
	LastTestAt             *time.Time `gorm:"column:last_test_at" json:"lastTestAt"`
	LastTestStatus         *string    `gorm:"column:last_test_status" json:"lastTestStatus"`
	LastTestMessage        *string    `gorm:"column:last_test_message" json:"lastTestMessage"`
	WebSearchStatus        *string    `gorm:"column:web_search_status" json:"webSearchStatus"`
	WebSearchTestAt        *time.Time `gorm:"column:web_search_test_at" json:"webSearchTestAt"`
	WebSearchTestMessage   *string    `gorm:"column:web_search_test_message" json:"webSearchTestMessage"`
	WebSearchCitationCount *int       `gorm:"column:web_search_citation_count" json:"webSearchCitationCount"`
	OwnerID                string     `gorm:"column:owner_id" json:"ownerId"`
	TeamID                 string     `gorm:"column:team_id" json:"teamId"`
	UpdatedAt              *time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

// TableName 固定表名。
func (AiModelConfig) TableName() string { return "ai_model_configs" }
