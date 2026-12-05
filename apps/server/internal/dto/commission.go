package dto

// 本文件的三个响应与前端 models.ts 对齐，字段名、默认值逐条复刻 Node
// packages/backend/src/routes/commission.ts 的三个 GET 拼接结果。

// CommissionProduct 是提成产品（models.ts 的 CommissionProduct）。
//
// Node loadCommissionProducts 对可空列做了 `|| 默认值` 兜底：category / model / remark
// 空值给 ""，currency 给 "USD"，status 给 "active"；updatedAt 恒为字符串（无值时取当前时间）。
type CommissionProduct struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Category     string  `json:"category"`
	Model        string  `json:"model"`
	Currency     string  `json:"currency"`
	DefaultPrice float64 `json:"defaultPrice"`
	CostPrice    float64 `json:"costPrice"`
	Status       string  `json:"status"`
	Remark       string  `json:"remark"`
	OwnerID      string  `json:"ownerId"`
	TeamID       string  `json:"teamId"`
	UpdatedAt    string  `json:"updatedAt"`
}

// CommissionRule 是提成规则（models.ts 的 CommissionRule）。
//
// ruleType 空值给 "none"，tierJson / effectiveFrom / effectiveTo / remark 给 ""，
// enabled 无值视为 true，createdAt 恒为字符串。
type CommissionRule struct {
	ID              string  `json:"id"`
	ProductID       string  `json:"productId"`
	RuleType        string  `json:"ruleType"`
	Rate            float64 `json:"rate"`
	FixedAmount     float64 `json:"fixedAmount"`
	TierJSON        string  `json:"tierJson"`
	GrossProfitRate float64 `json:"grossProfitRate"`
	EffectiveFrom   string  `json:"effectiveFrom"`
	EffectiveTo     string  `json:"effectiveTo"`
	Enabled         bool    `json:"enabled"`
	Remark          string  `json:"remark"`
	CreatedBy       string  `json:"createdBy"`
	CreatedAt       string  `json:"createdAt"`
}

// CommissionOwner 是可选的归属人（管理者 / 本人），供前端下拉选择。
type CommissionOwner struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Role   string `json:"role"`
	TeamID string `json:"teamId"`
}

// MonthlySalesRecord 是月度销售记录（models.ts 的 MonthlySalesRecord）。
//
// 字符串列一律按 Node 的 `|| 默认值` 兜底：currency "USD"、exchangeRateSource "pending"、
// settlementCurrency "CNY"、basisType "deal_amount"、sourceType "manual"、status "draft"；
// exchangeRate 无值时取 1；lastEditedAt 无值为 ""，createdAt / updatedAt 恒为字符串。
type MonthlySalesRecord struct {
	ID                 string  `json:"id"`
	Month              string  `json:"month"`
	OwnerID            string  `json:"ownerId"`
	TeamID             string  `json:"teamId"`
	CustomerID         string  `json:"customerId"`
	CustomerName       string  `json:"customerName"`
	DealID             string  `json:"dealId"`
	ProductID          string  `json:"productId"`
	ProductName        string  `json:"productName"`
	Quantity           float64 `json:"quantity"`
	UnitPrice          float64 `json:"unitPrice"`
	SalesAmount        float64 `json:"salesAmount"`
	Currency           string  `json:"currency"`
	ExchangeRate       float64 `json:"exchangeRate"`
	ExchangeRateDate   string  `json:"exchangeRateDate"`
	ExchangeRateSource string  `json:"exchangeRateSource"`
	SettlementCurrency string  `json:"settlementCurrency"`
	SettlementAmount   float64 `json:"settlementAmount"`
	BasisType          string  `json:"basisType"`
	BasisDate          string  `json:"basisDate"`
	DealArchivedAt     string  `json:"dealArchivedAt"`
	SourceType         string  `json:"sourceType"`
	Status             string  `json:"status"`
	Edited             bool    `json:"edited"`
	EditNote           string  `json:"editNote"`
	LastEditedBy       string  `json:"lastEditedBy"`
	LastEditedAt       string  `json:"lastEditedAt"`
	CreatedAt          string  `json:"createdAt"`
	UpdatedAt          string  `json:"updatedAt"`
}

// CommissionCalculation 是提成计算单（models.ts 的 CommissionCalculation）。
//
// 对外 version 对应库里的 version_no；isCurrent 无值视为 true；status 空值给 "pending"；
// 四个时间字段无值为 ""。
type CommissionCalculation struct {
	ID               string  `json:"id"`
	Month            string  `json:"month"`
	OwnerID          string  `json:"ownerId"`
	TeamID           string  `json:"teamId"`
	SalesAmount      float64 `json:"salesAmount"`
	AutoCommission   float64 `json:"autoCommission"`
	ManualAdjustment float64 `json:"manualAdjustment"`
	FinalCommission  float64 `json:"finalCommission"`
	Status           string  `json:"status"`
	Version          int     `json:"version"`
	IsCurrent        bool    `json:"isCurrent"`
	CalculatedAt     string  `json:"calculatedAt"`
	ReviewedBy       string  `json:"reviewedBy"`
	ReviewedAt       string  `json:"reviewedAt"`
	LockedBy         string  `json:"lockedBy"`
	LockedAt         string  `json:"lockedAt"`
	UnlockReason     string  `json:"unlockReason"`
}

// CommissionItem 是计算单下的明细（models.ts 的 CommissionItem）。
//
// itemType 空值给 "auto"、sourceType 空值给 "auto"，其余字符串空值给 ""。
type CommissionItem struct {
	ID               string  `json:"id"`
	CalculationID    string  `json:"calculationId"`
	RecordID         string  `json:"recordId"`
	ProductID        string  `json:"productId"`
	ItemType         string  `json:"itemType"`
	SourceType       string  `json:"sourceType"`
	RuleSnapshotJSON string  `json:"ruleSnapshotJson"`
	SalesAmount      float64 `json:"salesAmount"`
	AutoAmount       float64 `json:"autoAmount"`
	ManualAmount     float64 `json:"manualAmount"`
	FinalAmount      float64 `json:"finalAmount"`
	Remark           string  `json:"remark"`
	CreatedBy        string  `json:"createdBy"`
	CreatedAt        string  `json:"createdAt"`
}

// CommissionProductsResponse 对应 GET /api/commission/products。
type CommissionProductsResponse struct {
	Products       []CommissionProduct `json:"products"`
	Rules          []CommissionRule    `json:"rules"`
	CanManage      bool                `json:"canManage"`
	CanSelectOwner bool                `json:"canSelectOwner"`
	Owners         []CommissionOwner   `json:"owners"`
}

// CommissionSalesRecordsResponse 对应 GET /api/commission/sales-records。
type CommissionSalesRecordsResponse struct {
	Records         []MonthlySalesRecord `json:"records"`
	Owners          []CommissionOwner    `json:"owners"`
	CanSelectOwner  bool                 `json:"canSelectOwner"`
	SelectedOwnerID string               `json:"selectedOwnerId"`
}

// CommissionCalculationsResponse 对应 GET /api/commission/calculations。
//
// historyCalculations 是同一批计算单里 is_current = 0 的旧版本，与 calculations 一起返回，
// 前端据此展示历史版本。
type CommissionCalculationsResponse struct {
	Calculations        []CommissionCalculation `json:"calculations"`
	HistoryCalculations []CommissionCalculation `json:"historyCalculations"`
	Items               []CommissionItem        `json:"items"`
	CanReview           bool                    `json:"canReview"`
	CanSelectOwner      bool                    `json:"canSelectOwner"`
	Owners              []CommissionOwner       `json:"owners"`
	SelectedOwnerID     string                  `json:"selectedOwnerId"`
}
