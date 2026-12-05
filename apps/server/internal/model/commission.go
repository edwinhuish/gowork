package model

import "time"

// 本文件是提成模块的读模型，映射 GoodJob 的六张表（列名见 apps/server/gowork.schema.sql）。
//
// 只做读模型：表由 Node 侧维护。
// 金额列在库里是 decimal(14,2) / decimal(8,4)，这里统一用 float64 —— 与 Node 侧
// `Number(row.x || 0)` 的结果同量级；序列化时再按两位小数取整（见 service 层）。
// 可空列用指针，保证 NULL 不会被扫进 string 而报错。

// CommissionProduct 映射 commission_products 表。
type CommissionProduct struct {
	ID           string    `gorm:"column:id;primaryKey" json:"id"`
	Name         string    `gorm:"column:name" json:"name"`
	Category     *string   `gorm:"column:category" json:"category"`
	Model        *string   `gorm:"column:model" json:"model"`
	Currency     *string   `gorm:"column:currency" json:"currency"`
	DefaultPrice float64   `gorm:"column:default_price" json:"defaultPrice"`
	CostPrice    float64   `gorm:"column:cost_price" json:"costPrice"`
	Status       *string   `gorm:"column:status" json:"status"`
	Remark       *string   `gorm:"column:remark" json:"remark"`
	OwnerID      string    `gorm:"column:owner_id" json:"ownerId"`
	TeamID       string    `gorm:"column:team_id" json:"teamId"`
	UpdatedAt    time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

// TableName 固定表名。
func (CommissionProduct) TableName() string { return "commission_products" }

// CommissionRule 映射 commission_rules 表。rate / gross_profit_rate 是 decimal(8,4)。
type CommissionRule struct {
	ID              string    `gorm:"column:id;primaryKey" json:"id"`
	ProductID       string    `gorm:"column:product_id" json:"productId"`
	RuleType        *string   `gorm:"column:rule_type" json:"ruleType"`
	Rate            float64   `gorm:"column:rate" json:"rate"`
	FixedAmount     float64   `gorm:"column:fixed_amount" json:"fixedAmount"`
	TierJSON        *string   `gorm:"column:tier_json" json:"tierJson"`
	GrossProfitRate float64   `gorm:"column:gross_profit_rate" json:"grossProfitRate"`
	EffectiveFrom   *string   `gorm:"column:effective_from" json:"effectiveFrom"`
	EffectiveTo     *string   `gorm:"column:effective_to" json:"effectiveTo"`
	Enabled         *bool     `gorm:"column:enabled" json:"enabled"`
	Remark          *string   `gorm:"column:remark" json:"remark"`
	CreatedBy       string    `gorm:"column:created_by" json:"createdBy"`
	CreatedAt       time.Time `gorm:"column:created_at" json:"createdAt"`
}

// TableName 固定表名。
func (CommissionRule) TableName() string { return "commission_rules" }

// monthly_sales_records 的日期列在库里可能是 date / varchar，统一按字符串读出后原样返回，
// 与 Node 的 `row.x || ""` 一致。

// MonthlySalesRecord 映射 monthly_sales_records 表。
type MonthlySalesRecord struct {
	ID                 string  `gorm:"column:id;primaryKey" json:"id"`
	MonthValue         string  `gorm:"column:month_value" json:"month"`
	OwnerID            string  `gorm:"column:owner_id" json:"ownerId"`
	TeamID             string  `gorm:"column:team_id" json:"teamId"`
	CustomerID         *string `gorm:"column:customer_id" json:"customerId"`
	CustomerName       *string `gorm:"column:customer_name" json:"customerName"`
	DealID             *string `gorm:"column:deal_id" json:"dealId"`
	ProductID          *string `gorm:"column:product_id" json:"productId"`
	ProductName        *string `gorm:"column:product_name" json:"productName"`
	Quantity           float64 `gorm:"column:quantity" json:"quantity"`
	UnitPrice          float64 `gorm:"column:unit_price" json:"unitPrice"`
	SalesAmount        float64 `gorm:"column:sales_amount" json:"salesAmount"`
	Currency           *string `gorm:"column:currency" json:"currency"`
	ExchangeRate       float64 `gorm:"column:exchange_rate" json:"exchangeRate"`
	ExchangeRateDate   *string `gorm:"column:exchange_rate_date" json:"exchangeRateDate"`
	ExchangeRateSource *string `gorm:"column:exchange_rate_source" json:"exchangeRateSource"`
	SettlementCurrency *string `gorm:"column:settlement_currency" json:"settlementCurrency"`
	SettlementAmount   float64 `gorm:"column:settlement_amount" json:"settlementAmount"`
	BasisType          *string `gorm:"column:basis_type" json:"basisType"`
	BasisDate          *string `gorm:"column:basis_date" json:"basisDate"`
	// DealArchivedAt 在库里是 varchar(80)，原样输出。
	DealArchivedAt *string `gorm:"column:deal_archived_at" json:"dealArchivedAt"`
	SourceType     *string `gorm:"column:source_type" json:"sourceType"`
	Status         *string `gorm:"column:status" json:"status"`
	Edited         bool    `gorm:"column:edited" json:"edited"`
	EditNote       *string `gorm:"column:edit_note" json:"editNote"`
	LastEditedBy   *string `gorm:"column:last_edited_by" json:"lastEditedBy"`
	// LastEditedAt 是 datetime，按时间读出后格式化成字符串。
	LastEditedAt *time.Time `gorm:"column:last_edited_at" json:"lastEditedAt"`
	CreatedAt    time.Time  `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt    time.Time  `gorm:"column:updated_at" json:"updatedAt"`
}

// TableName 固定表名。
func (MonthlySalesRecord) TableName() string { return "monthly_sales_records" }

// SalesRecordAudit 映射 sales_record_audits 表（销售记录变更审计）。
type SalesRecordAudit struct {
	ID           string    `gorm:"column:id;primaryKey" json:"id"`
	RecordID     string    `gorm:"column:record_id" json:"recordId"`
	FieldName    string    `gorm:"column:field_name" json:"fieldName"`
	OldValue     *string   `gorm:"column:old_value" json:"oldValue"`
	NewValue     *string   `gorm:"column:new_value" json:"newValue"`
	Reason       *string   `gorm:"column:reason" json:"reason"`
	OperatorID   string    `gorm:"column:operator_id" json:"operatorId"`
	OperatorName *string   `gorm:"column:operator_name" json:"operatorName"`
	CreatedAt    time.Time `gorm:"column:created_at" json:"createdAt"`
}

// TableName 固定表名。
func (SalesRecordAudit) TableName() string { return "sales_record_audits" }

// CommissionCalculation 映射 commission_calculations 表。
//
// 库里叫 version_no / month_value，对外字段是 version / month（与 Node 类型一致）；
// is_current = 0 的行即为「历史版本」。
type CommissionCalculation struct {
	ID               string  `gorm:"column:id;primaryKey" json:"id"`
	MonthValue       string  `gorm:"column:month_value" json:"month"`
	OwnerID          string  `gorm:"column:owner_id" json:"ownerId"`
	TeamID           string  `gorm:"column:team_id" json:"teamId"`
	SalesAmount      float64 `gorm:"column:sales_amount" json:"salesAmount"`
	AutoCommission   float64 `gorm:"column:auto_commission" json:"autoCommission"`
	ManualAdjustment float64 `gorm:"column:manual_adjustment" json:"manualAdjustment"`
	FinalCommission  float64 `gorm:"column:final_commission" json:"finalCommission"`
	Status           *string `gorm:"column:status" json:"status"`
	VersionNo        int     `gorm:"column:version_no" json:"version"`
	IsCurrent        *bool   `gorm:"column:is_current" json:"isCurrent"`
	// CalculatedAt 等四个时间列可空；按时间读出后格式化。
	CalculatedAt *time.Time `gorm:"column:calculated_at" json:"calculatedAt"`
	ReviewedBy   *string    `gorm:"column:reviewed_by" json:"reviewedBy"`
	ReviewedAt   *time.Time `gorm:"column:reviewed_at" json:"reviewedAt"`
	LockedBy     *string    `gorm:"column:locked_by" json:"lockedBy"`
	LockedAt     *time.Time `gorm:"column:locked_at" json:"lockedAt"`
	UnlockReason *string    `gorm:"column:unlock_reason" json:"unlockReason"`
}

// TableName 固定表名。
func (CommissionCalculation) TableName() string { return "commission_calculations" }

// CommissionItem 映射 commission_items 表（计算单下的明细行）。
type CommissionItem struct {
	ID               string    `gorm:"column:id;primaryKey" json:"id"`
	CalculationID    string    `gorm:"column:calculation_id" json:"calculationId"`
	RecordID         *string   `gorm:"column:record_id" json:"recordId"`
	ProductID        *string   `gorm:"column:product_id" json:"productId"`
	ItemType         *string   `gorm:"column:item_type" json:"itemType"`
	SourceType       *string   `gorm:"column:source_type" json:"sourceType"`
	RuleSnapshotJSON *string   `gorm:"column:rule_snapshot_json" json:"ruleSnapshotJson"`
	SalesAmount      float64   `gorm:"column:sales_amount" json:"salesAmount"`
	AutoAmount       float64   `gorm:"column:auto_amount" json:"autoAmount"`
	ManualAmount     float64   `gorm:"column:manual_amount" json:"manualAmount"`
	FinalAmount      float64   `gorm:"column:final_amount" json:"finalAmount"`
	Remark           *string   `gorm:"column:remark" json:"remark"`
	CreatedBy        *string   `gorm:"column:created_by" json:"createdBy"`
	CreatedAt        time.Time `gorm:"column:created_at" json:"createdAt"`
}

// TableName 固定表名。
func (CommissionItem) TableName() string { return "commission_items" }
