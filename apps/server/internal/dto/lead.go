package dto

// LeadResponse 是线索列表里的一行，形状对齐 GoodJob 的 Lead（前端 models.ts 的 Lead）。
//
// Node 的 GET /api/leads 直接原样返回整条 Lead、不做字段裁剪、不补姓名类派生字段，
// 所以这里字段与 model.Lead 一一对应。几点序列化约定必须与 Node 一致：
//   - 字符串列在 Node 读库时 `|| ""` 兜底，空串也照常输出（不 omitempty）；
//   - lastEmailReplyAt / statusBeforeDelete 在 Node 里为空时是 undefined（该键不出现），
//     这里用指针 + omitempty 对齐；
//   - deletedAt / purgeAt / assignedAt 有值时为 ISO 字符串，无值时为 null。
type LeadResponse struct {
	ID      string `json:"id"`
	Company string `json:"company"`
	Contact string `json:"contact"`
	Country string `json:"country"`
	Email   string `json:"email"`
	Phone   string `json:"phone"`
	Wechat  string `json:"wechat"`
	Source  string `json:"source"`

	SourceType     string `json:"sourceType"`
	SourceChannel  string `json:"sourceChannel"`
	SourceCampaign string `json:"sourceCampaign"`
	ExternalID     string `json:"externalId"`
	SourceURL      string `json:"sourceUrl"`

	Intent string `json:"intent"`
	Stage  string `json:"stage"`
	Status string `json:"status"`

	OwnerID string `json:"ownerId"`
	TeamID  string `json:"teamId"`

	EstimatedAmount float64 `json:"estimatedAmount"`
	NextFollowAt    string  `json:"nextFollowAt"`
	LastActivityAt  string  `json:"lastActivityAt"`
	Remark          string  `json:"remark"`
	InquiryContent  string  `json:"inquiryContent"`

	ConvertedCustomerID string `json:"convertedCustomerId"`
	ConvertedDealID     string `json:"convertedDealId"`

	LastEmailReplyAt *string `json:"lastEmailReplyAt,omitempty"`

	DeletedAt          *string `json:"deletedAt"`
	DeletedReason      string  `json:"deletedReason"`
	DeletedBy          string  `json:"deletedBy"`
	PurgeAt            *string `json:"purgeAt"`
	StatusBeforeDelete *string `json:"statusBeforeDelete,omitempty"`

	AssignedBy     string  `json:"assignedBy"`
	AssignedAt     *string `json:"assignedAt"`
	AssignmentFrom string  `json:"assignmentFrom"`
	AssignmentNote string  `json:"assignmentNote"`

	CreatedAt string `json:"createdAt"`
}

// LeadListResponse 是 GET /api/leads 的响应体：{leads: [...]}。
// 回收站（?trash=true）复用同一形状，只是列出已进回收站的线索。
type LeadListResponse struct {
	Leads []LeadResponse `json:"leads"`
}

// ---- 写端点（契约 6a 节，移植 Node routes/leads.ts 的创建/更新/删除/恢复/跟进）----

// LeadCreateRequest 是 POST /api/leads 的入参。
//
// 校验规则照搬 Node 的 leadWritableSchema（server-core.ts:1636-1655）：
// company 必填，其余可选、缺省值由 service 补（指针 + omitempty 区分「没传」与「传了空串」）。
// intent 的枚举、sourceType 的枚举与各字段长度上限交给 service 清洗兜底，
// 与客户域「binding 拦必填、service 拦枚举」的分工一致。
type LeadCreateRequest struct {
	Company string `json:"company" binding:"required"`
	Contact string `json:"contact"`
	Country string `json:"country"`
	Email   string `json:"email"`
	Phone   string `json:"phone"`
	Wechat  string `json:"wechat"`
	Source  string `json:"source"`
	Intent  string `json:"intent"`
	Stage   string `json:"stage"`

	EstimatedAmount float64 `json:"estimatedAmount"`
	NextFollowAt    string  `json:"nextFollowAt"`
	Remark          string  `json:"remark"`
	InquiryContent  string  `json:"inquiryContent"`

	SourceType     string `json:"sourceType"`
	SourceChannel  string `json:"sourceChannel"`
	SourceCampaign string `json:"sourceCampaign"`
	ExternalID     string `json:"externalId"`
	SourceURL      string `json:"sourceUrl"`
}

// LeadActivityResponse 是一条线索跟进记录的对外形状，与 Node 的 LeadActivity 一一对应。
type LeadActivityResponse struct {
	ID           string `json:"id"`
	LeadID       string `json:"leadId"`
	Type         string `json:"type"`
	Content      string `json:"content"`
	OperatorID   string `json:"operatorId"`
	NextFollowAt string `json:"nextFollowAt"`
	CreatedAt    string `json:"createdAt"`
}

// LeadSourceEventResponse 是一条线索来源事件的对外形状，与 Node 的 LeadSourceEvent 一致。
// occurredAt / receivedAt 序列化为 ISO 字符串。
type LeadSourceEventResponse struct {
	ID         string `json:"id"`
	LeadID     string `json:"leadId"`
	SourceType string `json:"sourceType"`
	Channel    string `json:"channel"`
	Campaign   string `json:"campaign"`
	ExternalID string `json:"externalId"`
	SourceURL  string `json:"sourceUrl"`
	OccurredAt string `json:"occurredAt"`
	ReceivedAt string `json:"receivedAt"`
	RawPayload string `json:"rawPayload"`
	OwnerID    string `json:"ownerId"`
	TeamID     string `json:"teamId"`
}

// LeadCreateResponse 是 POST /api/leads 的响应体：{lead, sourceEvent, duplicate}。
// duplicate 表示按「操作人 + 渠道 + 外部 ID」命中了已有来源事件（幂等回放）。
type LeadCreateResponse struct {
	Lead        LeadResponse            `json:"lead"`
	SourceEvent LeadSourceEventResponse `json:"sourceEvent"`
	Duplicate   bool                    `json:"duplicate"`
}

// LeadUpdateRequest 是 PATCH /api/leads/{id} 的入参。
//
// 全部字段可选（Node 的 leadWritableSchema.partial()），未提交的字段保留原值；
// status 另有独立枚举（new/following/converted/invalid），与创建入参不共用。
type LeadUpdateRequest struct {
	Company *string `json:"company,omitempty"`
	Contact *string `json:"contact,omitempty"`
	Country *string `json:"country,omitempty"`
	Email   *string `json:"email,omitempty"`
	Phone   *string `json:"phone,omitempty"`
	Wechat  *string `json:"wechat,omitempty"`
	Source  *string `json:"source,omitempty"`
	Intent  *string `json:"intent,omitempty"`
	Stage   *string `json:"stage,omitempty"`
	Status  *string `json:"status,omitempty"`

	EstimatedAmount *float64 `json:"estimatedAmount,omitempty"`
	NextFollowAt    *string  `json:"nextFollowAt,omitempty"`
	Remark          *string  `json:"remark,omitempty"`
	InquiryContent  *string  `json:"inquiryContent,omitempty"`

	SourceType     *string `json:"sourceType,omitempty"`
	SourceChannel  *string `json:"sourceChannel,omitempty"`
	SourceCampaign *string `json:"sourceCampaign,omitempty"`
	ExternalID     *string `json:"externalId,omitempty"`
	SourceURL      *string `json:"sourceUrl,omitempty"`
}

// LeadUpdateResponse 是 PATCH /api/leads/{id} 的响应体：{lead}。
type LeadUpdateResponse struct {
	Lead LeadResponse `json:"lead"`
}

// LeadDeleteRequest 是 DELETE /api/leads/{id} 的入参（body 可空）。
// Node 的 schema 是 z.object({ reason: z.string().optional().default("") })，
// 请求体为空或不是 JSON 时 reason 缺省为空串。
type LeadDeleteRequest struct {
	Reason string `json:"reason"`
}

// LeadDeleteResponse 是 DELETE /api/leads/{id} 的响应体：{lead}（已打上回收站标记）。
type LeadDeleteResponse struct {
	Lead LeadResponse `json:"lead"`
}

// LeadRestoreResponse 是 POST /api/leads/{id}/restore 的响应体：{lead}。
type LeadRestoreResponse struct {
	Lead LeadResponse `json:"lead"`
}

// LeadPermanentDeleteResponse 是 DELETE /api/leads/{id}/permanent 的响应体：{ok, id, sourceEventsDeleted}。
type LeadPermanentDeleteResponse struct {
	OK                  bool   `json:"ok"`
	ID                  string `json:"id"`
	SourceEventsDeleted int    `json:"sourceEventsDeleted"`
}

// LeadActivityCreateRequest 是 POST /api/leads/{id}/activities 的入参。
// type 枚举与缺省值（note）、nextFollowAt 缺省空串都在 service 兜底，与 Node 一致。
type LeadActivityCreateRequest struct {
	Type         string `json:"type"`
	Content      string `json:"content" binding:"required"`
	NextFollowAt string `json:"nextFollowAt"`
}

// LeadActivityCreateResponse 是 POST /api/leads/{id}/activities 的响应体：{activity, lead}。
type LeadActivityCreateResponse struct {
	Activity LeadActivityResponse `json:"activity"`
	Lead     LeadResponse         `json:"lead"`
}

// ---- 写端点批次 2（契约 6a 节：指派 / 社交触达 / 转化）----

// AssignableMember 是 GET /api/leads/assignable-members 里的一名可指派员工。
// avatar 为空时输出空串（Node 的 `|| ""` 兜底）。
type AssignableMember struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Role   string `json:"role"`
	Avatar string `json:"avatar"`
}

// LeadAssignableMembersResponse 是 GET /api/leads/assignable-members 的响应体。
type LeadAssignableMembersResponse struct {
	Members []AssignableMember `json:"members"`
}

// LeadAssignmentRow 是 GET /api/leads/assignments 里的一行一览表数据。
// 姓名查不到时 Node 回「已删除账号」；assignmentFrom 为空时 fromOwnerName 为空串。
type LeadAssignmentRow struct {
	LeadID         string `json:"leadId"`
	Company        string `json:"company"`
	Country        string `json:"country"`
	Stage          string `json:"stage"`
	Status         string `json:"status"`
	OwnerID        string `json:"ownerId"`
	OwnerName      string `json:"ownerName"`
	FromOwnerID    string `json:"fromOwnerId"`
	FromOwnerName  string `json:"fromOwnerName"`
	AssignedBy     string `json:"assignedBy"`
	AssignedByName string `json:"assignedByName"`
	AssignedAt     string `json:"assignedAt"`
	Note           string `json:"note"`
}

// LeadAssignmentsResponse 是 GET /api/leads/assignments 的响应体。
type LeadAssignmentsResponse struct {
	Assignments []LeadAssignmentRow `json:"assignments"`
}

// LeadAssignRequest 是 POST /api/leads/{id}/assign 与 bulk-assign 共用的指派入参。
// toOwnerId 必填；note 缺省空串（Node 的 z.string().trim().max(500).optional().default("")）。
type LeadAssignRequest struct {
	ToOwnerID string `json:"toOwnerId" binding:"required"`
	Note      string `json:"note"`
}

// LeadBulkAssignRequest 是 POST /api/leads/bulk-assign 的入参。
// ids 1..200 条的去重工作在 service 做（Node 用 Set 去重后逐条处理）。
type LeadBulkAssignRequest struct {
	LeadAssignRequest
	IDs []string `json:"ids" binding:"required,min=1,max=200,dive,min=1,max=64"`
}

// LeadAssignResponse 是 POST /api/leads/{id}/assign 的响应体：
// {lead, changed, message}。changed=false 表示目标与当前负责人相同。
type LeadAssignResponse struct {
	Lead    LeadResponse `json:"lead"`
	Changed bool         `json:"changed"`
	Message string       `json:"message"`
}

// LeadBulkAssignSkipped 是 bulk-assign 响应里的一条未处理记录。
type LeadBulkAssignSkipped struct {
	LeadID string `json:"leadId"`
	Reason string `json:"reason"`
}

// LeadBulkAssignResponse 是 POST /api/leads/bulk-assign 的响应体。
type LeadBulkAssignResponse struct {
	Assigned []string                `json:"assigned"`
	Skipped  []LeadBulkAssignSkipped `json:"skipped"`
	Message  string                  `json:"message"`
}

// LeadSocialTouchRequest 是 POST /api/leads/{id}/social-touch 的入参。
// channel 枚举 call/wechat/whatsapp/linkedin 由 service 校验（与客户域分工一致）；
// nextFollowAt 缺省空串。
type LeadSocialTouchRequest struct {
	Channel      string `json:"channel" binding:"required"`
	Message      string `json:"message" binding:"required"`
	NextFollowAt string `json:"nextFollowAt"`
}

// LeadSocialTouchResponse 是 POST /api/leads/{id}/social-touch 的响应体：{activity, lead}。
// 活动记录的 type 直接存渠道英文值（call/wechat/whatsapp/linkedin）。
type LeadSocialTouchResponse struct {
	Activity LeadActivityResponse `json:"activity"`
	Lead     LeadResponse         `json:"lead"`
}

// LeadCustomerMatch 是 conversion-preview 里的一名候选客户及其匹配依据。
// ActiveDealCount 是该客户名下未归档且不在丢单/成交阶段的商机数。
type LeadCustomerMatch struct {
	Customer        CustomerResponse `json:"customer"`
	Score           int              `json:"score"`
	Reasons         []string         `json:"reasons"`
	ActiveDealCount int              `json:"activeDealCount"`
}

// LeadConversionPreviewResponse 是 GET /api/leads/{id}/conversion-preview 的响应体。
type LeadConversionPreviewResponse struct {
	Lead            LeadResponse        `json:"lead"`
	CustomerMatches []LeadCustomerMatch `json:"customerMatches"`
}

// LeadConvertDealInput 是 convert 入参里的商机可选信息。
// amount 为指针：提交了就采用提交值，没提交则回退 estimatedAmount 或 数量×单价。
type LeadConvertDealInput struct {
	Title      string   `json:"title"`
	Product    string   `json:"product"`
	Amount     *float64 `json:"amount,omitempty"`
	Quantity   float64  `json:"quantity"`
	UnitPrice  float64  `json:"unitPrice"`
	NextAction string   `json:"nextAction"`
}

// LeadConvertRequest 是 POST /api/leads/{id}/convert 的入参。
// customerMode 枚举 create/existing、createDeal 布尔、deal 可选对象，缺省值由 service 兜底。
type LeadConvertRequest struct {
	CustomerMode string                `json:"customerMode"`
	CustomerID   string                `json:"customerId"`
	CreateDeal   bool                  `json:"createDeal"`
	Deal         *LeadConvertDealInput `json:"deal,omitempty"`
}

// LeadConvertResponse 是 POST /api/leads/{id}/convert 的响应体。
// Deal 用指针 + omitempty：已转回放（duplicate）且无商机时该键不出现；
// createDeal=false 时 Node 的 deal 是 undefined，同样省略该键。
type LeadConvertResponse struct {
	Lead      LeadResponse      `json:"lead"`
	Customer  *CustomerResponse `json:"customer"`
	Deal      *DealResponse     `json:"deal,omitempty"`
	Duplicate bool              `json:"duplicate"`
}

// ---- 线索发信（契约 6x 节，移植 Node routes/leads.ts 的 POST /api/leads/:id/send-email）----

// LeadSendEmailRequest 是 POST /api/leads/{id}/send-email 的入参。
//
// 校验规则照搬 Node 的 sendEmailSchema：to 邮箱格式、subject 1..160、body 10..3000、
// nextFollowAt 可选缺省空串、requestId trim 后 1..120 可选（幂等键，缺省回落
// X-Request-Id 头，再缺省生成 UUID）。mailboxId 是 Go 侧新增：指定用哪个邮件账号发
// （D5 邮件中心的账号，必填）——Node 正本读 users 表的 per-user SMTP 配置，Go 复用
// 邮件中心账号，发件地址/显示名/SMTP 连接都取账号值。
type LeadSendEmailRequest struct {
	To           string `json:"to" binding:"required,email"`
	Subject      string `json:"subject" binding:"required,min=1,max=160"`
	Body         string `json:"body" binding:"required,min=10,max=3000"`
	NextFollowAt string `json:"nextFollowAt"`
	RequestID    string `json:"requestId"`
	MailboxID    string `json:"mailboxId" binding:"required"`
}

// LeadSentEmail 是响应体 sent 对象的形状，对齐 Node sendOutboundEmail 的返回值。
// simulated 在 Go 侧恒为 false：D5 邮件中心的 SMTP 派发总是真实发信。
// replayed=true 表示同 requestId 的请求命中了已发信记录，本次为幂等重放，
// 不再发信、不写新的触点与跟进。
type LeadSentEmail struct {
	ID         string `json:"id"`
	Status     string `json:"status"`
	Simulated  bool   `json:"simulated"`
	MessageID  string `json:"messageId"`
	Replayed   bool   `json:"replayed"`
	From       string `json:"from"`
	SenderName string `json:"senderName"`
	To         string `json:"to"`
	Company    string `json:"company"`
	Subject    string `json:"subject"`
	SentAt     string `json:"sentAt"`
}

// LeadSendEmailResponse 是 POST /api/leads/{id}/send-email 的响应体：
// {sent, activity, lead, user}。user 是当前登录用户（/api/auth/me 形状）。
type LeadSendEmailResponse struct {
	Sent     LeadSentEmail        `json:"sent"`
	Activity LeadActivityResponse `json:"activity"`
	Lead     LeadResponse         `json:"lead"`
	User     UserResponse         `json:"user"`
}
