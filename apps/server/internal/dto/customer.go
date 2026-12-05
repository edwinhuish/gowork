package dto

// 本文件是客户列表端点（GET /api/customers）的对外形状。
//
// 由 service.BuildCustomerViews 的结果显式映射而来，而不是直接序列化 CustomerView：
// 那样会把内嵌 model.Customer 的 Go 字段名和两个语义重叠的字段（Grade / Lifecycle）
// 一起吐出去。字段名与值都对齐 GoodJob 的 customerWithPipeline
// （packages/backend/src/server-core.ts:2445-2515）与前端 apps/web/src/modules/models.ts 的 Customer。

// CustomerActivityResponse 是一条跟进记录的对外形状。
//
// updatedAt / editedBy 用指针：Node 里是 `|| undefined`，没有值时不出现该键，
// 前端据此区分「从未编辑过」和「编辑成空串」。
type CustomerActivityResponse struct {
	ID           string  `json:"id"`
	CustomerID   string  `json:"customerId"`
	Type         string  `json:"type"`
	Content      string  `json:"content"`
	OperatorID   string  `json:"operatorId"`
	OperatorName string  `json:"operatorName"`
	NextReminder string  `json:"nextReminder"`
	CreatedAt    string  `json:"createdAt"`
	UpdatedAt    *string `json:"updatedAt,omitempty"`
	EditedBy     *string `json:"editedBy,omitempty"`
}

// CustomerIntelligenceSuggestionResponse 是待处理智能建议的对外形状。
//
// 目前只透出库表已有的列（id / customerId / status / createdAt 等）。Node 侧还有
// sourceLabel、suggestedFields、evidenceRefs 等「内容型」字段，本服务的表里没有这些列，
// 差异已登记在 .ai/memory/03-execution-log.md，补列后在这里加字段即可。
type CustomerIntelligenceSuggestionResponse struct {
	ID         string `json:"id"`
	TeamID     string `json:"teamId"`
	OwnerID    string `json:"ownerId"`
	CustomerID string `json:"customerId"`
	Status     string `json:"status"`
	CreatedAt  string `json:"createdAt"`
}

// CustomerResponse 是客户 + 派生字段的对外形状。
//
// 顶层字段在形状上与前端 Customer 接口一一对应；omitempty 只用在「Node 里为可选」的字段上。
type CustomerResponse struct {
	ID      string `json:"id"`
	Company string `json:"company"`
	Country string `json:"country"`
	Contact string `json:"contact"`
	// WhatsApp / WhatsappPhone 是客户自己登记的号码（whatsappPhone 只是用绑定号码兜底），
	// 属于客户资料，凡有权查看该客户的人都能看到，不做字段裁剪。
	Whatsapp      string  `json:"whatsapp"`
	WhatsappPhone string  `json:"whatsappPhone"`
	Wechat        string  `json:"wechat"`
	OtherNotes    string  `json:"otherNotes"`
	OwnerID       string  `json:"ownerId"`
	OwnerName     string  `json:"ownerName"`
	TeamID        string  `json:"teamId"`
	Stage         string  `json:"stage"`
	Amount        float64 `json:"amount"`
	Health        int     `json:"health"`

	Source                   string                                   `json:"source"`
	Grade                    string                                   `json:"grade"`
	LifecycleStatus          string                                   `json:"lifecycleStatus"`
	HasWonDeal               bool                                     `json:"hasWonDeal"`
	WonAt                    *string                                  `json:"wonAt"`
	WonByDealID              string                                   `json:"wonByDealId"`
	NextReminder             string                                   `json:"nextReminder"`
	WecomBound               bool                                     `json:"wecomBound"`
	BillingName              string                                   `json:"billingName"`
	CompanyFullName          string                                   `json:"companyFullName"`
	BillingAddress           string                                   `json:"billingAddress"`
	DocumentContact          string                                   `json:"documentContact"`
	ContactRemark            string                                   `json:"contactRemark"`
	Phone                    string                                   `json:"phone"`
	Email                    string                                   `json:"email"`
	Website                  string                                   `json:"website"`
	DefaultPortDischarge     string                                   `json:"defaultPortDischarge"`
	DefaultIncoterm          string                                   `json:"defaultIncoterm"`
	DefaultPaymentTerm       string                                   `json:"defaultPaymentTerm"`
	PipelineStage            string                                   `json:"pipelineStage"`
	PipelineAmount           float64                                  `json:"pipelineAmount"`
	ActiveDealCount          int                                      `json:"activeDealCount"`
	Activities               []CustomerActivityResponse               `json:"activities"`
	LastActivityAt           string                                   `json:"lastActivityAt"`
	PendingIntelligence      []CustomerIntelligenceSuggestionResponse `json:"pendingIntelligence"`
	PendingIntelligenceCount int                                      `json:"pendingIntelligenceCount"`
	WonDealCount             int                                      `json:"wonDealCount"`
	WonDealAmount            float64                                  `json:"wonDealAmount"`
	LastWonAt                string                                   `json:"lastWonAt"`

	PoolStatus        string  `json:"poolStatus"`
	PreviousOwnerID   string  `json:"previousOwnerId"`
	PreviousOwnerName string  `json:"previousOwnerName"`
	ReleasedBy        string  `json:"releasedBy"`
	ReleasedByName    string  `json:"releasedByName"`
	ReleasedAt        *string `json:"releasedAt"`
	ReleaseReason     string  `json:"releaseReason"`
	ClaimedAt         *string `json:"claimedAt"`
	OwnershipVersion  int     `json:"ownershipVersion"`
}

// CustomerListResponse 是 GET /api/customers 的响应体。
//
// 形状对齐 Node：{customers, mineCount, publicCount}。customers 永远是数组（空时是 []），
// 不能让前端拿到 null。
type CustomerListResponse struct {
	Customers   []CustomerResponse `json:"customers"`
	MineCount   int                `json:"mineCount"`
	PublicCount int                `json:"publicCount"`
}
