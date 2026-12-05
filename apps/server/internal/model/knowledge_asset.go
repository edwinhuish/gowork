package model

import "time"

// KnowledgeAsset 映射 knowledge_assets 表（沿用 Node 原库，本服务只读）。
//
// 仪表盘只用到 status（区分 published）与 owner/team（可见性），其余列保留映射，
// 供后续知识库端点接入时复用同一模型，避免再写一份。
type KnowledgeAsset struct {
	ID       string  `gorm:"column:id;primaryKey" json:"id"`
	Title    string  `gorm:"column:title" json:"title"`
	Category *string `gorm:"column:category" json:"category"`
	Status   *string `gorm:"column:status" json:"status"`

	OwnerID string  `gorm:"column:owner_id" json:"ownerId"`
	TeamID  *string `gorm:"column:team_id" json:"teamId"`

	Version        *string `gorm:"column:version" json:"version"`
	SourceType     *string `gorm:"column:source_type" json:"sourceType"`
	SourceURL      *string `gorm:"column:source_url" json:"sourceUrl"`
	ShareCode      *string `gorm:"column:share_code" json:"shareCode"`
	FileType       *string `gorm:"column:file_type" json:"fileType"`
	Description    *string `gorm:"column:description" json:"description"`
	TagsJSON       *string `gorm:"column:tags_json" json:"tagsJson"`
	AccessCount    *int    `gorm:"column:access_count" json:"accessCount"`
	Verified       *int    `gorm:"column:verified" json:"verified"`
	ArchivedReason *string `gorm:"column:archived_reason" json:"archivedReason"`

	LastAccessedAt *time.Time `gorm:"column:last_accessed_at" json:"lastAccessedAt"`
	UpdatedAt      time.Time  `gorm:"column:updated_at" json:"updatedAt"`
	CreatedAt      time.Time  `gorm:"column:created_at" json:"createdAt"`
}

// TableName 固定表名。
func (KnowledgeAsset) TableName() string { return "knowledge_assets" }
