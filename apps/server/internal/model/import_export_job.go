package model

// ImportExportJob 映射 import_export_jobs 表（沿用 Node 原库，本服务只读）。
//
// created_at 在库中是 varchar(100)（Node 侧写的是「刚刚」这类展示文案），
// 因此模型里保持 string，不做时间解析。
type ImportExportJob struct {
	ID         string  `gorm:"column:id;primaryKey" json:"id"`
	Name       string  `gorm:"column:name" json:"name"`
	Type       string  `gorm:"column:type" json:"type"`
	RowsCount  *int    `gorm:"column:rows_count" json:"rowsCount"`
	Status     *string `gorm:"column:status" json:"status"`
	OperatorID *string `gorm:"column:operator_id" json:"operatorId"`
	CreatedAt  *string `gorm:"column:created_at" json:"createdAt"`
}

// TableName 固定表名。
func (ImportExportJob) TableName() string { return "import_export_jobs" }
