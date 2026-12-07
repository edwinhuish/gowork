package model

import "time"

// StoredFile 映射 files 表（文件中心，TODO D3）。
//
// 与 Node 原库 files 表的取舍见 docs/contracts/api.md 8d 节的差异声明：
// 只保留分块上传 / 下载必需的列，tenant / visibility / 版本组 / 派生件 /
// 回收站 / 合规锁定等 M3-M4 列不建（对应能力未移植，不发明半截列）。
type StoredFile struct {
	ID           string `gorm:"column:id;primaryKey" json:"id"`
	StorageKey   string `gorm:"column:storage_key" json:"storageKey"`
	SHA256       string `gorm:"column:sha256" json:"sha256"`
	Size         int64  `gorm:"column:size" json:"size"`
	Mime         string `gorm:"column:mime" json:"mime"`
	OriginalName string `gorm:"column:original_name" json:"originalName"`
	// ClientToken 是客户端幂等键；可为空（空 = 不做幂等）。唯一性由查询判定而
	// 不是唯一索引：多条空 token 是合法的，唯一索引会把它们误判成重复。
	ClientToken  string    `gorm:"column:client_token;index" json:"clientToken"`
	OwnerID      string    `gorm:"column:owner_id" json:"ownerId"`
	TeamID       string    `gorm:"column:team_id" json:"teamId"`
	QuotaOwnerID string    `gorm:"column:quota_owner_id" json:"quotaOwnerId"`
	CreatedBy    string    `gorm:"column:created_by" json:"createdBy"`
	Status       string    `gorm:"column:status" json:"status"` // active | recycled（本版只有 active）
	CreatedAt    time.Time `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt    time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

// TableName 固定表名：对齐 Node 原库 files。
func (StoredFile) TableName() string { return "files" }

// UploadSession 映射 upload_sessions 表（分块上传会话，TODO D3）。
//
// received_json 是已到分片序号的 JSON 数组（Node 同名列，排序去重后落库），
// 不为每个分片建一行：会话粒度的单行读改写足够，也和 Node 的续传语义一致。
type UploadSession struct {
	ID           string    `gorm:"column:id;primaryKey" json:"id"`
	ClientToken  string    `gorm:"column:client_token;index" json:"clientToken"`
	OwnerID      string    `gorm:"column:owner_id" json:"ownerId"`
	TeamID       string    `gorm:"column:team_id" json:"teamId"`
	OriginalName string    `gorm:"column:original_name" json:"originalName"`
	Size         int64     `gorm:"column:size" json:"size"`
	ChunkSize    int64     `gorm:"column:chunk_size" json:"chunkSize"`
	TotalChunks  int       `gorm:"column:total_chunks" json:"totalChunks"`
	ReceivedJSON string    `gorm:"column:received_json" json:"receivedJSON"`
	Status       string    `gorm:"column:status" json:"status"` // open | completed | aborted
	FileID       string    `gorm:"column:file_id" json:"fileId"`
	SHA256       string    `gorm:"column:sha256" json:"sha256"`
	ExpiresAt    time.Time `gorm:"column:expires_at" json:"expiresAt"`
	CreatedAt    time.Time `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt    time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

// TableName 固定表名：对齐 Node 原库 upload_sessions。
func (UploadSession) TableName() string { return "upload_sessions" }

// 文件与会话的状态字面量。
const (
	FileStatusActive = "active"

	UploadStatusOpen      = "open"
	UploadStatusCompleted = "completed"
	UploadStatusAborted   = "aborted"
)
