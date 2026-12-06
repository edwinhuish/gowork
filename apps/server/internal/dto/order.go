package dto

import "time"

// OrderResponse 对齐 Node loadOrder 返回的订单行：单头 + 明细 + 事件流 + 文件关联。
//
// 序列化口径对齐 Node mysql-store.ts 的 loadOrders/loadOrderItems/loadOrderEvents/loadOrderFiles：
//   - 用 `||` 兜底的列恒有键、空值为 ""（如 status/companyOrderNo/incoterm…）；
//   - `|| undefined` 的列（note、splitSeq、amount…）为可选，空值省略键（指针 + omitempty）；
//   - 明细 note 用 || undefined：NULL 省略键。
type OrderResponse struct {
	ID             string `json:"id"`
	OrderNo        string `json:"orderNo"`
	CompanyOrderNo string `json:"companyOrderNo"`

	DealID   string `json:"dealId,omitempty"`
	SplitSeq *int   `json:"splitSeq,omitempty"`

	CustomerID    string   `json:"customerId"`
	CustomerName  string   `json:"customerName"`
	Status        string   `json:"status"`
	Currency      string   `json:"currency"`
	Amount        *float64 `json:"amount,omitempty"`
	Incoterm      string   `json:"incoterm"`
	PaymentTerm   string   `json:"paymentTerm"`
	PortLoading   string   `json:"portLoading"`
	PortDischarge string   `json:"portDischarge"`
	BuyerPoNo     string   `json:"buyerPoNo"`

	ProductionRequired bool   `json:"productionRequired"`
	ExpectedShipAt     string `json:"expectedShipAt"`
	ConfirmedAt        string `json:"confirmedAt"`
	ShippedAt          string `json:"shippedAt"`
	DeliveredAt        string `json:"deliveredAt"`
	CompletedAt        string `json:"completedAt"`
	CancelledAt        string `json:"cancelledAt"`
	CancelReason       string `json:"cancelReason"`

	ErpOrderNo    string `json:"erpOrderNo"`
	ErpSyncStatus string `json:"erpSyncStatus"`
	Source        string `json:"source"`
	Remark        string `json:"remark"`

	OwnerID   string `json:"ownerId"`
	TeamID    string `json:"teamId"`
	CreatedBy string `json:"createdBy"`

	CreatedAt time.Time  `json:"createdAt"`
	UpdatedAt *time.Time `json:"updatedAt,omitempty"`

	// 关联（detail 端点带出；list 端点 Node 也是全量关联行一起 load）
	Items  []OrderItemResponse  `json:"items"`
	Events []OrderEventResponse `json:"events"`
	Files  []OrderFileResponse  `json:"files"`
}

// OrderItemResponse 对齐 Node 的 OrderItem 行。
type OrderItemResponse struct {
	ID         string   `json:"id"`
	OrderID    string   `json:"orderId"`
	LineNo     int      `json:"lineNo"`
	Name       string   `json:"name"`
	Model      string   `json:"model"`
	Quantity   float64  `json:"quantity"`
	UnitPrice  float64  `json:"unitPrice"`
	Amount     *float64 `json:"amount,omitempty"`
	ShippedQty float64  `json:"shippedQty"`
	Note       *string  `json:"note,omitempty"`
}

// OrderEventResponse 对齐 Node 的 OrderEvent 行（类型列库里叫 event_type）。
type OrderEventResponse struct {
	ID         string    `json:"id"`
	OrderID    string    `json:"orderId"`
	Type       string    `json:"type"`
	Content    string    `json:"content"`
	OperatorID string    `json:"operatorId"`
	CreatedAt  time.Time `json:"createdAt"`
}

// OrderFileResponse 对齐 Node 的 OrderFile 行；kind 列 `|| "other"` 兜底。
type OrderFileResponse struct {
	ID      string `json:"id"`
	OrderID string `json:"orderId"`
	AssetID string `json:"assetId"`
	Kind    string `json:"kind"`
	Note    string `json:"note"`
}

// OrderItemInput 是 POST/PATCH 请求体里的明细行（Node normalizeOrderItems 的入参形状）。
type OrderItemInput struct {
	Name      string  `json:"name"`
	Model     string  `json:"model"`
	Quantity  float64 `json:"quantity"`
	UnitPrice float64 `json:"unitPrice"`
	Note      *string `json:"note,omitempty"`
}

// OrderCreateRequest 是 POST /api/orders 的请求体。
type OrderCreateRequest struct {
	CompanyOrderNo     string           `json:"companyOrderNo"`
	DealID             string           `json:"dealId"`
	CustomerID         string           `json:"customerId"`
	Currency           string           `json:"currency"`
	Incoterm           string           `json:"incoterm"`
	PaymentTerm        string           `json:"paymentTerm"`
	PortLoading        string           `json:"portLoading"`
	PortDischarge      string           `json:"portDischarge"`
	BuyerPoNo          string           `json:"buyerPoNo"`
	ExpectedShipAt     string           `json:"expectedShipAt"`
	ProductionRequired bool             `json:"productionRequired"`
	Remark             string           `json:"remark"`
	Items              []OrderItemInput `json:"items"`
}

// OrderUpdateRequest 是 PATCH /api/orders/{id} 的请求体：全部可选，传了才改。
type OrderUpdateRequest struct {
	CompanyOrderNo     *string           `json:"companyOrderNo"`
	Incoterm           *string           `json:"incoterm"`
	PaymentTerm        *string           `json:"paymentTerm"`
	PortLoading        *string           `json:"portLoading"`
	PortDischarge      *string           `json:"portDischarge"`
	BuyerPoNo          *string           `json:"buyerPoNo"`
	ExpectedShipAt     *string           `json:"expectedShipAt"`
	ProductionRequired *bool             `json:"productionRequired"`
	Remark             *string           `json:"remark"`
	Items              *[]OrderItemInput `json:"items"`
}

// OrderStatusRequest 是 POST /api/orders/{id}/status 的请求体。
// reason 缺省 ""、secondConfirm 缺省 false、docsWaiver 缺省 false。
type OrderStatusRequest struct {
	ToStatus      string  `json:"toStatus"`
	Reason        *string `json:"reason"`
	SecondConfirm *bool   `json:"secondConfirm"`
	DocsWaiver    bool    `json:"docsWaiver"`
}

// OrderNoteRequest 是 POST /api/orders/{id}/notes 的请求体。
type OrderNoteRequest struct {
	Content string `json:"content"`
}

// OrderFileCreateRequest 是 POST /api/orders/{id}/files 的请求体。
type OrderFileCreateRequest struct {
	AssetID string `json:"assetId"`
	Kind    string `json:"kind"`
	Note    string `json:"note"`
}

// OrderFileUpdateRequest 是 PATCH /api/orders/{id}/files/{fileId} 的请求体。
type OrderFileUpdateRequest struct {
	Note string `json:"note"`
}

// OrderBackfillRequest 是 POST /api/orders/backfill 的请求体：dryRun 缺省 true。
type OrderBackfillRequest struct {
	DryRun *bool `json:"dryRun"`
}

// OrderBackfillPreviewRow 是 backfill 预览里的一行。
type OrderBackfillPreviewRow struct {
	DealID       string  `json:"dealId"`
	Title        string  `json:"title"`
	CustomerName string  `json:"customerName"`
	Amount       float64 `json:"amount"`
	Currency     string  `json:"currency"`
	ClosedAt     string  `json:"closedAt"`
}

// OrderBackfillResponse 是 backfill 的响应体。
type OrderBackfillResponse struct {
	DryRun  bool                      `json:"dryRun"`
	Total   int                       `json:"total"`
	Created int                       `json:"created"`
	Skipped int                       `json:"skipped"`
	Preview []OrderBackfillPreviewRow `json:"preview,omitempty"`
}

// OrderRecalcResponse 是 recalc 端点的响应体。
type OrderRecalcResponse struct {
	Changed bool `json:"changed"`
}

// OrderDetailResponse 是 GET /api/orders/{id} 回的 {order, events, files}。
type OrderDetailResponse struct {
	Order  *OrderResponse       `json:"order"`
	Events []OrderEventResponse `json:"events"`
	Files  []OrderFileResponse  `json:"files"`
}

// OrderStatusResponse 是 status 端点回的 {order, event}。
type OrderStatusResponse struct {
	Order *OrderResponse      `json:"order"`
	Event *OrderEventResponse `json:"event"`
}

// OrderWrappedResponse 是 POST /api/orders 与 PATCH /api/orders/{id} 回的 {order: ...}。
type OrderWrappedResponse struct {
	Order *OrderResponse `json:"order"`
}

// OrderNoteResponse 是 notes 端点回的 {event}。
type OrderNoteResponse struct {
	Event OrderEventResponse `json:"event"`
}

// OrderFileResponse2 保留占位：文件端点响应是 {file: ...} 包装。

// OrderFileWrappedResponse 是文件端点回的 {file: ...}。
type OrderFileWrappedResponse struct {
	File OrderFileResponse `json:"file"`
}

// OrderFileDeleteResponse 是 DELETE /api/orders/{id}/files/{fileId} 回的 {ok:true}。
type OrderFileDeleteResponse struct {
	OK bool `json:"ok"`
}

// OrderSummaryResponse 是 GET /api/orders/summary 的一行。
type OrderSummaryResponse struct {
	ByStatus map[string]int     `json:"byStatus"`
	Amounts  map[string]float64 `json:"amounts"`
	Total    int                `json:"total"`
}

// OrderListResponse 是 GET /api/orders 的响应体：{orders: [...], summary}。
type OrderListResponse struct {
	Orders  []OrderResponse      `json:"orders"`
	Summary OrderSummaryResponse `json:"summary"`
}
