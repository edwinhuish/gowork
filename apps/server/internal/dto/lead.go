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
