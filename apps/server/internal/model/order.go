package model

// 订单与订单附件（order_files）在 Node 侧由既有库维护，本服务只读其中
// 知识库素材「关联订单」所需的列。表名不加复数化推导，避免 GORM 猜错。
//
// 这两张表注册进 bootstrap 的迁移列表，只为让新库（含测试）能建表；
// 生产连既有库时由 Node 侧维护结构。

// Order 是订单的只读视图。
type Order struct {
	ID             string `gorm:"column:id;primaryKey" json:"id"`
	OrderNo        string `gorm:"column:order_no" json:"orderNo"`
	CompanyOrderNo string `gorm:"column:company_order_no" json:"companyOrderNo"`
	// Status 映射 order_status 列：Node 读取时用 `order_status || "pending"`。
	Status  string `gorm:"column:order_status" json:"status"`
	OwnerID string `gorm:"column:owner_id" json:"ownerId"`
	TeamID  string `gorm:"column:team_id" json:"teamId"`
}

// TableName 固定表名。
func (Order) TableName() string { return "orders" }

// OrderFile 是订单与知识库素材的关联行。
type OrderFile struct {
	ID      string `gorm:"column:id;primaryKey" json:"id"`
	OrderID string `gorm:"column:order_id" json:"orderId"`
	AssetID string `gorm:"column:asset_id" json:"assetId"`
	// Kind 映射 file_kind 列：Node 读取时用 `file_kind || "other"`。
	Kind string `gorm:"column:file_kind" json:"kind"`
}

// TableName 固定表名。
func (OrderFile) TableName() string { return "order_files" }
