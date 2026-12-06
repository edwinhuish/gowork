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

// DealCreateRequest 是 POST /api/deals 的入参，校验规则对齐 Node 的 createDealBodySchema
// （deals.ts:39-61）：必填 customerId/title/product/nextAction/nextActionAt；
// currency 匹配 ^[A-Z]{3}$（正则在 service 手写）；items 1..50 行。
//
// 指针 + omitempty 区分「没传」与「空串」：PackagingPlanID 是 *string——
// Node 刻意不给它 default("")，PATCH 时只有明确传了才改，undefined 表示保持原值。
type DealCreateRequest struct {
	CustomerID       string          `json:"customerId" binding:"required,min=1"`
	Title            string          `json:"title" binding:"required,min=1"`
	Product          string          `json:"product" binding:"required,min=1,max=200"`
	Quantity         *int            `json:"quantity,omitempty" binding:"omitempty,gte=0"`
	UnitPrice        *float64        `json:"unitPrice,omitempty" binding:"omitempty,gte=0"`
	Items            []DealItemInput `json:"items,omitempty" binding:"omitempty,min=1,max=50,dive"`
	Amount           *float64        `json:"amount,omitempty" binding:"omitempty,gte=0"`
	Currency         *string         `json:"currency,omitempty" binding:"omitempty,min=3,max=3"`
	NextAction       string          `json:"nextAction" binding:"required,min=1"`
	NextActionAt     string          `json:"nextActionAt" binding:"required,min=1"`
	ExpectedCloseAt  string          `json:"expectedCloseAt"`
	PackagingPlanID  *string         `json:"packagingPlanId,omitempty" binding:"omitempty,max=80"`
	RecommendationID string          `json:"recommendationId"`
}

// DealUpdateRequest 是 PATCH /api/deals/{id} 的入参，与创建同形状但不含
// recommendationId（对齐 Node：PATCH 用 dealBodySchema，不带推荐关联）。
type DealUpdateRequest struct {
	CustomerID      string          `json:"customerId" binding:"required,min=1"`
	Title           string          `json:"title" binding:"required,min=1"`
	Product         string          `json:"product" binding:"required,min=1,max=200"`
	Quantity        *int            `json:"quantity,omitempty" binding:"omitempty,gte=0"`
	UnitPrice       *float64        `json:"unitPrice,omitempty" binding:"omitempty,gte=0"`
	Items           []DealItemInput `json:"items,omitempty" binding:"omitempty,min=1,max=50,dive"`
	Amount          *float64        `json:"amount,omitempty" binding:"omitempty,gte=0"`
	Currency        *string         `json:"currency,omitempty" binding:"omitempty,min=3,max=3"`
	NextAction      string          `json:"nextAction" binding:"required,min=1"`
	NextActionAt    string          `json:"nextActionAt" binding:"required,min=1"`
	ExpectedCloseAt string          `json:"expectedCloseAt"`
	PackagingPlanID *string         `json:"packagingPlanId,omitempty" binding:"omitempty,max=80"`
}

// DealItemInput 是请求里的一行商品明细，对齐 Node 的 dealItemSchema（deals.ts:30-37）：
// id/productId/model 可缺省；product 必填 1..500；quantity 必须为正；unitPrice 非负。
type DealItemInput struct {
	ID        string  `json:"id" binding:"omitempty,max=64"`
	ProductID string  `json:"productId" binding:"omitempty,max=64"`
	Product   string  `json:"product" binding:"required,min=1,max=500"`
	Model     string  `json:"model" binding:"omitempty,max=200"`
	Quantity  float64 `json:"quantity" binding:"required,gt=0"`
	UnitPrice float64 `json:"unitPrice" binding:"gte=0"`
}

// DealCreateResponse 是 POST /api/deals 的响应体。recommendationId 校验与
// linkRecommendationToDeal 属于商机建议引擎（批次⑥），当前恒为 null。
type DealCreateResponse struct {
	Deal           DealResponse  `json:"deal"`
	Recommendation *DealResponse `json:"recommendation"`
}

// DealUpdateResponse 是 PATCH /api/deals/{id} 的响应体。
type DealUpdateResponse struct {
	Deal DealResponse `json:"deal"`
}

// DealStageRequest 是 PATCH /api/deals/{id}/stage 的入参，对齐 Node（deals.ts:346-354）：
// result/nextAction/nextActionAt 必填；expectedCloseAt/transitionReason/wonReason 缺省 ""。
type DealStageRequest struct {
	Stage            string `json:"stage" binding:"required,min=1"`
	Result           string `json:"result" binding:"required,min=1,max=2000"`
	NextAction       string `json:"nextAction" binding:"required,min=1,max=200"`
	NextActionAt     string `json:"nextActionAt" binding:"required,min=1"`
	ExpectedCloseAt  string `json:"expectedCloseAt"`
	TransitionReason string `json:"transitionReason"`
	WonReason        string `json:"wonReason"`
}

// DealStageResponse 是 PATCH /api/deals/{id}/stage 的响应体：{deal, customer}。
// customer 是成交后带 pipeline 派生字段的客户视图；未取到（客户已被删）时为 null。
type DealStageResponse struct {
	Deal     DealResponse      `json:"deal"`
	Customer *CustomerResponse `json:"customer"`
}

// DealLostRequest 是 POST /api/deals/{id}/lost 的入参（deals.ts:631-635）。
type DealLostRequest struct {
	Category  string `json:"category" binding:"required,min=1,max=80"`
	Reason    string `json:"reason" binding:"required,min=1,max=2000"`
	RevisitAt string `json:"revisitAt"`
}

// DealLostResponse 是 POST /api/deals/{id}/lost 的响应体。
type DealLostResponse struct {
	Deal DealResponse `json:"deal"`
}

// DealEventCreateRequest 是 POST /api/deals/{id}/events 的入参（deals.ts:451-456）：
// type ∈ follow_up/quote/sample/negotiation/payment，content 1..2000，
// nextAction/nextActionAt 必填（记录进展必须同步下一动作）。
type DealEventCreateRequest struct {
	Type         string `json:"type" binding:"required,oneof=follow_up quote sample negotiation payment"`
	Content      string `json:"content" binding:"required,min=1,max=2000"`
	NextAction   string `json:"nextAction" binding:"required,min=1,max=200"`
	NextActionAt string `json:"nextActionAt" binding:"required,min=1"`
}

// DealEventCreateResponse 是 POST /api/deals/{id}/events 的响应体：{deal, event}。
type DealEventCreateResponse struct {
	Deal  DealResponse      `json:"deal"`
	Event DealEventResponse `json:"event"`
}

// DealWinProbabilityFactor 是胜率五因子中的一条。
type DealWinProbabilityFactor struct {
	Name        string `json:"name"`
	Score       int    `json:"score"`
	Description string `json:"description"`
}

// DealWinProbabilityResponse 是 GET /api/deals/{id}/win-probability 的响应体
// （deals.ts:683-775）：加权总分夹在 [1,99]，isClosed 判断终态。
type DealWinProbabilityResponse struct {
	WinProbability int                        `json:"winProbability"`
	Factors        []DealWinProbabilityFactor `json:"factors"`
	Advice         string                     `json:"advice"`
	IsClosed       bool                       `json:"isClosed"`
}

// DealActionResponse 是 archive/restore/duplicate 的响应体：{deal}。
type DealActionResponse struct {
	Deal DealResponse `json:"deal"`
}

// DealClosedQuery 是 GET /api/deals/closed 的查询参数（deals.ts:768-775）。
type DealClosedQuery struct {
	Page     int    `query:"page"`
	PageSize int    `query:"pageSize"`
	Keyword  string `query:"keyword"`
	Status   string `query:"status"` // all|成交|丢单|archived
	Stage    string `query:"stage"`  // all|成交|丢单
	Month    string `query:"month"`  // YYYY-MM
}

// DealClosedCounts 是关闭列表的统计块。
type DealClosedCounts struct {
	Won      int `json:"won"`
	Lost     int `json:"lost"`
	Revisit  int `json:"revisit"`
	Archived int `json:"archived"`
}

// DealClosedListResponse 是 GET /api/deals/closed 的响应体。
type DealClosedListResponse struct {
	Deals    []DealResponse   `json:"deals"`
	Total    int              `json:"total"`
	Page     int              `json:"page"`
	PageSize int              `json:"pageSize"`
	Counts   DealClosedCounts `json:"counts"`
}

// DealRemovedCounts 是 DELETE /api/deals/{id} 响应里的级联删除计数。
type DealRemovedCounts struct {
	Events       int `json:"events"`
	Todos        int `json:"todos"`
	QuoteHistory int `json:"quoteHistory"`
}

// DealDeleteResponse 是 DELETE /api/deals/{id} 的响应体。
type DealDeleteResponse struct {
	OK      bool              `json:"ok"`
	Removed DealRemovedCounts `json:"removed"`
}

// DealPackagingPlanRequest 是 PATCH /api/deals/{id}/packaging-plan 的入参；
// planId 空串 = 解除关联。
type DealPackagingPlanRequest struct {
	PlanID string `json:"planId"`
}

// DealCustomsSource 是报关资料的取数来源标注。
type DealCustomsSource struct {
	Type  string `json:"type"` // trade_document | deal
	Label string `json:"label"`
}

// DealCustomsResponse 是 POST /api/deals/{id}/generate-customs 的响应体。
type DealCustomsResponse struct {
	CustomsDocument map[string]any    `json:"customsDocument"`
	Customer        *CustomerResponse `json:"customer"`
	Deal            DealResponse      `json:"deal"`
	Source          DealCustomsSource `json:"source"`
}
