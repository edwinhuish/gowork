package model

import "time"

// OcrJob 映射 ocr_jobs 表（沿用 Node 原库，本服务只读）。
//
// fields_json 是 JSON 文本，service 解析后补齐 9 个固定键。
// status/confidence 可空，用指针承接；owner_id 为空时回退 created_by（对齐 Node loadOcrJobs）。
type OcrJob struct {
	ID             string     `gorm:"column:id;primaryKey"`
	Status         *string    `gorm:"column:status"`
	Confidence     *float64   `gorm:"column:confidence"`
	FieldsJSON     *string    `gorm:"column:fields_json"`
	BatchID        string     `gorm:"column:batch_id"`
	SourceFileName string     `gorm:"column:source_file_name"`
	ErrorMessage   string     `gorm:"column:error_message"`
	CreatedBy      *string    `gorm:"column:created_by"`
	OwnerID        string     `gorm:"column:owner_id"`
	TeamID         string     `gorm:"column:team_id"`
	CreatedAt      *time.Time `gorm:"column:created_at"`
}

// TableName 固定表名。
func (OcrJob) TableName() string { return "ocr_jobs" }
