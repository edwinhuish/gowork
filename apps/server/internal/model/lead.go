package model

import "time"

// Lead 映射 leads 表（迁移自 GoodJob，表名与列名沿用 Node 原库）。
//
// 与 Customer 一样，列只在 Node 侧 create/alter 时演进，这里不负责建表；
// created_at 由数据库默认值填充。默认值（intent=中、stage=新线索、status=new、
// source_type=outbound、source_channel=manual）与 Node 建表一致，但 Node 读库时
// 对空串/空值仍逐列兜底，映射到 dto 时按同样规则补齐（见 service/lead.go）。
type Lead struct {
	ID      string `gorm:"column:id;primaryKey" json:"id"`
	Company string `gorm:"column:company" json:"company"`
	Contact string `gorm:"column:contact" json:"contact"`
	Country string `gorm:"column:country" json:"country"`
	Email   string `gorm:"column:email" json:"email"`
	Phone   string `gorm:"column:phone" json:"phone"`
	Wechat  string `gorm:"column:wechat" json:"wechat"`
	Source  string `gorm:"column:source" json:"source"`

	Intent string `gorm:"column:intent" json:"intent"`
	Stage  string `gorm:"column:stage" json:"stage"`
	Status string `gorm:"column:status" json:"status"`

	OwnerID string `gorm:"column:owner_id" json:"ownerId"`
	TeamID  string `gorm:"column:team_id" json:"teamId"`

	EstimatedAmount float64 `gorm:"column:estimated_amount" json:"estimatedAmount"`
	NextFollowAt    string  `gorm:"column:next_follow_at" json:"nextFollowAt"`
	LastActivityAt  string  `gorm:"column:last_activity_at" json:"lastActivityAt"`
	Remark          string  `gorm:"column:remark" json:"remark"`
	InquiryContent  string  `gorm:"column:inquiry_content" json:"inquiryContent"`

	ConvertedCustomerID string `gorm:"column:converted_customer_id" json:"convertedCustomerId"`
	ConvertedDealID     string `gorm:"column:converted_deal_id" json:"convertedDealId"`

	// 来源追踪：Node 侧是 ensureColumn 补的列，旧库可能缺列但默认值为空串。
	SourceType     string `gorm:"column:source_type" json:"sourceType"`
	SourceChannel  string `gorm:"column:source_channel" json:"sourceChannel"`
	SourceCampaign string `gorm:"column:source_campaign" json:"sourceCampaign"`
	ExternalID     string `gorm:"column:external_id" json:"externalId"`
	SourceURL      string `gorm:"column:source_url" json:"sourceUrl"`

	// 最近一次客户邮件回复时间（IMAP 监听自动写入）。Node 里为空时是 undefined，
	// 这里用指针保持「没有该键」的语义。
	LastEmailReplyAt *string `gorm:"column:last_email_reply_at" json:"lastEmailReplyAt,omitempty"`

	// 回收站相关：deleted_at 非空即已进回收站。Node 里 deletedAt/purgeAt/assignedAt
	// 有值时才序列化成 ISO 字符串，这里都用指针。
	DeletedAt          *time.Time `gorm:"column:deleted_at" json:"deletedAt"`
	DeletedReason      string     `gorm:"column:deleted_reason" json:"deletedReason"`
	DeletedBy          string     `gorm:"column:deleted_by" json:"deletedBy"`
	PurgeAt            *time.Time `gorm:"column:purge_at" json:"purgeAt"`
	StatusBeforeDelete *string    `gorm:"column:status_before_delete" json:"statusBeforeDelete,omitempty"`

	// 线索指派：只保留最近一次指派，完整改派历史在 lead_activities。
	AssignedBy     string     `gorm:"column:assigned_by" json:"assignedBy"`
	AssignedAt     *time.Time `gorm:"column:assigned_at" json:"assignedAt"`
	AssignmentFrom string     `gorm:"column:assignment_from" json:"assignmentFrom"`
	AssignmentNote string     `gorm:"column:assignment_note" json:"assignmentNote"`

	CreatedAt time.Time `gorm:"column:created_at" json:"createdAt"`
}

// TableName 固定表名：Node 原库用的是复数 leads。
func (Lead) TableName() string { return "leads" }

// IsDeleted 判断线索是否已进回收站。
func (l *Lead) IsDeleted() bool { return l.DeletedAt != nil }
