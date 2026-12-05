package handler

import (
	"net/http"
	"time"

	"github.com/go-fuego/fuego"

	"example.com/app/internal/config"
	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/server/middleware"
	"example.com/app/internal/service"
)

// sessionMaxAge 是两枚 cookie 的生命周期，与 JWT 有效期一致（8 小时）。
//
// 写成常量而不是读配置：GoodJob 前端只认这个时长——cookie 过期后浏览器不再带
// gj_session，登录页会重新出现。改它等于改对外行为。
const sessionMaxAge = 8 * time.Hour

// AuthHandler 处理登录、登出、当前身份查询与账号目录。
type AuthHandler struct {
	auth  service.AuthService
	users service.UserService
	// secure 决定 cookie 是否带 Secure 属性：生产必须为 true（只走 HTTPS），
	// 开发环境为 false，否则浏览器不会在 http://localhost 上回传 cookie。
	secure bool
}

// NewAuthHandler 构造鉴权 handler。
func NewAuthHandler(auth service.AuthService, users service.UserService, cfg *config.Config) *AuthHandler {
	return &AuthHandler{auth: auth, users: users, secure: cfg.IsProd()}
}

// Login 处理 POST /api/auth/login。
//
// 成功时把令牌同时写进响应体与两枚 cookie：
//   - gj_session：HttpOnly，JS 读不到，浏览器自动随请求携带；
//   - gj_csrf：非 HttpOnly，前端读出来放进 x-csrf-token 头。
//
// 前端 loginWithPassword 只需要 body 里的 user 与 csrfToken，token 给 Bearer 客户端用。
func (h *AuthHandler) Login(
	c fuego.ContextWithBody[dto.LoginRequest],
) (*dto.LoginResponse, error) {
	req, err := readBody(c)
	if err != nil {
		return nil, err
	}

	res, err := h.auth.Login(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}

	// LoginResponse.Token 与 CSRF 写进 cookie，body 仍照常返回给需要它的消费方。
	h.writeSessionCookies(c.Response(), res.Token, res.CSRFToken)
	return res, nil
}

// Logout 处理 POST /api/auth/logout：清掉两枚 cookie 并失效服务端会话。
//
// 前端只判断状态码，body 固定返回 {ok:true}。
// 路由上挂了鉴权中间件：令牌无效时到不了这里（上面直接 401，cookie 也一并被清）。
func (h *AuthHandler) Logout(c fuego.ContextNoBody) (dto.LogoutResult, error) {
	p, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.LogoutResult{}, errs.ErrUnauthorized
	}

	if err := h.auth.Logout(c.Request().Context(), p.TokenID); err != nil {
		return dto.LogoutResult{}, err
	}
	h.clearSessionCookies(c.Response())
	return dto.LogoutResult{OK: true}, nil
}

// Me 处理 GET /api/auth/me：返回当前登录用户的 publicUser 形状。
//
// 前端启动时用它与 IAM 快照一起判断登录态；user 来自鉴权链路已装配好的 Principal。
func (h *AuthHandler) Me(c fuego.ContextNoBody) (dto.MeResult, error) {
	p, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.MeResult{}, errs.ErrUnauthorized
	}
	return dto.MeResult{User: p.User}, nil
}

// Profile 处理 GET /api/auth/profile：返回带账号状态的 accountUser。
//
// 与 Me 的区别是多出 status / expiresAt / expired / daysLeft，前端「账号页」用它。
func (h *AuthHandler) Profile(c fuego.ContextNoBody) (dto.ProfileResult, error) {
	p, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.ProfileResult{}, errs.ErrUnauthorized
	}

	accounts, err := h.users.ListAccounts(c.Request().Context())
	if err != nil {
		return dto.ProfileResult{}, err
	}
	for i := range accounts {
		if accounts[i].ID == p.UserID {
			return dto.ProfileResult{User: &accounts[i]}, nil
		}
	}
	return dto.ProfileResult{}, errs.ErrNotFound
}

// Accounts 处理 GET /api/accounts：账号目录，形状是 {accounts: accountUser[]}。
func (h *AuthHandler) Accounts(c fuego.ContextNoBody) (dto.AccountListResult, error) {
	accounts, err := h.users.ListAccounts(c.Request().Context())
	if err != nil {
		return dto.AccountListResult{}, err
	}
	if accounts == nil {
		accounts = []dto.AccountUser{}
	}
	return dto.AccountListResult{Accounts: accounts}, nil
}

// writeSessionCookies 写入 gj_session 与 gj_csrf。
func (h *AuthHandler) writeSessionCookies(res http.ResponseWriter, token, csrf string) {
	http.SetCookie(res, h.cookie(middleware.SessionCookieName, token, true))
	http.SetCookie(res, h.cookie(middleware.CSRFCookieName, csrf, false))
}

// clearSessionCookies 让两枚 cookie 立刻过期。
func (h *AuthHandler) clearSessionCookies(res http.ResponseWriter) {
	expired := h.cookie(middleware.SessionCookieName, "", true)
	expired.MaxAge = -1
	expired.Expires = time.Unix(0, 0)
	http.SetCookie(res, expired)

	expiredCSRF := h.cookie(middleware.CSRFCookieName, "", false)
	expiredCSRF.MaxAge = -1
	expiredCSRF.Expires = time.Unix(0, 0)
	http.SetCookie(res, expiredCSRF)
}

// cookie 按 GoodJob 的约定构造一枚 cookie：path "/"、SameSite=Strict、Secure 由环境决定。
func (h *AuthHandler) cookie(name, value string, httpOnly bool) *http.Cookie {
	return &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		MaxAge:   int(sessionMaxAge.Seconds()),
		HttpOnly: httpOnly,
		Secure:   h.secure,
		SameSite: http.SameSiteStrictMode,
	}
}
