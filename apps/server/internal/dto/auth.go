package dto

// LoginRequest 是 POST /api/auth/login 的请求体，与前端保持一致：
// 唯一登录口令入口是密码登录，字段名 email / password。
type LoginRequest struct {
	Email    string `json:"email" binding:"required,min=3,max=180"`
	Password string `json:"password" binding:"required,max=180"`
}

// LoginResponse 是登录成功后的响应体（对应 GoodJob 的 finishCredentialLogin 返回值）。
//
// token 走 body 是为了兼容 Bearer 客户端；浏览器端主要依赖两枚 cookie：
// gj_session（HttpOnly）与 gj_csrf（可读），两者的设置由 handler 完成。
type LoginResponse struct {
	Token     string        `json:"token"`
	CSRFToken string        `json:"csrfToken"`
	User      *UserResponse `json:"user"`
}

// LogoutResult 是 POST /api/auth/logout 的响应体。前端只判断 HTTP 状态。
type LogoutResult struct {
	OK bool `json:"ok"`
}

// MeResult 是 GET /api/auth/me 的响应体：{user: publicUser}。
type MeResult struct {
	User *UserResponse `json:"user"`
}

// ProfileResult 是 GET /api/auth/profile 的响应体：{user: accountUser}。
type ProfileResult struct {
	User *AccountUser `json:"user"`
}

// AccountListResult 是 GET /api/accounts 的响应体：{accounts: accountUser[]}。
type AccountListResult struct {
	Accounts []AccountUser `json:"accounts"`
}
