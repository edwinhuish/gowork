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

// CustomerCreateRequest 是 POST /api/customers 的入参。
//
// 校验规则照搬 Node 的 zod schema（routes/customers.ts:485-510）：
// 必填与长度用 binding 标签，whatsapp 的正则单独写；缺省值由 service 补
// （指针 + omitempty 让「没传」与「传了空串」在 binding 层都不报错，语义交给 service）。
type CustomerCreateRequest struct {
	Company              string `json:"company" binding:"required"`
	Country              string `json:"country"`
	Contact              string `json:"contact"`
	Whatsapp             string `json:"whatsapp" binding:"omitempty,whatsapp_phone"`
	Wechat               string `json:"wechat" binding:"omitempty,max=100"`
	OtherNotes           string `json:"otherNotes" binding:"omitempty,max=2000"`
	Stage                string `json:"stage"`
	Amount               *int   `json:"amount" binding:"omitempty,min=0"`
	Health               *int   `json:"health" binding:"omitempty,min=0,max=100"`
	Source               string `json:"source" binding:"omitempty,max=120"`
	CompanyFullName      string `json:"companyFullName" binding:"omitempty,max=200"`
	Grade                string `json:"grade" binding:"omitempty,oneof=A B C D"`
	LifecycleStatus      string `json:"lifecycleStatus" binding:"omitempty,oneof=open won"`
	BillingName          string `json:"billingName"`
	BillingAddress       string `json:"billingAddress"`
	DocumentContact      string `json:"documentContact"`
	ContactRemark        string `json:"contactRemark" binding:"omitempty,max=500"`
	NextReminder         string `json:"nextReminder" binding:"omitempty,max=100"`
	Phone                string `json:"phone"`
	Email                string `json:"email"`
	Website              string `json:"website"`
	DefaultPortDischarge string `json:"defaultPortDischarge"`
	DefaultIncoterm      string `json:"defaultIncoterm"`
	DefaultPaymentTerm   string `json:"defaultPaymentTerm"`
}

// CustomerUpdateRequest 是 PATCH /api/customers/{id} 的入参：全部字段可选。
//
// 用指针区分「没传」与「传了零值」：Node 的 zod .optional() 只看键在不在，
// 这里也一样——指针为 nil 表示没传，service 跳过该字段。
type CustomerUpdateRequest struct {
	Company              *string `json:"company" binding:"omitempty,min=1"`
	Country              *string `json:"country" binding:"omitempty,min=1"`
	Contact              *string `json:"contact" binding:"omitempty,min=1"`
	Whatsapp             *string `json:"whatsapp" binding:"omitempty,whatsapp_phone"`
	Wechat               *string `json:"wechat" binding:"omitempty,max=100"`
	OtherNotes           *string `json:"otherNotes" binding:"omitempty,max=2000"`
	Stage                *string `json:"stage" binding:"omitempty,min=1"`
	Amount               *int    `json:"amount" binding:"omitempty,min=0"`
	Health               *int    `json:"health" binding:"omitempty,min=0,max=100"`
	Source               *string `json:"source" binding:"omitempty,max=120"`
	CompanyFullName      *string `json:"companyFullName" binding:"omitempty,max=200"`
	Grade                *string `json:"grade" binding:"omitempty,oneof=A B C D"`
	LifecycleStatus      *string `json:"lifecycleStatus" binding:"omitempty,oneof=open won"`
	NextReminder         *string `json:"nextReminder" binding:"omitempty,max=100"`
	WecomBound           *bool   `json:"wecomBound"`
	BillingName          *string `json:"billingName"`
	BillingAddress       *string `json:"billingAddress"`
	DocumentContact      *string `json:"documentContact"`
	ContactRemark        *string `json:"contactRemark" binding:"omitempty,max=500"`
	Phone                *string `json:"phone"`
	Email                *string `json:"email"`
	Website              *string `json:"website"`
	DefaultPortDischarge *string `json:"defaultPortDischarge"`
	DefaultIncoterm      *string `json:"defaultIncoterm"`
	DefaultPaymentTerm   *string `json:"defaultPaymentTerm"`
}

// CustomerBulkDeleteRequest 是 POST /api/customers/bulk-delete 的入参。
type CustomerBulkDeleteRequest struct {
	IDs []string `json:"ids" binding:"required,min=1,max=200"`
}

// CustomerBulkDeleteResponse 是批量删除的响应体：deleted 是被删客户的完整派生形状，
// customers 是删除后「我的」可见客户列表（与 GET /api/customers?scope=mine 同口径）。
type CustomerBulkDeleteResponse struct {
	Deleted   []CustomerResponse `json:"deleted"`
	Customers []CustomerResponse `json:"customers"`
}

// CustomerActivityCreateRequest 是 POST /api/customers/{id}/activities 的入参。
type CustomerActivityCreateRequest struct {
	Type         string `json:"type" binding:"required,oneof=call email whatsapp wechat meeting note"`
	Content      string `json:"content" binding:"required,max=2000"`
	NextReminder string `json:"nextReminder" binding:"omitempty,max=100"`
}

// CustomerActivityCreateResponse 是新增跟进的响应体。
type CustomerActivityCreateResponse struct {
	Activity CustomerActivityResponse `json:"activity"`
	Customer CustomerResponse         `json:"customer"`
}

// CustomerActivityUpdateRequest 是改写跟进内容的请求体（插件同日重跑改写）。
type CustomerActivityUpdateRequest struct {
	Content string `json:"content" binding:"required,max=2000"`
}

// CustomerActivityUpdateResponse 是改写跟进的响应体（形状与新增一致）。
type CustomerActivityUpdateResponse = CustomerActivityCreateResponse

// CustomerCreateResponse / CustomerUpdateResponse 是创建与更新的响应体。
// Node 两条端点都回 {customer}，形状一致就共用结构体，只是 operationID 不同。
type (
	CustomerCreateResponse struct {
		Customer CustomerResponse `json:"customer"`
	}
	CustomerUpdateResponse = CustomerCreateResponse
)
