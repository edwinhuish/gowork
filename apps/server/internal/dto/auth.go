package dto

// LoginRequest 是登录入参。
//
// 登录标识是邮箱（users.email），长度上限与库里的 varchar(180) 对齐；
// 不校验密码最短长度：密码强度属于注册/改密规则，搬到登录上会让存量账号
// （导入的、历史短密码）永远登不上。保留上限，避免把超长串喂给 scrypt。
type LoginRequest struct {
	Email    string `json:"email" binding:"required,min=3,max=180"`
	Password string `json:"password" binding:"required,max=180"`
}

// UserInfo 是可以对外返回的账号信息（永不包含密码）。
type UserInfo struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
	Role  string `json:"role"`
	// Status 是真实列上的状态串（active / disabled），不是布尔开关。
	Status string `json:"status"`
}

// LoginResponse 是登录成功的响应体。
type LoginResponse struct {
	Token     string    `json:"token"`
	ExpiresAt int64     `json:"expires_at"` // Unix 秒
	User      *UserInfo `json:"user"`
}

// LogoutResult 是登出成功的响应体。
type LogoutResult struct {
	LoggedOut bool `json:"logged_out"`
}
