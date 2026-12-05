package dto

// UserResponse 是「当前登录用户」的对外形状（对应 GoodJob 契约里的 publicUser）。
//
// 登录响应里的 user、GET /api/auth/me、GET /api/auth/profile 都用它。字段命名是
// camelCase，与前端 apps/web/src/modules/models.ts 的 User 一致，不是随意挑的风格。
//
// 密码类列永远不出现在这里，只以 has* 布尔告知「是否已配置」。
// 指针字段（*string / *int / *bool）代表「库里可能为 NULL」，nil 时序列化为 null，
// 与前端可选字段（?）兼容。
type UserResponse struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
	Role  string `json:"role"`
	// TeamID 是所属团队（users.team_id）。
	TeamID string `json:"teamId"`
	Avatar string `json:"avatar"`
	// AuthVersion 参与会话失效判断，前端只读不写。
	AuthVersion int `json:"authVersion"`

	// IAM 三字段由鉴权中间件异步填好（profile / me 时非空），登录响应里可能是 nil。
	IamRoleNames   []string            `json:"iamRoleNames,omitempty"`
	IamSource      string              `json:"iamSource,omitempty"`
	IamPermissions map[string][]string `json:"iamPermissions,omitempty"`

	OutboundEmail     string `json:"outboundEmail"`
	EmailSenderName   string `json:"emailSenderName"`
	EmailSignature    string `json:"emailSignature"`
	SmtpHost          string `json:"smtpHost"`
	SmtpPort          *int   `json:"smtpPort"`
	SmtpSecure        *bool  `json:"smtpSecure"`
	SmtpUser          string `json:"smtpUser"`
	HasSmtpPassword   bool   `json:"hasSmtpPassword"`
	ImapHost          string `json:"imapHost"`
	ImapPort          *int   `json:"imapPort"`
	ImapSecure        *bool  `json:"imapSecure"`
	ImapUser          string `json:"imapUser"`
	HasImapPassword   bool   `json:"hasImapPassword"`
	DkimDomain        string `json:"dkimDomain"`
	DkimSelector      string `json:"dkimSelector"`
	HasDkimPrivateKey bool   `json:"hasDkimPrivateKey"`

	InboundSyncEnabled    bool    `json:"inboundSyncEnabled"`
	LastInboundSyncAt     *string `json:"lastInboundSyncAt"`
	LastInboundSyncStatus string  `json:"lastInboundSyncStatus"`
	LastInboundSyncError  string  `json:"lastInboundSyncError"`

	LastDevelopmentEmailAt      *string `json:"lastDevelopmentEmailAt"`
	LastDevelopmentEmailTo      string  `json:"lastDevelopmentEmailTo"`
	LastDevelopmentEmailSubject string  `json:"lastDevelopmentEmailSubject"`

	Theme string `json:"theme"`
}

// AccountUser 是「账号管理列表」里的一行（对应 GoodJob 的 accountUser）。
//
// 它在 UserResponse 基础上多四个字段：status（原始列）、expiresAt（原始字符串）、
// expired（是否已过期）、daysLeft（剩余天数，未设有效期时为 null）。
// 注意 expiresAt 在这里是字符串而不是 UserResponse 那样的可选字符串：
// GoodJob 原样透出 users.expires_at，可能为 null。
type AccountUser struct {
	UserResponse
	Status    string  `json:"status"`
	ExpiresAt *string `json:"expiresAt"`
	Expired   bool    `json:"expired"`
	DaysLeft  *int    `json:"daysLeft"`
}
