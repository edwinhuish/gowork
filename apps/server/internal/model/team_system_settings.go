package model

// TeamSystemSettings 映射 team_system_settings 表（迁移自 GoodJob），只做读模型。
//
// 本文件只声明 products 端点用得到的列（产品分类配置）；其余列（OCR 配置、电池策略等）
// 由各自的端点按需另取。表由 Node 侧维护、Go 只读。
type TeamSystemSettings struct {
	TeamID string `gorm:"column:team_id;primaryKey" json:"teamId"`
	// ProductCategoriesJSON 是 JSON 列，原样读成字符串再解析。
	ProductCategoriesJSON *string `gorm:"column:product_categories_json" json:"productCategoriesJson"`
}

// TableName 固定表名。
func (TeamSystemSettings) TableName() string { return "team_system_settings" }
