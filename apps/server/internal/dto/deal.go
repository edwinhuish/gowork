package dto

// DealItemResponse 是商机商品明细的一行（来自 deals.items_json）。
//
// Node 在 loadDeals 时逐项兜底：id 缺失补 deal_item_<序号>、数量/单价补 0，
// 并过滤掉 product 为空的项。这里字段与之对齐。
type DealItemResponse struct {
	ID        string  `json:"id"`
	ProductID string  `json:"productId"`
	Product   string  `json:"product"`
	Model     string  `json:"model"`
	Quantity  int     `json:"quantity"`
	UnitPrice float64 `json:"unitPrice"`
}

// DealResponse 是商机列表里的一行，形状对齐 GoodJob 的 Deal（前端 models.ts 的 Deal）。
//
// Node 的 GET /api/deals 原样返回整条 Deal（不做字段裁剪），所以字段与 model.Deal 一一对应。
// 序列化约定：
//   - 字符串列 Node 读库时 `|| ""` 兜底，空串也照常输出（不 omitempty）；
//   - closedAt/archivedAt/revisitAt/wonReason/lostReason/lostReasonCategory/orderId/
//     packagingPlanId 在 Node 里为空时是 undefined（不出现该键），这里用指针 + omitempty；
//   - amount/count 等数值列一律非空。
type DealResponse struct {
	ID         string `json:"id"`
	CustomerID string `json:"customerId"`
	Title      string `json:"title"`
	Stage      string `json:"stage"`

	Product         string             `json:"product"`
	Quantity        int                `json:"quantity"`
	UnitPrice       float64            `json:"unitPrice"`
	Items           []DealItemResponse `json:"items"`
	Amount          float64            `json:"amount"`
	Currency        string             `json:"currency"`
	AmountType      string             `json:"amountType"`
	OwnerID         string             `json:"ownerId"`
	TeamID          string             `json:"teamId"`
	NextAction      string             `json:"nextAction"`
	NextActionAt    string             `json:"nextActionAt"`
	ExpectedCloseAt string             `json:"expectedCloseAt"`

	StageChangedAt string  `json:"stageChangedAt"`
	ClosedAt       *string `json:"closedAt,omitempty"`
	ArchivedAt     *string `json:"archivedAt,omitempty"`

	WonReason          *string `json:"wonReason,omitempty"`
	LostReason         *string `json:"lostReason,omitempty"`
	LostReasonCategory *string `json:"lostReasonCategory,omitempty"`
	RevisitAt          *string `json:"revisitAt,omitempty"`
	OrderID            *string `json:"orderId,omitempty"`
	PackagingPlanID    *string `json:"packagingPlanId,omitempty"`
	UpdatedAt          string  `json:"updatedAt"`
}

// DealEventResponse 是商机事件流的一条，形状对齐 Node 的 DealEvent + 端点补的 operatorName。
type DealEventResponse struct {
	ID                string  `json:"id"`
	DealID            string  `json:"dealId"`
	Type              string  `json:"type"`
	Content           string  `json:"content"`
	OperatorID        string  `json:"operatorId"`
	OperatorName      string  `json:"operatorName"`
	FromStage         *string `json:"fromStage,omitempty"`
	ToStage           *string `json:"toStage,omitempty"`
	NextAction        *string `json:"nextAction,omitempty"`
	NextActionAt      *string `json:"nextActionAt,omitempty"`
	RelatedDocumentID *string `json:"relatedDocumentId,omitempty"`
	CreatedAt         string  `json:"createdAt"`
}

// DealListResponse 是 GET /api/deals 的响应体：{deals, events}。
type DealListResponse struct {
	Deals  []DealResponse      `json:"deals"`
	Events []DealEventResponse `json:"events"`
}
