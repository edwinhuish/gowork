package middleware

import (
	"crypto/subtle"
	"net/http"
	"slices"
	"strings"
	"time"

	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/pkg/response"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// Cookie 名与请求头名，与 GoodJob 前端约定一致（apps/web/src/modules/ui.ts
// 从 gj_csrf 读取并写入 x-csrf-token；登录时由后端写入 gj_session / gj_csrf）。
const (
	SessionCookieName = "gj_session"
	CSRFCookieName    = "gj_csrf"
	CSRFHeaderName    = "x-csrf-token"
)

// errCSRF 是 CSRF 校验失败的统一响应。
var errCSRF = errs.New(http.StatusForbidden, "安全校验失败，请刷新页面后重试")

// Auth 校验登录令牌，并把登录身份注入上下文。
//
// 令牌来源：Bearer 头优先，其次 gj_session cookie。cookie 来源还要额外校验 CSRF：
// 浏览器会自动带上 cookie，若不校验，任意站点发一个表单就能以用户身份改数据；
// Bearer 头不会被浏览器自动附加，因此不需要 CSRF。
//
// 本包只做「验证 + 注入」两件事：key 与类型都在 ctxs（ctxs.WithActor / ctxs.ActorFrom），
// 中间件不定义 key、也不提供读取函数。
func Auth(auth service.AuthService) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, source := extractToken(r)
			if token == "" {
				response.Fail(w, nil, ctxs.RequestInfo(r), errs.ErrUnauthorized)
				return
			}

			p, err := auth.Verify(r.Context(), token)
			if err != nil {
				response.Fail(w, nil, ctxs.RequestInfo(r), err)
				return
			}
			p.RawToken = token

			// cookie 来源且是写方法时校验 CSRF：读方法（GET/HEAD/OPTIONS）不改状态，不必阻断。
			if source == tokenSourceCookie && isUnsafeMethod(r.Method) && !csrfValid(r) {
				// CSRF 校验失败强制返回新的 gj_session：当前会话缓存里的令牌必然是
				// 前端没跟上的那份（页面太旧或换了标签页），发一枚新的让下一次请求能成功。
				http.SetCookie(w, sessionCookie(p.RawToken))
				response.Fail(w, nil, ctxs.RequestInfo(r), errCSRF)
				return
			}

			next.ServeHTTP(w, r.WithContext(ctxs.WithActor(r.Context(), p)))
		})
	}
}

// RequireAuth 是 Auth 的别名，语义更直白地表示「必须是登录用户」。
// 路由表里区分「登录即可」与「需登录」时用同一实现，避免两套鉴权逻辑。
func RequireAuth(auth service.AuthService) func(http.Handler) http.Handler {
	return Auth(auth)
}

// RequireAdmin 在 Auth 之后使用，限制仅管理员可访问。
//
// 权限判断放在中间件而不是 handler 里：加一条同类接口时，
// 忘了包这一层会立刻从代码审查与「无令牌应 401」的用例里看出来。
func RequireAdmin() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := ctxs.ActorFrom(r.Context())
			if !ok {
				response.Fail(w, nil, ctxs.RequestInfo(r), errs.ErrUnauthorized)
				return
			}
			if !p.IsAdmin() {
				response.Fail(w, nil, ctxs.RequestInfo(r), errs.ErrForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// 令牌来源。
const (
	tokenSourceHeader = "header"
	tokenSourceCookie = "cookie"
)

// extractToken 按「Bearer 头优先，cookie 兜底」取值，并返回来源。
//
// Bearer 优先是为了兼容以脚本 / 服务调用为主的客户端；浏览器端不发 Authorization 头，
// 自然落到 cookie 分支。
func extractToken(r *http.Request) (token string, source string) {
	// auth-scheme 大小写不敏感（RFC 7235）：只认 "Bearer " 会把 "bearer xxx"
	// 判成未登录，而这类写法在各类 SDK 与代理里都出现过。
	scheme, tok, ok := strings.Cut(strings.TrimSpace(r.Header.Get("Authorization")), " ")
	if ok && strings.EqualFold(scheme, "Bearer") && strings.TrimSpace(tok) != "" {
		return strings.TrimSpace(tok), tokenSourceHeader
	}

	if c, err := r.Cookie(SessionCookieName); err == nil && c.Value != "" {
		return c.Value, tokenSourceCookie
	}
	return "", ""
}

// sessionCookie 构造一枚 gj_session：HttpOnly、Path=/、SameSite=Strict、8 小时。
//
// 与 handler 登录时下发的那枚必须一致（名字、路径、属性），否则 CSRF 失败后的
// 重新下发会写出一个前端认不出的 cookie。Secure 由 TLS 决定的部署差异留着：
// 这里在开发环境用不到（CSRF 失败只在浏览器场景发生，浏览器端要求 Secure 为 true
// 才能覆盖已有的 Secure cookie），生产由反代补 Secure，故此处置 false 并以 SameSite 兜底。
func sessionCookie(token string) *http.Cookie {
	return &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int((8 * time.Hour).Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	}
}

// isUnsafeMethod 报告该方法是否会改变服务端状态（需要 CSRF 保护）。
func isUnsafeMethod(method string) bool {
	return !slices.Contains([]string{http.MethodGet, http.MethodHead, http.MethodOptions}, method)
}

// csrfValid 比较 gj_csrf cookie 与 x-csrf-token 头：长度相等且内容一致。
//
// 用常数时间比较：虽然这里泄露的是 CSRF 令牌而不是密码，但同样的写法在两处不一致，
// 将来复制粘贴到密码比对处就是隐患。
func csrfValid(r *http.Request) bool {
	cookie, err := r.Cookie(CSRFCookieName)
	if err != nil || cookie.Value == "" {
		return false
	}
	header := r.Header.Get(CSRFHeaderName)
	if header == "" || len(header) != len(cookie.Value) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(header), []byte(cookie.Value)) == 1
}
