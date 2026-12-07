package dto

import "time"

// ---- 邮件中心（TODO D5，契约 8e 节）----

// MailAccountItem 是邮件账号的对外形状。密码永不出库。
type MailAccountItem struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Email       string     `json:"email"`
	Enabled     bool       `json:"enabled"`
	InsecureTLS bool       `json:"insecureTLS"`
	HasIMAP     bool       `json:"hasImap"` // 连接参数齐备（含全局回退）才为 true
	HasSMTP     bool       `json:"hasSmtp"`
	LastSyncAt  *time.Time `json:"lastSyncAt,omitempty"`
	LastSyncErr string     `json:"lastSyncErr"`
	CreatedAt   time.Time  `json:"createdAt"`
}

// MailAccountListResp 是账号列表响应。
type MailAccountListResp struct {
	Items []MailAccountItem `json:"items"`
}

// MailSaveAccountReq 是账号设置请求；id 为空表示新建。
type MailSaveAccountReq struct {
	ID           string `json:"id"`
	Name         string `json:"name" binding:"required"`
	Email        string `json:"email" binding:"required,email"`
	Enabled      *bool  `json:"enabled"`
	InsecureTLS  bool   `json:"insecureTLS"` // 自签证书场景跳过证书校验
	IMAPHost     string `json:"imapHost"`
	IMAPPort     int    `json:"imapPort" binding:"omitempty,min=1,max=65535"`
	IMAPUsername string `json:"imapUsername"`
	IMAPPassword string `json:"imapPassword"` // 可选；空 = 保留旧值
	SMTPHost     string `json:"smtpHost"`
	SMTPPort     int    `json:"smtpPort" binding:"omitempty,min=1,max=65535"`
	SMTPUsername string `json:"smtpUsername"`
	SMTPPassword string `json:"smtpPassword"`
}

// MailTriggerResp 是手动触发同步/连通性检查的响应。
type MailTriggerResp struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

// MailTestConnectionReq 是连通性检查请求；全部字段可选——
// 已保存的账号按 id 检查，未保存的草稿按显式连接参数检查。
type MailTestConnectionReq struct {
	ID           string `json:"id"`
	Email        string `json:"email"`
	IMAPHost     string `json:"imapHost"`
	IMAPPort     int    `json:"imapPort"`
	IMAPUsername string `json:"imapUsername"`
	IMAPPassword string `json:"imapPassword"`
	SMTPHost     string `json:"smtpHost"`
	SMTPPort     int    `json:"smtpPort"`
	SMTPUsername string `json:"smtpUsername"`
	SMTPPassword string `json:"smtpPassword"`
}

// MailFolderItem 是文件夹（归一化后）的计数。
type MailFolderItem struct {
	Folder string `json:"folder"`
	Kind   string `json:"kind"`
	Total  int64  `json:"total"`
	Unread int64  `json:"unread"`
}

// MailFoldersResp 是账号文件夹列表响应。
type MailFoldersResp struct {
	Items []MailFolderItem `json:"items"`
}

// MailMessageItem 是邮件列表项（不含正文）。
type MailMessageItem struct {
	ID        string     `json:"id"`
	MailboxID string     `json:"mailboxId"`
	Folder    string     `json:"folder"`
	UID       uint32     `json:"uid"` // IMAP UID；调试与增量核对用
	Kind      string     `json:"kind"`
	Direction string     `json:"direction"`
	Subject   string     `json:"subject"`
	From      string     `json:"from"`
	To        string     `json:"to"`
	Snippet   string     `json:"snippet"`
	Read      bool       `json:"read"`
	HasAttach bool       `json:"hasAttach"`
	Size      int64      `json:"size"`
	EntityID  string     `json:"entityId"`
	SentAt    *time.Time `json:"sentAt,omitempty"`
}

// MailMessageListResp 是邮件列表响应（limit/offset 分页）。
type MailMessageListResp struct {
	Items  []MailMessageItem `json:"items"`
	Total  int               `json:"total"`
	Limit  int               `json:"limit"`
	Offset int               `json:"offset"`
}

// MailMessageDetail 是邮件详情（含截断后的正文）。
type MailMessageDetail struct {
	MailMessageItem
	Body string `json:"body"`
}

// MailListQuery 是邮件列表的查询参数。
type MailListQuery struct {
	MailboxID string
	EntityID  string
	Direction string `binding:"omitempty,oneof=in out"`
	Kind      string `binding:"omitempty,oneof=inbox sent trash junk other"`
	Folder    string
	Keyword   string
	Limit     int `binding:"omitempty,min=1,max=200"`
	Offset    int `binding:"omitempty,min=0"`
}

// MailSendReq 是发件请求；entityId 可选，用于把已发送邮件关联到业务实体。
type MailSendReq struct {
	MailboxID string `json:"mailboxId" binding:"required"`
	To        string `json:"to" binding:"required,email"`
	Subject   string `json:"subject" binding:"required,max=500"`
	Body      string `json:"body" binding:"required,max=100000"`
	EntityID  string `json:"entityId"`
}
