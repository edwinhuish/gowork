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
