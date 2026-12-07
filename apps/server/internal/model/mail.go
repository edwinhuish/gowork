// Package model 里的邮件中心三张表（TODO D5）：mail_center_accounts、
// mail_messages、mail_sync_state。对外形状见 docs/contracts/api.md 8e 节。
package model

import "time"

// MailAccount 映射 mail_center_accounts 表：一个团队一条邮件账号配置。
//
// 连接参数允许为空：为空时回退到进程级 mail.imap / mail.smtp 配置段
// （见 config.Mail），都没有的话该账号的所有 IMAP/SMTP 操作返回 503。
type MailAccount struct {
	ID     string `gorm:"column:id;primaryKey" json:"id"`
	TeamID string `gorm:"column:team_id;index" json:"teamId"`
	// OwnerID 是配置发起人（审计字段，不参与可见性——账号是团队共享配置）。
	OwnerID string `gorm:"column:owner_id" json:"ownerId"`
	// Name 是给前端展示的账号别名。
	Name string `gorm:"column:name" json:"name"`
	// Email 是该账号的收发件地址（也是 SMTP 信封 From 的缺省值）。
	Email string `gorm:"column:email" json:"email"`

	// IMAP 连接参数；Host 为空回退全局配置。
	IMAPHost     string `gorm:"column:imap_host" json:"imapHost"`
	IMAPPort     int    `gorm:"column:imap_port" json:"imapPort"`
	IMAPUsername string `gorm:"column:imap_username" json:"imapUsername"`
	IMAPPassword string `gorm:"column:imap_password" json:"-"` // 永不出库

	// SMTP 连接参数；Host 为空回退全局配置。
	SMTPHost     string `gorm:"column:smtp_host" json:"smtpHost"`
	SMTPPort     int    `gorm:"column:smtp_port" json:"smtpPort"`
	SMTPUsername string `gorm:"column:smtp_username" json:"smtpUsername"`
	SMTPPassword string `gorm:"column:smtp_password" json:"-"`

	// InsecureTLS 跳过 TLS 证书校验：自签证书 / 内网邮件服务器场景。
	// 生产默认 false；打开只放宽证书链校验，仍走加密通道。
	InsecureTLS bool `gorm:"column:insecure_tls" json:"insecureTLS"`

	// Enabled 关掉后不参与定时同步；手动触发也拒绝（400）。
	Enabled bool `gorm:"column:enabled" json:"enabled"`

	LastSyncAt  *time.Time `gorm:"column:last_sync_at" json:"lastSyncAt,omitempty"`
	LastSyncErr string     `gorm:"column:last_sync_err" json:"lastSyncErr"`
	CreatedAt   time.Time  `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt   time.Time  `gorm:"column:updated_at" json:"updatedAt"`
}

// TableName 固定表名。
func (MailAccount) TableName() string { return "mail_center_accounts" }

// MailMessage 映射 mail_messages 表：同步落库的邮件。
//
// 唯一键 (mailbox_id, folder, uid)：同账号同文件夹同 UID 恒是同一封邮件，
// 同步是幂等 upsert。mailbox_id 指向 mail_center_accounts.id。
// folder 存 IMAP 文件夹原始名（如 INBOX / Sent）；kind 是归一化类别
// （inbox/sent/trash/junk/other），归一化规则见 service/mail_sync.go。
type MailMessage struct {
	ID string `gorm:"column:id;primaryKey" json:"id"`

	MailboxID string `gorm:"column:mailbox_id;index:idx_mail_msg_unique,priority:1" json:"mailboxId"`
	Folder    string `gorm:"column:folder;index:idx_mail_msg_unique,priority:2" json:"folder"`
	UID       uint32 `gorm:"column:uid;index:idx_mail_msg_unique,priority:3" json:"uid"`

	// Kind 是归一化文件夹类别：inbox | sent | trash | junk | other。
	Kind string `gorm:"column:kind;index" json:"kind"`
	// Direction 是业务方向：in（收件）/ out（发件，kind=sent 或库内标记）。
	Direction string `gorm:"column:direction" json:"direction"`

	MessageID string     `gorm:"column:message_id" json:"messageId"`
	Subject   string     `gorm:"column:subject" json:"subject"`
	FromAddr  string     `gorm:"column:from_addr" json:"fromAddr"`
	ToAddr    string     `gorm:"column:to_addr" json:"toAddr"` // 逗号分隔
	Snippet   string     `gorm:"column:snippet" json:"snippet"`
	Body      string     `gorm:"column:body" json:"body"` // 截断后的纯文本正文
	Size      int64      `gorm:"column:size" json:"size"`
	Read      bool       `gorm:"column:read" json:"read"`
	HasAttach bool       `gorm:"column:has_attach" json:"hasAttach"`
	SentAt    *time.Time `gorm:"column:sent_at" json:"sentAt,omitempty"`

	OwnerID  string `gorm:"column:owner_id" json:"ownerId"` // 同步发起人，用于可见性兜底
	TeamID   string `gorm:"column:team_id;index" json:"teamId"`
	EntityID string `gorm:"column:entity_id;index" json:"entityId"` // 关联业务实体（线索/客户等）
	// CreatedAt 供 upsert 区分「新写」与「更新」时保留原值。
	CreatedAt time.Time `gorm:"column:created_at" json:"createdAt"`
	// UpdatedAt 供 upsert 更新已有行时刷新。
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

// TableName 固定表名。
func (MailMessage) TableName() string { return "mail_messages" }

// MailSyncState 映射 mail_sync_state 表：每账号每文件夹一行同步游标。
//
// 增量语义（Go 侧方案，与 Node 不做历史兼容）：
//   - 游标 = HighestUID + UIDValidity。同步时先 STATUS 取 UIDVALIDITY：
//     与游标一致 → 只拉 UID > HighestUID 的增量；变化 → 清空该文件夹全部
//     已存邮件并全量重拉（UID 在 UIDVALIDITY 变化后不再可比）。
//   - folder 为空的行不产生（每文件夹一行）。
type MailSyncState struct {
	MailboxID string `gorm:"column:mailbox_id;primaryKey:1" json:"mailboxId"`
	Folder    string `gorm:"column:folder;primaryKey:2" json:"folder"`
	// UIDValidity 是上次同步时该文件夹的 UIDVALIDITY。
	UIDValidity uint32 `gorm:"column:uid_validity" json:"uidValidity"`
	// HighestUID 是已同步过的最大 UID。
	HighestUID uint32    `gorm:"column:highest_uid" json:"highestUid"`
	LastSyncAt time.Time `gorm:"column:last_sync_at" json:"lastSyncAt"`
}

// TableName 固定表名。
func (MailSyncState) TableName() string { return "mail_sync_state" }

// 邮件方向的字面量。direction 取值：in（收）/ out（发）。
const (
	MailDirectionIn  = "in"
	MailDirectionOut = "out"
)

// 邮件文件夹归一化类别。归一化规则：RFC 6154 special-use 属性优先
// （\Sent→sent、\Trash→trash、\Junk→junk），其次按名字常见拼写匹配，
// 都不中归 other；INBOX 恒为 inbox。
const (
	MailKindInbox = "inbox"
	MailKindSent  = "sent"
	MailKindTrash = "trash"
	MailKindJunk  = "junk"
	MailKindOther = "other"
)
