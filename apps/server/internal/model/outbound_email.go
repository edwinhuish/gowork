package model

import "time"

// OutboundEmailLog 映射 outbound_email_logs 表（发信台账，迁移自 GoodJob）。
//
// 列名与 Node 原库一致（gowork.schema.sql:3285）。Node 内存 store 里收件人字段叫 to，
// 落库列名是 recipient；message_id 存的是归一化值（去尖括号、小写），唯一键
// uniq_outbound_email_message。dispatch_status 的生命周期：pending（先落账）→
// sent（SMTP 成功）/ uncertain（SMTP 失败，结果不能安全确认）；空串按 Node 的
// `|| "sent"` 兜底语义视为 sent。
type OutboundEmailLog struct {
	ID         string `gorm:"column:id;primaryKey" json:"id"`
	TeamID     string `gorm:"column:team_id" json:"teamId"`
	OwnerID    string `gorm:"column:owner_id" json:"ownerId"`
	MessageID  string `gorm:"column:message_id;uniqueIndex:uniq_outbound_email_message" json:"messageId"`
	EntityType string `gorm:"column:entity_type" json:"entityType"`
	EntityID   string `gorm:"column:entity_id" json:"entityId"`
	Recipient  string `gorm:"column:recipient" json:"recipient"`
	Subject    string `gorm:"column:subject" json:"subject"`
	Source     string `gorm:"column:source" json:"source"`

	SequenceID  string `gorm:"column:sequence_id" json:"sequenceId"`
	ExecutionID string `gorm:"column:execution_id" json:"executionId"`

	SentAt         time.Time  `gorm:"column:sent_at" json:"sentAt"`
	OpenCount      int        `gorm:"column:open_count" json:"openCount"`
	ClickCount     int        `gorm:"column:click_count" json:"clickCount"`
	FirstOpenedAt  *time.Time `gorm:"column:first_opened_at" json:"firstOpenedAt"`
	LastOpenedAt   *time.Time `gorm:"column:last_opened_at" json:"lastOpenedAt"`
	LastClickedAt  *time.Time `gorm:"column:last_clicked_at" json:"lastClickedAt"`
	LastClickedURL string     `gorm:"column:last_clicked_url" json:"lastClickedUrl"`
	RepliedAt      *time.Time `gorm:"column:replied_at" json:"repliedAt"`
	BouncedAt      *time.Time `gorm:"column:bounced_at" json:"bouncedAt"`
	CreatedAt      time.Time  `gorm:"column:created_at" json:"createdAt"`

	RequestID      string `gorm:"column:request_id;index:idx_outbound_email_request,priority:2" json:"requestId"`
	PayloadHash    string `gorm:"column:payload_hash" json:"payloadHash"`
	DispatchStatus string `gorm:"column:dispatch_status" json:"dispatchStatus"`
	DispatchError  string `gorm:"column:dispatch_error" json:"dispatchError"`
	SenderEmail    string `gorm:"column:sender_email" json:"senderEmail"`
}

// OwnerID 也在 (owner_id, request_id) 组合索引里，幂等查重走它。
func (OutboundEmailLog) TableName() string { return "outbound_email_logs" }

// ProspectTouchpoint 映射 prospect_touchpoints 表（外联触点，迁移自 GoodJob）。
//
// 列名与 Node 原库一致（gowork.schema.sql:4860）。发信场景的幂等键是
// (owner_id, prospect_candidate_id, request_id)，requestId 形如 `send:{requestId}`；
// prospect_candidate_id 在 CRM 对象触点里恒为空串。
type ProspectTouchpoint struct {
	ID                  string    `gorm:"column:id;primaryKey" json:"id"`
	TeamID              string    `gorm:"column:team_id" json:"teamId"`
	OwnerID             string    `gorm:"column:owner_id;uniqueIndex:uniq_prospect_touchpoint_request,priority:1" json:"ownerId"`
	ProspectCandidateID string    `gorm:"column:prospect_candidate_id;uniqueIndex:uniq_prospect_touchpoint_request,priority:2" json:"prospectCandidateId"`
	TenantProspectID    string    `gorm:"column:tenant_prospect_id" json:"tenantProspectId"`
	OrganizationID      string    `gorm:"column:organization_id" json:"organizationId"`
	LeadID              string    `gorm:"column:lead_id;index:idx_prospect_touchpoints_lead" json:"leadId"`
	Channel             string    `gorm:"column:channel" json:"channel"`
	Direction           string    `gorm:"column:direction" json:"direction"`
	ContactValue        string    `gorm:"column:contact_value" json:"contactValue"`
	Subject             string    `gorm:"column:subject" json:"subject"`
	Content             string    `gorm:"column:content" json:"content"`
	ReplyClassification string    `gorm:"column:reply_classification" json:"replyClassification"`
	RequestID           string    `gorm:"column:request_id;uniqueIndex:uniq_prospect_touchpoint_request,priority:3" json:"requestId"`
	OccurredAt          time.Time `gorm:"column:occurred_at" json:"occurredAt"`
	CreatedAt           time.Time `gorm:"column:created_at" json:"createdAt"`
	MessageID           string    `gorm:"column:message_id;index:idx_prospect_touchpoints_message" json:"messageId"`
	EventType           string    `gorm:"column:event_type" json:"eventType"`
	CustomerID          string    `gorm:"column:customer_id" json:"customerId"`
}

func (ProspectTouchpoint) TableName() string { return "prospect_touchpoints" }
