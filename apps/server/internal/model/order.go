package model

import "time"

// 订单域四张表（orders / order_items / order_events / order_files）。
// Node 侧由既有库维护，本服务读写其中订单域端点所需的全部列；
// 表名与列名对齐 Node server-core.ts 的建表 SQL（snake_case）。
// 全部注册进 bootstrap 的迁移列表，只为让新库（含测试）能建表；
// 生产连既有库时由 Node 侧维护结构。

// Order 映射 orders 表。
type Order struct {
	ID string `gorm:"column:id;primaryKey" json:"id"`
	// OrderNo 映射 order_no：GJ-SO-YYMM-NNNN。
	OrderNo string `gorm:"column:order_no" json:"orderNo"`
	// CompanyOrderNo 映射 company_order_no：客户订单号。
	CompanyOrderNo string `gorm:"column:company_order_no" json:"companyOrderNo"`

	DealID       string `gorm:"column:deal_id" json:"dealId"`
	SplitSeq     int    `gorm:"column:split_seq" json:"splitSeq"`
	CustomerID   string `gorm:"column:customer_id" json:"customerId"`
	CustomerName string `gorm:"column:customer_name" json:"customerName"`
	// Status 映射 order_status 列：Node 读取时用 `order_status || "pending"`。
	Status      string  `gorm:"column:order_status" json:"status"`
	Currency    string  `gorm:"column:currency" json:"currency"`
	Amount      float64 `gorm:"column:amount" json:"amount"`
	Incoterm    string  `gorm:"column:incoterm" json:"incoterm"`
	PaymentTerm string  `gorm:"column:payment_term" json:"paymentTerm"`
	PortLoading string  `gorm:"column:port_loading" json:"portLoading"`

	PortDischarge      string `gorm:"column:port_discharge" json:"portDischarge"`
	BuyerPoNo          string `gorm:"column:buyer_po_no" json:"buyerPoNo"`
	ProductionRequired int    `gorm:"column:production_required" json:"productionRequired"`
	ExpectedShipAt     string `gorm:"column:expected_ship_at" json:"expectedShipAt"`

	ConfirmedAt  string `gorm:"column:confirmed_at" json:"confirmedAt"`
	ShippedAt    string `gorm:"column:shipped_at" json:"shippedAt"`
	DeliveredAt  string `gorm:"column:delivered_at" json:"deliveredAt"`
	CompletedAt  string `gorm:"column:completed_at" json:"completedAt"`
	CancelledAt  string `gorm:"column:cancelled_at" json:"cancelledAt"`
	CancelReason string `gorm:"column:cancel_reason" json:"cancelReason"`

	ErpOrderNo    string `gorm:"column:erp_order_no" json:"erpOrderNo"`
	ErpSyncStatus string `gorm:"column:erp_sync_status" json:"erpSyncStatus"`
	Source        string `gorm:"column:source" json:"source"`
	Remark        string `gorm:"column:remark" json:"remark"`

	OwnerID   string `gorm:"column:owner_id" json:"ownerId"`
	TeamID    string `gorm:"column:team_id" json:"teamId"`
	CreatedBy string `gorm:"column:created_by" json:"createdBy"`

	CreatedAt time.Time  `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt *time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

// TableName 固定表名。
func (Order) TableName() string { return "orders" }

// OrderItem 映射 order_items 表。
type OrderItem struct {
	ID      string `gorm:"column:id;primaryKey" json:"id"`
	OrderID string `gorm:"column:order_id" json:"orderId"`
	LineNo  int    `gorm:"column:line_no" json:"lineNo"`
	Name    string `gorm:"column:name" json:"name"`
	Model   string `gorm:"column:model" json:"model"`

	Quantity   float64 `gorm:"column:quantity" json:"quantity"`
	UnitPrice  float64 `gorm:"column:unit_price" json:"unitPrice"`
	Amount     float64 `gorm:"column:amount" json:"amount"`
	ShippedQty float64 `gorm:"column:shipped_qty" json:"shippedQty"`

	Note *string `gorm:"column:note" json:"note,omitempty"`
}

// TableName 固定表名。
func (OrderItem) TableName() string { return "order_items" }

// OrderEvent 映射 order_events 表。注意类型列在库里叫 event_type。
type OrderEvent struct {
	ID         string    `gorm:"column:id;primaryKey" json:"id"`
	OrderID    string    `gorm:"column:order_id" json:"orderId"`
	Type       string    `gorm:"column:event_type" json:"type"`
	Content    string    `gorm:"column:content" json:"content"`
	OperatorID string    `gorm:"column:operator_id" json:"operatorId"`
	CreatedAt  time.Time `gorm:"column:created_at" json:"createdAt"`
}

// TableName 固定表名。
func (OrderEvent) TableName() string { return "order_events" }

// OrderFile 是订单与知识库素材的关联行。
type OrderFile struct {
	ID      string `gorm:"column:id;primaryKey" json:"id"`
	OrderID string `gorm:"column:order_id" json:"orderId"`
	AssetID string `gorm:"column:asset_id" json:"assetId"`
	// Kind 映射 file_kind 列：Node 读取时用 `file_kind || "other"`。
	Kind string `gorm:"column:file_kind" json:"kind"`
	Note string `gorm:"column:note" json:"note"`

	CreatedBy string    `gorm:"column:created_by" json:"createdBy"`
	CreatedAt time.Time `gorm:"column:created_at" json:"createdAt"`
}

// TableName 固定表名。
func (OrderFile) TableName() string { return "order_files" }
