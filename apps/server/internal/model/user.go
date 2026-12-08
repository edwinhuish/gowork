package model

import "time"

// 用户状态取值（users.status）。
const (
	UserStatusActive   = "active"
	UserStatusDisabled = "disabled"
)

// User 映射 users 表。列与 apps/server/gowork.schema.sql 的 users 定义一一对应。
//
// 密码类列（password_hash / smtp_password / imap_password / dkim_private_key）
// 打上 json:"-"，永远不进入任何响应；对外只给 has* 布尔（在 service 层算）。
type User struct {
	ID           string     `gorm:"column:id;primaryKey" json:"id"`
	Name         string     `gorm:"column:name" json:"name"`
	Email        string     `gorm:"column:email" json:"email"`
	PasswordHash string     `gorm:"column:password_hash" json:"-"`
	Role         string     `gorm:"column:role" json:"role"`
	TeamID       string     `gorm:"column:team_id" json:"teamId"`
	Avatar       *string    `gorm:"column:avatar" json:"avatar"`
	Status       string     `gorm:"column:status" json:"status"`
	AuthVersion  int        `gorm:"column:auth_version" json:"authVersion"`
	ExpiresAt    *time.Time `gorm:"column:expires_at" json:"expiresAt"`

	OutboundEmail   string  `gorm:"column:outbound_email" json:"outboundEmail"`
	EmailSenderName string  `gorm:"column:email_sender_name" json:"emailSenderName"`
	EmailSignature  *string `gorm:"column:email_signature" json:"emailSignature"`

	SmtpHost     string  `gorm:"column:smtp_host" json:"smtpHost"`
	SmtpPort     *int    `gorm:"column:smtp_port" json:"smtpPort"`
	SmtpSecure   *bool   `gorm:"column:smtp_secure" json:"smtpSecure"`
	SmtpUser     string  `gorm:"column:smtp_user" json:"smtpUser"`
	SmtpPassword *string `gorm:"column:smtp_password" json:"-"`

	ImapHost     string  `gorm:"column:imap_host" json:"imapHost"`
	ImapPort     *int    `gorm:"column:imap_port" json:"imapPort"`
	ImapSecure   *bool   `gorm:"column:imap_secure" json:"imapSecure"`
	ImapUser     string  `gorm:"column:imap_user" json:"imapUser"`
	ImapPassword *string `gorm:"column:imap_password" json:"-"`

	DkimDomain     string  `gorm:"column:dkim_domain" json:"dkimDomain"`
	DkimSelector   string  `gorm:"column:dkim_selector" json:"dkimSelector"`
	DkimPrivateKey *string `gorm:"column:dkim_private_key" json:"-"`

	InboundSyncEnabled    bool       `gorm:"column:inbound_sync_enabled" json:"inboundSyncEnabled"`
	LastInboundSyncAt     *time.Time `gorm:"column:last_inbound_sync_at" json:"lastInboundSyncAt"`
	LastInboundSyncStatus string     `gorm:"column:last_inbound_sync_status" json:"lastInboundSyncStatus"`
	LastInboundSyncError  *string    `gorm:"column:last_inbound_sync_error" json:"lastInboundSyncError"`
	LastInboundUID        int64      `gorm:"column:last_inbound_uid" json:"lastInboundUid"`
	InboundUIDValidity    string     `gorm:"column:inbound_uid_validity" json:"inboundUidValidity"`

	LastDevelopmentEmailAt      *time.Time `gorm:"column:last_development_email_at" json:"lastDevelopmentEmailAt"`
	LastDevelopmentEmailTo      string     `gorm:"column:last_development_email_to" json:"lastDevelopmentEmailTo"`
	LastDevelopmentEmailSubject string     `gorm:"column:last_development_email_subject" json:"lastDevelopmentEmailSubject"`

	Theme string `gorm:"column:theme" json:"theme"`

	// ReportNote 是经营快照（TODO D1）的个人备注；仅内部读写，不对外输出。
	ReportNote string `gorm:"column:report_note" json:"-"`

	CreatedAt time.Time `gorm:"column:created_at" json:"createdAt"`
}

// TableName 固定表名，避免 GORM 复数化推导带来歧义。
func (User) TableName() string { return "users" }

// IsActive 判断账号是否处于可用状态。
func (u *User) IsActive() bool { return u.Status == UserStatusActive }

// IsExpired 判断账号是否已过有效期；expires_at 为空视为永不过期。
func (u *User) IsExpired(now time.Time) bool {
	return u.ExpiresAt != nil && u.ExpiresAt.Before(now)
}
