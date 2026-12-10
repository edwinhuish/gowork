// Package server 负责组装 Fuego 引擎、路由表与中间件链。
//
// 路由集中在这一处定义，方便一眼看清 API 全貌；handler 本身不关心自己被挂在哪个路径下。
// 每注册一条路由，OpenAPI 文档里就同步多出一条：契约与路由是同一个动作，
// 不存在「代码里加了接口、文档忘了改」这种中间状态。
package server

import (
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/go-fuego/fuego"

	"example.com/app/internal/config"
	"example.com/app/internal/handler"
	"example.com/app/internal/infra/cache"
	"example.com/app/internal/pkg/response"
	"example.com/app/internal/server/middleware"
	"example.com/app/internal/service"
)

// Handlers 汇总所有 HTTP handler，由 bootstrap 注入。
//
// 显式字段而不是 map 或反射：少一个 handler 编译期就会报错，
// 而 map 要等到运行到那条路由才发现是 nil。
type Handlers struct {
	Auth               *handler.AuthHandler
	Iam                *handler.IamHandler
	Customer           *handler.CustomerHandler
	Supplier           *handler.SupplierHandler
	Lead               *handler.LeadHandler
	Deal               *handler.DealHandler
	Todo               *handler.TodoHandler
	Memo               *handler.MemoHandler
	PlanTask           *handler.PlanTaskHandler
	PlanTemplate       *handler.PlanTemplateHandler
	Peer               *handler.PeerHandler
	Competitor         *handler.CompetitorHandler
	CaseStudy          *handler.CaseStudyHandler
	Problem            *handler.ProblemHandler
	Product            *handler.ProductHandler
	Shipment           *handler.ShipmentHandler
	Commission         *handler.CommissionHandler
	Reminder           *handler.ReminderHandler
	ProspectAssignee   *handler.ProspectAssigneeHandler
	TradeDocument      *handler.TradeDocumentHandler
	Exam               *handler.ExamHandler
	Dashboard          *handler.DashboardHandler
	Report             *handler.ReportHandler
	WecomMessage       *handler.WecomMessageHandler
	AiConfig           *handler.AiConfigHandler
	OcrJob             *handler.OcrJobHandler
	KnowledgeAsset     *handler.KnowledgeAssetHandler
	WebsiteOpportunity *handler.WebsiteOpportunityHandler
	Order              *handler.OrderHandler
	IamMgmt            *handler.IamMgmtHandler
	// Platform 是平台管理面端点组（/api/platform/v1/*，TODO F1）。
	Platform *handler.PlatformHandler
	Approval *handler.ApprovalHandler
	// Mail 是邮件中心端点组（/api/mail-center/...，TODO D5）；nil 表示不挂载
	//（测试环境可省）。全部纯 JSON，走 Fuego 常规链。
	Mail *handler.MailHandler
	// Plugins 是插件宿主的 /x/ 入口；nil 表示宿主未启用（配置没给插件目录）。
	// 它不走 Fuego：插件路由段（/x/<plugin>/...）语义特殊——未启用 / 未隔离 /
	// 静态文件 / httpProxy 反代，挂进 OpenAPI 只会误导，见 apps/server/docs/plugins.md。
	// 注意：新前缀是 /x/，与已废弃的旧段 /api/x/<plugin>/... 无关。
	Plugins http.Handler
	// Files 是文件中心的流式/二进制端点组（/api/files/...）；nil 表示不挂载
	// （测试环境可省）。分片上传是二进制请求体、下载是 Range 字节流，都不走
	// Fuego（序列化钩子只认识 JSON，见 internal/server/file.go）。
	// 鉴权由装配处单独包 middleware.Auth，与业务接口同一套 Bearer/cookie 口径；
	// PUT 分片与 GET 下载（大文件续传）都在旁路链上，绕开 RequestTimeout。
	Files http.Handler
	// SSE 是事件流的流式端点（/api/events/stream）；nil 表示不挂载（测试环境可省）。
	// 它不走 Fuego（序列化钩子只认识 JSON，见 internal/server/sse.go），
	// 鉴权由装配处单独包 middleware.Auth，与业务接口同一套 Bearer/cookie 口径。
	SSE http.Handler
	// CustomsExport 是报关资料 Excel 导出的下载端点（POST /api/customs-documents/export）；
	// nil 表示不挂载（测试环境可省）。响应体是 xlsx 字节流，同样不走 Fuego，
	// 见 internal/server/customs_export.go。
	CustomsExport http.Handler
}

const (
	// bodyLimitBytes 是单个请求体的兜底上限。取 8MB：普通 JSON 接口远用不到，
	// 而它挡住的是「几 GB 的 POST 把内存吃光」这类请求。
	bodyLimitBytes = 8 << 20

	// requestTimeout 是单个请求的处理上限。
	// 卡住时早点返回 504，比让浏览器转到超时更好查——日志里会留下带 request_id 的记录。
	requestTimeout = 30 * time.Second

	// loginRateLimit / loginRateWindow 是登录接口按调用方 IP 的限流窗口。
	// 取 20 次/分钟：正常人手误远达不到，而每次登录要跑一次 bcrypt（约 60ms），
	// 20 次意味着单个 IP 每分钟最多消耗约 1.2s CPU。
	loginRateLimit  int64 = 20
	loginRateWindow       = time.Minute

	// securitySchemeSession 是 spec 里鉴权方案的键名，路由与组件必须用同一个。
	// 真实鉴权走 gj_session cookie（浏览器自动携带），Bearer 头作为兼容保留，
	// 但文档里只描述 cookie 这一条——它才是页面实际用的方式。
	securitySchemeSession = "sessionCookie"
)

// Server 是 HTTP 层的成品：路由已注册、中间件已串好，对外只暴露 Handler()。
//
// 刻意不把 *fuego.Server 传出去：能拿到它就等于能绕过这里再注册一条路由，
// 而那条路由不会有 OpenAPI 描述——「完全 code-first」的那点保证就破了。
type Server struct {
	fg      *fuego.Server
	handler http.Handler
}

// Handler 返回可直接交给 http.Server 的处理器。
func (s *Server) Handler() http.Handler { return s.handler }

// New 构建整套 HTTP 层。
//
// version 只用于文档里的版本号，与二进制自己的 -version 同源。
func New(
	cfg *config.Config, log *slog.Logger, auth service.AuthService,
	limiter middleware.Limiter, cache cache.Cache, h Handlers, version string,
) *Server {
	fg := newFuegoServer(cfg, log, version)

	registerRoutes(fg, log, h, auth, limiter, cache, cfg)

	// 文档路由最后注册：它自己也是两条路由，先注册会让它们排在业务路由之前，
	// 出问题时不容易判断「文档是不是把业务路由盖住了」。
	fg.RegisterOpenAPIRoutes(fg)

	// 注册完才有完整的路径表，文档修补只能在这里做：
	// 失败响应统一成 {message, code}，与 pkg/response.ErrorBody 一致。
	spec := fg.OpenAPI.Description()
	sanitizeErrorResponses(spec)

	// 兜底处理器直接挂在 mux 上，不走 Fuego：它是基础设施而不是业务接口，
	// 不该出现在文档里，也不该占用一个 operation。注册顺序放在最后，是为了
	// 让它能看到全部已注册的路径——区分 404 与 405 要靠这份路径集合。
	fg.Mux.Handle("/", notFound(newRouteIndex(fg.OpenAPI.Description())))

	// 插件宿主（/x/<plugin>/...）同样不走 Fuego（语义见 Handlers.Plugins）。
	// 必须挂在 "/" 兜底之前吗？不需要：Go 1.22 的 ServeMux 按最长前缀优先，
	// /x/ 比 "/" 更具体，无论注册顺序都先命中。
	// 鉴权与业务接口同一套（middleware.Auth）：宿主注释声称「已鉴权」而挂载点
	// 裸奔是欠账（AGENTS.md 插件一节），这里补上。OPTIONS 预检不会到达这里
	// （根 CORS 中间件已短路应答）。
	if h.Plugins != nil {
		fg.Mux.Handle("/x/", middleware.Auth(auth)(h.Plugins))
	}

	// SSE 流式端点（TODO D4）：同样不走 Fuego（见 Handlers.SSE）。鉴权在这里
	// 单独包一次而不是走 Fuego 的 secured——Auth 本身是普通的 http 中间件，
	// Bearer/cookie 口径完全一致；GET 请求不需要 CSRF 校验。
	//
	// RequestTimeout 必须绕开：它给每个请求的 ctx 加 30s 截止时间，而 SSE 的
	// 生命周期就是这条长连接本身，30s 后必然被掐断（事件块写在超时的响应上
	// 也没人收到）。所以装配分两条链：业务链带全套中间件，SSE 链去掉了
	// RequestTimeout、其余（RequestID/日志/恢复/CORS）保持一致。
	var sseMux http.Handler = fg.Mux
	if h.SSE != nil || h.CustomsExport != nil {
		// 文件/流式端点共用的旁路中间件链：去掉 RequestTimeout（30s 截止时间
		// 对长连接和文件生成同样致命），其余与业务链一致。
		sseChain := middleware.Chain(
			middleware.RequestID(),
			middleware.AccessLog(log),
			middleware.Recovery(log),
			middleware.CORS(cfg.HTTP.CORSOrigins),
			middleware.BodyLimit(bodyLimitBytes),
		)
		var sseBranch, customsBranch, fileBranch http.Handler
		if h.SSE != nil {
			// GET 请求不需要 CSRF 校验（Auth 里只对 cookie 来源的写方法校验）。
			sseBranch = sseChain(middleware.Auth(auth)(h.SSE))
		}
		if h.CustomsExport != nil {
			customsBranch = sseChain(middleware.Auth(auth)(h.CustomsExport))
		}
		if h.Files != nil {
			// 文件中心：PUT 分片是大请求体长耗时操作，GET 下载是字节流，
			// 与 SSE 同理必须绕开 RequestTimeout。写方法（PUT/POST）走 Auth 里
			// 的 cookie CSRF 校验，与业务接口口径一致。
			fileBranch = sseChain(middleware.Auth(auth)(h.Files))
		}

		// 用一个轻量分流器挑出旁路路径：放在通用中间件之外而不是注册进
		// fg.Mux，是为了让这些请求绕开 RequestTimeout（注释见 sseChain）。
		sseMux = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case sseStreamPath:
				if sseBranch != nil {
					sseBranch.ServeHTTP(w, r)
					return
				}
			case customsExportPath:
				if customsBranch != nil {
					customsBranch.ServeHTTP(w, r)
					return
				}
			}
			if h.Files != nil && strings.HasPrefix(r.URL.Path, "/api/files/") {
				fileBranch.ServeHTTP(w, r)
				return
			}
			fg.Mux.ServeHTTP(w, r)
		})
	}

	return &Server{
		fg: fg,
		handler: middleware.Chain(
			// 顺序有讲究：
			//   - RequestID 最外层，后面所有日志（含访问日志）才带得上它；
			//   - AccessLog 在 Recovery 外面，panic 时它仍在正常的返回路径上，
			//     访问日志不会因为一次 panic 整条消失；
			//   - Recovery 包住业务链路，panic 时由它决定「补 500」还是「断开连接」。
			middleware.RequestID(),
			middleware.AccessLog(log),
			middleware.Recovery(log),
			middleware.CORS(cfg.HTTP.CORSOrigins),
			middleware.BodyLimit(bodyLimitBytes),
			middleware.RequestTimeout(requestTimeout),
		)(sseMux),
	}
}

// newFuegoServer 装配 Fuego。
func newFuegoServer(cfg *config.Config, log *slog.Logger, version string) *fuego.Server {
	return fuego.NewServer(
		// 关掉 Fuego 自带的访问日志：它会把每个请求再打一行，与 AccessLog 重复。
		// 注意不要用 fuego.WithoutLogger()——它会把 slog 的默认 handler 换成 io.Discard，
		// 连带把我们自己的日志一起静音。
		fuego.WithLoggingMiddleware(fuego.LoggingConfig{
			DisableRequest:  true,
			DisableResponse: true,
		}),
		// 拒绝未知字段会让 {"title":"x","extra":1} 变成 400，与改造前不一致。
		// 这条在 c.Body() 里生效（readBody 走的就是它）。
		fuego.WithDisallowUnknownFields(false),
		// 把本项目的 validator 交给框架：它读 binding 标签，与文档生成、bindQuery
		// 共用同一个实例。换成第二个实例就等于给「校验是否生效」留了个开关。
		fuego.WithValidator(handler.Validator()),
		// 请求体上限：与 middleware.BodyLimit 用同一个值，而不是写 0。
		// Fuego 把 0 解释成「不限制」（body() 里 only if MaxBodySize != 0 才包
		// MaxBytesReader），而 HTTP 层真实生效的是 BodyLimit。两处写同一个数，
		// 将来谁改成 c.Body() 都不会出现「框架不限制、中间件限制」的隐性差异。
		fuego.WithMaxBodySize(bodyLimitBytes),
		fuego.WithSerializer(serialize),
		fuego.WithErrorSerializer(errorSerializer(log)),
		// 所有已注册路由的响应对外只有 JSON 一种格式，包括带显式状态码的那几条。
		// 挂成路由级而不是全局：404 兜底与 CORS 预检各有自己的 Content-Type。
		fuego.WithRouteOptions(fuego.OptionMiddleware(middleware.ContentTypeJSON())),
		fuego.WithSecurity(openapi3.SecuritySchemes{
			securitySchemeSession: &openapi3.SecuritySchemeRef{
				Value: openapi3.NewSecurityScheme().
					WithType("apiKey").
					WithIn("cookie").
					WithName(middleware.SessionCookieName),
			},
		}),
		fuego.WithEngineOptions(
			// 去掉 Fuego 自动加的 X-Powered-By / Server-Timing / Trailer 三个响应头：
			// 改造前的响应里没有它们，凭空多出来会让网关与客户端的白名单对不上。
			fuego.WithoutFlowHeaders(),
			// 错误归类交给 errorHandler（见 error_handler.go）：框架抛出的带状态码
			// 错误会被翻成业务错误，而不是在序列化器里折成 500。信封的形状仍由
			// pkg/response 决定，不会被折成 Fuego 自己的 {title,status,detail}。
			fuego.WithErrorHandler(errorHandler),
			// 只承认 JSON。框架默认把 application/xml 也写进文档，而本服务根本没有 XML 分支；
			// 请求体那边的默认值是 */*，同样会让文档看起来「收什么都行」。
			fuego.WithRequestContentType("application/json"),
			fuego.WithResponseContentType("application/json"),
			// 让 binding 标签进入 schema，否则文档里的字段没有任何长度约束。
			fuego.WithOpenAPIGeneratorSchemaCustomizer(bindingSchemaCustomizer),
			fuego.WithOpenAPIConfig(openapiConfig(cfg, version)),
		),
	)
}

// openapiConfig 是文档相关的配置。
func openapiConfig(cfg *config.Config, version string) fuego.OpenAPIConfig {
	return fuego.OpenAPIConfig{
		Info: &openapi3.Info{
			Title:       cfg.App.Name + " API",
			Version:     version,
			Description: "由后端代码生成，与路由注册同源；业务码表见各接口的错误响应说明。",
		},
		SpecURL:    "/openapi.json",
		SwaggerURL: "/docs",
		// 不落盘：启动时顺手写一个 doc/openapi.json 会让工作区凭空多出文件。
		// 需要静态产物时从运行中的服务导出即可。
		DisableLocalSave: true,
		// 生产不暴露文档路由：改造前没有这些路由，保持生产对外接口集合不变。
		Disabled: !docsEnabled(cfg),
	}
}

// docsEnabled 报告是否暴露 OpenAPI 文档。
func docsEnabled(cfg *config.Config) bool {
	return cfg.HTTP.Mode != "release" && !cfg.IsProd()
}

// registerRoutes 注册全部路由。
//
// 每条路由的选项里同时写着「谁能调」与「会怎么失败」：
// 权限漏写等于开了一条公开接口，失败码漏写等于文档少一页——
// 两者都靠这一处集中表达，而不是散在 handler 里。
func registerRoutes(
	s *fuego.Server, log *slog.Logger, h Handlers, auth service.AuthService,
	limiter middleware.Limiter, cache cache.Cache, cfg *config.Config,
) {
	// 需要登录的路由统一带：鉴权中间件、文档里的 security、以及最常见的失败码。
	// 加同类接口时复用 secured，别自己拼 OptionMiddleware —— 漏挂不会报错。
	secured := slices.Concat(
		[]fuego.RouteOption{
			fuego.OptionMiddleware(middleware.Auth(auth)),
			fuego.OptionSecurity(openapi3.SecurityRequirement{securitySchemeSession: {}}),
		},
		errorResponses(http.StatusBadRequest, http.StatusUnauthorized,
			http.StatusInternalServerError, http.StatusGatewayTimeout),
	)

	// 幂等重放保护（TODO B6）：挂在 Auth 之后——幂等键按用户隔离，没有身份
	// 就没有隔离。客户端带 Idempotency-Key 的写请求在 TTL 内重放时拿到
	// 第一次的响应，不再重复执行；不带键的请求原样穿过，行为不变。
	// 409 是并发重放（同键请求还在处理中），400 是键本身超长。
	secured = slices.Concat(secured,
		[]fuego.RouteOption{
			fuego.OptionMiddleware(middleware.Idempotency(log, cache,
				time.Duration(cfg.HTTP.IdempotencyTTL)*time.Hour)),
		},
		errorResponses(http.StatusConflict),
	)

	fuego.Get(s, "/healthz", handler.Health,
		doc("health", "存活检查", "system")...,
	)

	// 登录是唯一一个「未登录也能触发 CPU 密集操作」的接口，单独按 IP 限流：
	// 按用户名锁定拦得住「猜同一个账号」，拦不住「换着用户名刷」。
	loginGuard := fuego.OptionMiddleware(
		middleware.RateLimit(log, limiter, "login", loginRateLimit, loginRateWindow))

	fuego.Post(s, "/api/auth/login", h.Auth.Login,
		slices.Concat(
			doc("login", "账号密码登录", "auth"),
			[]fuego.RouteOption{loginGuard},
			errorResponses(http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden,
				http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusGatewayTimeout),
		)...,
	)

	// 登出需要登录：令牌无效时中间件直接 401（前端据此回登录页）。
	// 不挂鉴权会让「登出」变成任何人可调的接口，还会让会话记录泄漏着不删。
	fuego.Post(s, "/api/auth/logout", h.Auth.Logout,
		slices.Concat(doc("logout", "登出并清除会话", "auth"), secured)...,
	)

	fuego.Get(s, "/api/auth/me", h.Auth.Me,
		slices.Concat(doc("getMe", "当前登录用户", "auth"), secured)...,
	)

	fuego.Get(s, "/api/profile", h.Auth.Profile,
		slices.Concat(doc("getProfile", "当前账号详情", "profile"), secured)...,
	)

	fuego.Get(s, "/api/accounts", h.Auth.Accounts,
		slices.Concat(doc("listAccounts", "账号目录", "account"), secured)...,
	)

	fuego.Get(s, "/api/iam/capabilities", h.Iam.Capabilities,
		slices.Concat(doc("getIamCapabilities", "权限能力快照", "iam"), secured)...,
	)

	// ---- 成员与组织（TODO C1）----
	// 8 条端点统一挂 iam 标签；mutation 额外声明 403 / 404 / 409。
	iamWrite := slices.Concat(
		errorResponses(http.StatusForbidden, http.StatusNotFound, http.StatusConflict),
	)
	iamMutation := slices.Concat(secured, iamWrite)

	fuego.Get(s, "/api/v1/members", h.IamMgmt.MemberOverview,
		slices.Concat(doc("listMembers", "成员总览", "iam"), secured, iamWrite)...,
	)
	fuego.Post(s, "/api/v1/members", h.IamMgmt.MemberCreate,
		slices.Concat(doc("createMember", "新增成员", "iam"), iamMutation)...,
	)
	fuego.Patch(s, "/api/v1/members/{id}", h.IamMgmt.MemberUpdate,
		slices.Concat(doc("updateMember", "更新成员", "iam"), iamMutation)...,
	)
	fuego.Delete(s, "/api/v1/members/{id}", h.IamMgmt.MemberDelete,
		slices.Concat(doc("deleteMember", "删除成员", "iam"), iamMutation)...,
	)
	fuego.Put(s, "/api/v1/members/{id}/organization-memberships", h.IamMgmt.MemberAssignOrg,
		slices.Concat(doc("assignMemberOrg", "调整成员组织归属", "iam"), iamMutation)...,
	)
	fuego.Get(s, "/api/v1/organization-units", h.IamMgmt.OrgList,
		slices.Concat(doc("listOrganizationUnits", "组织节点列表", "iam"), secured, iamWrite)...,
	)
	fuego.Post(s, "/api/v1/organization-units", h.IamMgmt.OrgCreate,
		slices.Concat(doc("createOrganizationUnit", "新增组织节点", "iam"), iamMutation)...,
	)
	fuego.Patch(s, "/api/v1/organization-units/{id}", h.IamMgmt.OrgUpdate,
		slices.Concat(doc("updateOrganizationUnit", "更新组织节点", "iam"), iamMutation)...,
	)

	// 角色与权限（TODO C2）：角色总览与角色写端点。
	fuego.Get(s, "/api/v1/roles", h.IamMgmt.RoleOverview,
		slices.Concat(doc("listRoles", "角色总览", "iam"), secured, iamWrite)...,
	)
	fuego.Post(s, "/api/v1/roles", h.IamMgmt.RoleCreate,
		slices.Concat(doc("createRole", "新增角色", "iam"), iamMutation)...,
	)
	fuego.Patch(s, "/api/v1/roles/{id}", h.IamMgmt.RoleUpdate,
		slices.Concat(doc("updateRole", "更新角色", "iam"), iamMutation)...,
	)
	fuego.Post(s, "/api/v1/roles/{id}/clone", h.IamMgmt.RoleClone,
		slices.Concat(doc("cloneRole", "克隆角色", "iam"), iamMutation)...,
	)
	fuego.Post(s, "/api/v1/roles/{id}/disable", h.IamMgmt.RoleDisable,
		slices.Concat(doc("disableRole", "停用角色", "iam"), iamMutation)...,
	)
	fuego.Put(s, "/api/v1/roles/{id}/permissions", h.IamMgmt.RolePermissionsReplace,
		slices.Concat(doc("replaceRolePermissions", "替换角色权限", "iam"), iamMutation)...,
	)
	fuego.Put(s, "/api/v1/members/{id}/role-assignments", h.IamMgmt.MemberRolesReplace,
		slices.Concat(doc("replaceMemberRoles", "调整成员角色", "iam"), iamMutation)...,
	)

	// 临时授权与审计（TODO C3）。
	fuego.Post(s, "/api/v1/members/{id}/temporary-grants", h.IamMgmt.TemporaryGrantCreate,
		slices.Concat(doc("createMemberTemporaryGrant", "创建成员临时授权", "iam"), iamMutation)...,
	)
	fuego.Delete(s, "/api/v1/member-temporary-grants/{id}", h.IamMgmt.TemporaryGrantRevoke,
		slices.Concat(doc("revokeMemberTemporaryGrant", "撤销成员临时授权", "iam"), iamMutation)...,
	)
	fuego.Get(s, "/api/v1/access-audit-events", h.IamMgmt.AuditList,
		slices.Concat(doc("listAccessAuditEvents", "权限审计事件列表", "iam"), secured, iamWrite)...,
	)
	fuego.Post(s, "/api/v1/access/evaluate-preview", h.IamMgmt.EvaluatePreview,
		slices.Concat(doc("evaluateAccessPreview", "权限求值预览", "iam"), secured)...,
	)

	// ---- 平台管理面（TODO F1，/api/platform/v1/*）----
	// 门禁在 service（requirePlatformPermission 查 platform_* 四表，无权限统一 403）；
	// 路由层只声明鉴权与失败码。静态段（bootstrap-admin / start-session / terminate）
	// 与 {id} 通配是兄弟路径，Go 1.22 mux 按最长前缀命中，注册顺序无关。
	platformRead := slices.Concat(
		secured,
		errorResponses(http.StatusForbidden),
	)
	platformWrite := slices.Concat(
		secured,
		errorResponses(http.StatusBadRequest, http.StatusForbidden, http.StatusNotFound, http.StatusConflict),
	)
	fuego.Get(s, "/api/platform/v1/overview", h.Platform.PlatformOverview,
		slices.Concat(doc("platformOverview", "平台运维总览", "platform"), platformRead)...,
	)
	fuego.Get(s, "/api/platform/v1/tenants", h.Platform.PlatformTenantList,
		slices.Concat(doc("platformTenantList", "平台租户列表", "platform"), platformRead)...,
	)
	fuego.Post(s, "/api/platform/v1/tenants", h.Platform.PlatformTenantCreate,
		slices.Concat(doc("platformTenantCreate", "平台创建租户", "platform"), platformWrite)...,
	)
	fuego.Post(s, "/api/platform/v1/tenants/{id}/bootstrap-admin", h.Platform.PlatformTenantBootstrapAdmin,
		slices.Concat(doc("platformTenantBootstrapAdmin", "平台初始化租户管理员", "platform"), platformWrite)...,
	)
	fuego.Post(s, "/api/platform/v1/tenants/{id}/suspend", h.Platform.PlatformTenantSuspend,
		slices.Concat(doc("platformTenantSuspend", "平台停用租户", "platform"), platformWrite)...,
	)
	fuego.Post(s, "/api/platform/v1/tenants/{id}/restore", h.Platform.PlatformTenantRestore,
		slices.Concat(doc("platformTenantRestore", "平台恢复租户", "platform"), platformWrite)...,
	)
	fuego.Get(s, "/api/platform/v1/operators", h.Platform.PlatformOperatorList,
		slices.Concat(doc("platformOperatorList", "平台运维人员列表", "platform"), platformRead)...,
	)
	fuego.Get(s, "/api/platform/v1/support-requests", h.Platform.PlatformSupportRequestList,
		slices.Concat(doc("platformSupportRequestList", "支持访问申请列表", "platform"), platformRead)...,
	)
	fuego.Post(s, "/api/platform/v1/support-requests", h.Platform.PlatformSupportRequestCreate,
		slices.Concat(doc("platformSupportRequestCreate", "创建支持访问申请", "platform"), platformWrite)...,
	)
	fuego.Post(s, "/api/platform/v1/support-requests/{id}/start-session", h.Platform.PlatformSupportSessionStart,
		slices.Concat(doc("platformSupportSessionStart", "启动支持访问会话", "platform"), platformWrite)...,
	)
	fuego.Post(s, "/api/platform/v1/support-requests/{id}/approve", h.Platform.PlatformSupportApprove,
		slices.Concat(doc("platformSupportRequestApprove", "批准支持访问申请", "platform"), platformWrite)...,
	)
	fuego.Post(s, "/api/platform/v1/support-requests/{id}/reject", h.Platform.PlatformSupportReject,
		slices.Concat(doc("platformSupportRequestReject", "拒绝支持访问申请", "platform"), platformWrite)...,
	)
	fuego.Post(s, "/api/platform/v1/support-sessions/{id}/terminate", h.Platform.PlatformSessionTerminate,
		slices.Concat(doc("platformSupportSessionTerminate", "结束支持访问会话", "platform"), platformWrite)...,
	)
	fuego.Get(s, "/api/platform/v1/support-sessions/{id}/resources/{resource}", h.Platform.PlatformSessionResource,
		slices.Concat(doc("platformSupportSessionResource", "读取支持会话内租户数据", "platform"), platformRead)...,
	)
	fuego.Get(s, "/api/platform/v1/health", h.Platform.PlatformHealth,
		slices.Concat(doc("platformHealth", "平台服务健康检查", "platform"), platformRead)...,
	)
	fuego.Get(s, "/api/platform/v1/audit", h.Platform.PlatformAuditList,
		slices.Concat(doc("platformAuditList", "平台操作审计列表", "platform"), platformRead)...,
	)

	// ---- 审批域（TODO C4）----
	// 全部端点挂 secured（鉴权 + 幂等）；可见性是「我的任务 / 我发起的」，
	// 不套 admin 门禁。写端点声明 400 / 403 / 404 / 409。
	approvalWrite := slices.Concat(
		secured,
		errorResponses(http.StatusBadRequest, http.StatusForbidden, http.StatusNotFound, http.StatusConflict),
	)
	fuego.Get(s, "/api/v1/approval-workflows", h.Approval.WorkflowList,
		slices.Concat(doc("listApprovalWorkflows", "审批流程列表", "approval"), secured, iamWrite)...,
	)
	fuego.Post(s, "/api/v1/approval-workflows/resolve", h.Approval.WorkflowResolve,
		slices.Concat(doc("resolveApprovalWorkflow", "按业务类型解析审批流程", "approval"), secured)...,
	)
	fuego.Post(s, "/api/v1/approval-workflows", h.Approval.WorkflowCreate,
		slices.Concat(doc("createApprovalWorkflow", "创建审批流程草稿", "approval"), approvalWrite)...,
	)
	fuego.Get(s, "/api/v1/approval-workflows/{id}", h.Approval.WorkflowGet,
		slices.Concat(doc("getApprovalWorkflow", "审批流程详情", "approval"), secured, iamWrite)...,
	)
	fuego.Patch(s, "/api/v1/approval-workflows/{id}", h.Approval.WorkflowUpdate,
		slices.Concat(doc("updateApprovalWorkflow", "更新审批流程草稿", "approval"), approvalWrite)...,
	)
	fuego.Post(s, "/api/v1/approval-workflows/{id}/validate", h.Approval.WorkflowValidate,
		slices.Concat(doc("validateApprovalWorkflow", "校验审批流程", "approval"), secured, iamWrite)...,
	)
	fuego.Post(s, "/api/v1/approval-workflows/{id}/publish", h.Approval.WorkflowPublish,
		slices.Concat(doc("publishApprovalWorkflow", "发布审批流程", "approval"), approvalWrite)...,
	)
	fuego.Get(s, "/api/v1/approval-instances", h.Approval.InstanceList,
		slices.Concat(doc("listApprovalInstances", "审批实例列表", "approval"), secured, iamWrite)...,
	)
	fuego.Post(s, "/api/v1/approval-instances", h.Approval.InstanceCreate,
		slices.Concat(doc("createApprovalInstance", "发起审批", "approval"), approvalWrite)...,
	)
	fuego.Get(s, "/api/v1/approval-instances/{id}", h.Approval.InstanceGet,
		slices.Concat(doc("getApprovalInstance", "审批实例详情", "approval"), secured, iamWrite)...,
	)
	fuego.Post(s, "/api/v1/approval-instances/{id}/withdraw", h.Approval.InstanceWithdraw,
		slices.Concat(doc("withdrawApprovalInstance", "撤回审批", "approval"), approvalWrite)...,
	)
	fuego.Post(s, "/api/v1/approval-instances/{id}/remind", h.Approval.InstanceRemind,
		slices.Concat(doc("remindApprovalInstance", "催办审批", "approval"), approvalWrite)...,
	)
	fuego.Get(s, "/api/v1/approval-tasks", h.Approval.TaskList,
		slices.Concat(doc("listApprovalTasks", "我的审批任务", "approval"), secured, iamWrite)...,
	)
	fuego.Post(s, "/api/v1/approval-tasks/{id}/approve", h.Approval.TaskApprove,
		slices.Concat(doc("approveApprovalTask", "同意审批任务", "approval"), approvalWrite)...,
	)
	fuego.Post(s, "/api/v1/approval-tasks/{id}/reject", h.Approval.TaskReject,
		slices.Concat(doc("rejectApprovalTask", "拒绝审批任务", "approval"), approvalWrite)...,
	)
	fuego.Post(s, "/api/v1/approval-tasks/{id}/transfer", h.Approval.TaskTransfer,
		slices.Concat(doc("transferApprovalTask", "转交审批任务", "approval"), approvalWrite)...,
	)
	fuego.Post(s, "/api/v1/approval-tasks/{id}/add-approver", h.Approval.TaskAddApprover,
		slices.Concat(doc("addApprovalApprover", "加签审批任务", "approval"), approvalWrite)...,
	)
	fuego.Post(s, "/api/v1/approval-tasks/{id}/comment", h.Approval.TaskComment,
		slices.Concat(doc("commentApprovalTask", "评论审批任务", "approval"), approvalWrite)...,
	)

	// 客户列表已经接上真实查询：?scope=mine|public|team，非法值回 400。
	// 它不再是兼容层的空数据端点，因此挂 customer 标签而不是 compat。
	fuego.Get(s, "/api/customers", h.Customer.List,
		slices.Concat(doc("listCustomers", "客户列表", "customer"), secured)...,
	)

	// 客户写端点（契约 5b 节）：创建 / 更新 / 批量删除 / 新增跟进。
	// bulk-delete 是静态段，Fuego 底层 mux 静态优先于 {id} 通配，不受注册顺序影响。
	fuego.Post(s, "/api/customers", h.Customer.Create,
		slices.Concat(doc("createCustomer", "创建客户", "customer"),
			secured, errorResponses(http.StatusConflict))...,
	)
	fuego.Patch(s, "/api/customers/{id}", h.Customer.Update,
		slices.Concat(doc("updateCustomer", "更新客户", "customer"),
			secured, errorResponses(http.StatusConflict, http.StatusNotFound))...,
	)
	fuego.Post(s, "/api/customers/bulk-delete", h.Customer.BulkDelete,
		slices.Concat(doc("bulkDeleteCustomers", "批量删除客户", "customer"),
			secured, errorResponses(http.StatusNotFound))...,
	)
	fuego.Post(s, "/api/customers/{id}/activities", h.Customer.CreateActivity,
		slices.Concat(doc("createCustomerActivity", "新增客户跟进", "customer"),
			secured, errorResponses(http.StatusConflict, http.StatusNotFound))...,
	)

	// 供应商端点（契约 5c 节）：团队共享资产，列表 + 创建 / 更新 / 批量删除。
	// 没有可见性参数：口径差异在契约里，路由形状与客户域一致。
	fuego.Get(s, "/api/suppliers", h.Supplier.List,
		slices.Concat(doc("listSuppliers", "供应商列表", "supplier"), secured)...,
	)
	fuego.Post(s, "/api/suppliers", h.Supplier.Create,
		slices.Concat(doc("createSupplier", "创建供应商", "supplier"),
			secured, errorResponses(http.StatusConflict))...,
	)
	fuego.Patch(s, "/api/suppliers/{id}", h.Supplier.Update,
		slices.Concat(doc("updateSupplier", "更新供应商", "supplier"),
			secured, errorResponses(http.StatusConflict, http.StatusNotFound))...,
	)
	fuego.Post(s, "/api/suppliers/bulk-delete", h.Supplier.BulkDelete,
		slices.Concat(doc("bulkDeleteSuppliers", "批量删除供应商", "supplier"),
			secured, errorResponses(http.StatusNotFound))...,
	)

	// 线索列表也已接上真实查询：?trash=true 返回回收站，形状同为 {leads:[...]}。
	fuego.Get(s, "/api/leads", h.Lead.List,
		slices.Concat(doc("listLeads", "线索列表", "lead"), secured)...,
	)

	// 线索写端点（契约 6a 节）：创建 / 更新 / 回收站 / 恢复 / 永久删除 / 跟进。
	// restore、permanent 是静态段，Fuego 底层 mux 静态优先于 {id} 通配。
	fuego.Post(s, "/api/leads", h.Lead.Create,
		slices.Concat(doc("createLead", "创建线索", "lead"),
			secured, errorResponses(http.StatusConflict))...,
	)
	fuego.Patch(s, "/api/leads/{id}", h.Lead.Update,
		slices.Concat(doc("updateLead", "更新线索", "lead"),
			secured, errorResponses(http.StatusNotFound))...,
	)
	fuego.Delete(s, "/api/leads/{id}", h.Lead.Delete,
		slices.Concat(doc("deleteLead", "线索移入回收站", "lead"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound))...,
	)
	fuego.Post(s, "/api/leads/{id}/restore", h.Lead.Restore,
		slices.Concat(doc("restoreLead", "从回收站恢复线索", "lead"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound))...,
	)
	fuego.Delete(s, "/api/leads/{id}/permanent", h.Lead.PermanentDelete,
		slices.Concat(doc("permanentDeleteLead", "永久删除回收站线索", "lead"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound))...,
	)
	fuego.Post(s, "/api/leads/{id}/activities", h.Lead.CreateActivity,
		slices.Concat(doc("createLeadActivity", "新增线索跟进", "lead"),
			secured, errorResponses(http.StatusNotFound))...,
	)

	// 线索写端点批次 2（契约 6a.7-6a.9）：指派 / 社交触达 / 转化。
	// assignable-members、assignments、bulk-assign 是静态段，Fuego 底层 mux 静态
	// 优先于 {id} 通配，与 {id}/restore 等互不干扰。
	fuego.Get(s, "/api/leads/assignable-members", h.Lead.AssignableMembers,
		slices.Concat(doc("listLeadAssignableMembers", "可指派员工", "lead"),
			secured, errorResponses(http.StatusForbidden))...,
	)
	fuego.Get(s, "/api/leads/assignments", h.Lead.Assignments,
		slices.Concat(doc("listLeadAssignments", "指派一览", "lead"),
			secured, errorResponses(http.StatusForbidden))...,
	)
	fuego.Post(s, "/api/leads/{id}/assign", h.Lead.Assign,
		slices.Concat(doc("assignLead", "指派线索", "lead"),
			secured, errorResponses(http.StatusBadRequest, http.StatusForbidden, http.StatusNotFound))...,
	)
	fuego.Post(s, "/api/leads/bulk-assign", h.Lead.BulkAssign,
		slices.Concat(doc("bulkAssignLeads", "批量指派线索", "lead"),
			secured, errorResponses(http.StatusBadRequest, http.StatusForbidden))...,
	)
	fuego.Post(s, "/api/leads/{id}/social-touch", h.Lead.SocialTouch,
		slices.Concat(doc("leadSocialTouch", "记录社交触达", "lead"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound))...,
	)
	fuego.Get(s, "/api/leads/{id}/conversion-preview", h.Lead.ConversionPreview,
		slices.Concat(doc("leadConversionPreview", "线索转化预检", "lead"),
			secured, errorResponses(http.StatusNotFound))...,
	)
	fuego.Post(s, "/api/leads/{id}/convert", h.Lead.Convert,
		slices.Concat(doc("convertLead", "线索转客户", "lead"),
			secured, errorResponses(http.StatusBadRequest, http.StatusConflict, http.StatusNotFound))...,
	)
	// 线索发信（契约 6x 节，批次 F4）：资格校验 → 幂等 → 风控 → SMTP 派发 → 留痕。
	fuego.Post(s, "/api/leads/{id}/send-email", h.Lead.SendEmail,
		slices.Concat(doc("leadSendEmail", "线索发信", "lead"),
			secured, errorResponses(http.StatusBadRequest, http.StatusForbidden, http.StatusConflict, http.StatusNotFound))...,
	)

	// 商机列表也已接上真实查询：{deals, events}。
	fuego.Get(s, "/api/deals", h.Deal.List,
		slices.Concat(doc("listDeals", "商机列表", "deal"), secured)...,
	)
	// 商机写端点：创建 / 编辑（契约 6b.2）。
	fuego.Post(s, "/api/deals", h.Deal.Create,
		slices.Concat(doc("createDeal", "创建商机", "deal"),
			secured, errorResponses(http.StatusBadRequest, http.StatusConflict, http.StatusNotFound))...,
	)
	fuego.Patch(s, "/api/deals/{id}", h.Deal.Update,
		slices.Concat(doc("updateDeal", "编辑商机", "deal"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound))...,
	)
	// 阶段流转与丢单（契约 6b.3）。
	fuego.Patch(s, "/api/deals/{id}/stage", h.Deal.Stage,
		slices.Concat(doc("advanceDealStage", "推进商机阶段", "deal"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound))...,
	)
	fuego.Post(s, "/api/deals/{id}/lost", h.Deal.Lost,
		slices.Concat(doc("loseDeal", "标记丢单", "deal"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound))...,
	)
	// 进展记录与胜率（契约 6b.4）。
	fuego.Post(s, "/api/deals/{id}/events", h.Deal.AddEvent,
		slices.Concat(doc("addDealEvent", "记录商机进展", "deal"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound))...,
	)
	fuego.Get(s, "/api/deals/{id}/win-probability", h.Deal.WinProbability,
		slices.Concat(doc("dealWinProbability", "商机胜率评估", "deal"),
			secured, errorResponses(http.StatusNotFound))...,
	)
	// 归档 / 恢复 / 复制 / 关闭列表（契约 6b.5）。
	fuego.Post(s, "/api/deals/{id}/archive", h.Deal.Archive,
		slices.Concat(doc("archiveDeal", "归档成交商机", "deal"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound))...,
	)
	fuego.Post(s, "/api/deals/{id}/restore", h.Deal.Restore,
		slices.Concat(doc("restoreDeal", "恢复归档商机", "deal"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound))...,
	)
	fuego.Post(s, "/api/deals/{id}/duplicate", h.Deal.Duplicate,
		slices.Concat(doc("duplicateDeal", "复制商机", "deal"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound, http.StatusConflict))...,
	)
	fuego.Get(s, "/api/deals/closed", h.Deal.ClosedList,
		slices.Concat(doc("listClosedDeals", "关闭商机列表", "deal"),
			secured)...,
	)
	fuego.Delete(s, "/api/deals/{id}", h.Deal.Delete,
		slices.Concat(doc("deleteDeal", "删除商机", "deal"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound))...,
	)
	// 包装方案关联与报关资料预生成（契约 6b.7）。
	fuego.Patch(s, "/api/deals/{id}/packaging-plan", h.Deal.SetPackagingPlan,
		slices.Concat(doc("setDealPackagingPlan", "关联/解除包装方案", "deal"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound, http.StatusServiceUnavailable))...,
	)
	fuego.Post(s, "/api/deals/{id}/generate-customs", h.Deal.GenerateCustoms,
		slices.Concat(doc("generateDealCustoms", "商机报关资料预生成", "deal"),
			secured, errorResponses(http.StatusNotFound))...,
	)

	// 待办：列表 + 写端点（契约 6c / 6c.1）。待办是个人数据，只返回本人待办。
	fuego.Get(s, "/api/todos", h.Todo.List,
		slices.Concat(doc("listTodos", "待办列表", "todo"), secured)...,
	)
	fuego.Post(s, "/api/todos", h.Todo.Create,
		slices.Concat(doc("createTodo", "新建待办", "todo"),
			secured, errorResponses(http.StatusBadRequest, http.StatusForbidden))...,
	)
	fuego.Patch(s, "/api/todos/{id}", h.Todo.Update,
		slices.Concat(doc("updateTodo", "编辑待办", "todo"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound, http.StatusConflict))...,
	)
	fuego.Post(s, "/api/todos/{id}/complete", h.Todo.Complete,
		slices.Concat(doc("completeTodo", "完成待办", "todo"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound))...,
	)
	fuego.Post(s, "/api/todos/archive-due", h.Todo.ArchiveDue,
		slices.Concat(doc("archiveDueTodos", "归档过期待办", "todo"), secured)...,
	)
	fuego.Post(s, "/api/todos/{id}/restore", h.Todo.Restore,
		slices.Concat(doc("restoreTodo", "恢复历史待办", "todo"),
			secured, errorResponses(http.StatusNotFound, http.StatusConflict))...,
	)
	fuego.Post(s, "/api/todos/reorder", h.Todo.Reorder,
		slices.Concat(doc("reorderTodos", "待办排序", "todo"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound))...,
	)
	fuego.Delete(s, "/api/todos/{id}", h.Todo.Delete,
		slices.Concat(doc("deleteTodo", "删除待办", "todo"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound))...,
	)

	// 备忘列表已接上真实查询：只返回本人备忘，?trash=true 取回收站。
	fuego.Get(s, "/api/memos", h.Memo.List,
		slices.Concat(doc("listMemos", "备忘列表", "memo"), secured)...,
	)
	// 备忘写端点（契约 6i.1）：软删除进回收站、restore 恢复、permanent 物理删除；
	// 引用校验失败 400（无公池检查），非本人/回收站边界 404。
	fuego.Post(s, "/api/memos", h.Memo.Create,
		slices.Concat(doc("createMemo", "新建备忘", "memo"),
			secured, errorResponses(http.StatusBadRequest, http.StatusForbidden))...,
	)
	fuego.Patch(s, "/api/memos/{id}", h.Memo.Update,
		slices.Concat(doc("updateMemo", "编辑备忘（含归档/置顶）", "memo"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound))...,
	)
	fuego.Delete(s, "/api/memos/{id}", h.Memo.Delete,
		slices.Concat(doc("deleteMemo", "备忘进回收站", "memo"),
			secured, errorResponses(http.StatusNotFound))...,
	)
	fuego.Post(s, "/api/memos/{id}/restore", h.Memo.Restore,
		slices.Concat(doc("restoreMemo", "从回收站恢复备忘", "memo"),
			secured, errorResponses(http.StatusNotFound))...,
	)
	fuego.Delete(s, "/api/memos/{id}/permanent", h.Memo.DeletePermanent,
		slices.Concat(doc("deleteMemoPermanent", "彻底删除备忘", "memo"),
			secured, errorResponses(http.StatusNotFound))...,
	)

	// 计划任务列表已接上真实查询：只返回本人计划任务（canSeePersonalData）。
	fuego.Get(s, "/api/plan-tasks", h.PlanTask.List,
		slices.Concat(doc("listPlanTasks", "计划任务", "planTask"), secured)...,
	)
	// 计划任务写端点（契约 6e.1）：引用校验失败 400，终态冲突 409，非本人 404。
	fuego.Post(s, "/api/plan-tasks", h.PlanTask.Create,
		slices.Concat(doc("createPlanTask", "新建计划任务", "planTask"),
			secured, errorResponses(http.StatusBadRequest, http.StatusForbidden))...,
	)
	fuego.Patch(s, "/api/plan-tasks/{id}", h.PlanTask.Update,
		slices.Concat(doc("updatePlanTask", "编辑计划任务", "planTask"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound, http.StatusConflict))...,
	)
	fuego.Post(s, "/api/plan-tasks/{id}/complete", h.PlanTask.Complete,
		slices.Concat(doc("completePlanTask", "完成计划任务", "planTask"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound, http.StatusConflict))...,
	)
	fuego.Post(s, "/api/plan-tasks/{id}/cancel", h.PlanTask.Cancel,
		slices.Concat(doc("cancelPlanTask", "取消计划任务", "planTask"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound, http.StatusConflict))...,
	)
	fuego.Post(s, "/api/plan-tasks/{id}/reschedule", h.PlanTask.Reschedule,
		slices.Concat(doc("reschedulePlanTask", "计划任务改期", "planTask"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound, http.StatusConflict))...,
	)
	fuego.Delete(s, "/api/plan-tasks/{id}", h.PlanTask.Delete,
		slices.Concat(doc("deletePlanTask", "删除计划任务", "planTask"),
			secured, errorResponses(http.StatusNotFound))...,
	)

	// 计划模板列表已接上真实查询：只返回本人模板（canSeePersonalData）。
	fuego.Get(s, "/api/plan-templates", h.PlanTemplate.List,
		slices.Concat(doc("listPlanTemplates", "计划模板", "planTemplate"), secured)...,
	)
	// 计划模板写端点（契约 6e.1）。
	fuego.Post(s, "/api/plan-templates", h.PlanTemplate.Create,
		slices.Concat(doc("createPlanTemplate", "新建计划模板", "planTemplate"),
			secured, errorResponses(http.StatusBadRequest, http.StatusForbidden))...,
	)
	fuego.Patch(s, "/api/plan-templates/{id}", h.PlanTemplate.Update,
		slices.Concat(doc("updatePlanTemplate", "编辑计划模板", "planTemplate"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound))...,
	)
	fuego.Delete(s, "/api/plan-templates/{id}", h.PlanTemplate.Delete,
		slices.Concat(doc("deletePlanTemplate", "删除计划模板", "planTemplate"),
			secured, errorResponses(http.StatusNotFound))...,
	)

	// 提醒列表已接上真实查询：按 canSeeOwner 过滤团队全集（同团队 admin/manager 可见他人规则）。
	fuego.Get(s, "/api/reminders", h.Reminder.List,
		slices.Concat(doc("listReminders", "提醒列表", "reminder"), secured)...,
	)
	// 提醒写端点（契约 6h.1）：创建/编辑目标负责人只能是自己（400「提醒规则目标负责人无效」）；
	// preview/run 需要 reminder.manage 权限（403）；run 对停用规则 400「提醒规则已停用」；
	// toggle 找不到 404「提醒不存在」（其它端点是「提醒规则不存在」）。
	fuego.Post(s, "/api/reminders", h.Reminder.Create,
		slices.Concat(doc("createReminder", "新建提醒规则", "reminder"),
			secured, errorResponses(http.StatusBadRequest, http.StatusForbidden))...,
	)
	fuego.Patch(s, "/api/reminders/{id}", h.Reminder.Update,
		slices.Concat(doc("updateReminder", "编辑提醒规则", "reminder"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound, http.StatusForbidden))...,
	)
	fuego.Get(s, "/api/reminders/{id}/preview", h.Reminder.Preview,
		slices.Concat(doc("previewReminder", "提醒规则预检", "reminder"),
			secured, errorResponses(http.StatusNotFound, http.StatusForbidden))...,
	)
	fuego.Post(s, "/api/reminders/{id}/run", h.Reminder.Run,
		slices.Concat(doc("runReminder", "手工运行提醒规则", "reminder"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound, http.StatusForbidden))...,
	)
	fuego.Post(s, "/api/reminders/{id}/toggle", h.Reminder.Toggle,
		slices.Concat(doc("toggleReminder", "启用/停用提醒规则", "reminder"),
			secured, errorResponses(http.StatusNotFound, http.StatusForbidden))...,
	)

	// 同行池已接上真实查询：?scope=mine|shared，缺省 mine，非法值回 400。
	fuego.Get(s, "/api/peers", h.Peer.List,
		slices.Concat(doc("listPeers", "同行池", "peer"), secured)...,
	)

	// 竞争对手列表已接上真实查询：按 canSeeOwner 过滤团队全集。
	fuego.Get(s, "/api/competitors", h.Competitor.List,
		slices.Concat(doc("listCompetitors", "竞争对手", "competitor"), secured)...,
	)
	// 竞品写端点（契约 6g.3）：threatLevel ∈ high/medium/low 缺省 medium；不可见 404。
	fuego.Post(s, "/api/competitors", h.Competitor.Create,
		slices.Concat(doc("createCompetitor", "新建竞争对手", "competitor"),
			secured, errorResponses(http.StatusBadRequest, http.StatusForbidden))...,
	)
	fuego.Patch(s, "/api/competitors/{id}/threat", h.Competitor.UpdateThreat,
		slices.Concat(doc("updateCompetitorThreat", "修改竞品威胁等级", "competitor"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound))...,
	)

	// 同行写端点（契约 6g.3）：查重 409 PEER_DUPLICATE；推送 404/403/409；
	// 收录 404「共享池里没有这条同行…」；编辑与删除仅归属人（403）。
	fuego.Post(s, "/api/peers", h.Peer.Create,
		slices.Concat(doc("createPeer", "新建同行", "peer"),
			secured, errorResponses(http.StatusBadRequest, http.StatusConflict, http.StatusForbidden))...,
	)
	fuego.Post(s, "/api/peers/import", h.Peer.Import,
		slices.Concat(doc("importPeers", "批量导入同行", "peer"),
			secured, errorResponses(http.StatusBadRequest, http.StatusConflict, http.StatusForbidden))...,
	)
	fuego.Post(s, "/api/peers/share-bulk", h.Peer.ShareBulk,
		slices.Concat(doc("sharePeersBulk", "批量推送同行", "peer"),
			secured, errorResponses(http.StatusBadRequest))...,
	)
	fuego.Post(s, "/api/peers/{id}/share", h.Peer.Share,
		slices.Concat(doc("sharePeer", "推送同行到共享池", "peer"),
			secured, errorResponses(http.StatusNotFound, http.StatusForbidden, http.StatusConflict))...,
	)
	fuego.Post(s, "/api/peers/{id}/adopt", h.Peer.Adopt,
		slices.Concat(doc("adoptPeer", "收录共享池同行", "peer"),
			secured, errorResponses(http.StatusNotFound, http.StatusConflict, http.StatusForbidden))...,
	)
	fuego.Patch(s, "/api/peers/{id}", h.Peer.Update,
		slices.Concat(doc("updatePeer", "编辑同行", "peer"),
			secured, errorResponses(http.StatusNotFound, http.StatusForbidden, http.StatusConflict))...,
	)
	fuego.Delete(s, "/api/peers/{id}", h.Peer.Delete,
		slices.Concat(doc("deletePeer", "删除同行", "peer"),
			secured, errorResponses(http.StatusNotFound, http.StatusForbidden))...,
	)

	// 案例列表已接上真实查询：按 canSeeOwner 过滤团队全集。
	fuego.Get(s, "/api/case-studies", h.CaseStudy.List,
		slices.Concat(doc("listCaseStudies", "案例", "caseStudy"), secured)...,
	)
	// 案例写端点（契约 6g.2）：非本人 404「成功案例不存在」。
	fuego.Post(s, "/api/case-studies", h.CaseStudy.Create,
		slices.Concat(doc("createCaseStudy", "新建案例", "caseStudy"),
			secured, errorResponses(http.StatusBadRequest, http.StatusForbidden))...,
	)
	fuego.Patch(s, "/api/case-studies/{id}/publish", h.CaseStudy.Publish,
		slices.Concat(doc("publishCaseStudy", "发布案例", "caseStudy"),
			secured, errorResponses(http.StatusNotFound))...,
	)

	// ---- 首屏 refreshAll 的端点：一律需要登录 ----
	//
	// 每条都挂 secured：这些是「按当前用户取数据」的接口，未登录应当 401 让前端回登录页，
	// 而不是返回一份空数据假装成功。首屏 GET 已全部接真实查询，兼容层（compatGet）已删除。
	// 仪表盘摘要与导入导出任务均已接真实查询：前者按 canSeeOwner / canSeePersonalData /
	// canSeeKnowledgeAsset / canAccessExam 逐类过滤，后者按可见操作人过滤。
	fuego.Get(s, "/api/dashboard/summary", h.Dashboard.Summary,
		slices.Concat(doc("getDashboardSummary", "仪表盘摘要", "dashboard"), secured)...,
	)
	fuego.Get(s, "/api/import-export/jobs", h.Dashboard.Jobs,
		slices.Concat(doc("listImportExportJobs", "导入导出任务", "importExport"), secured)...,
	)
	// 报表与团队看板五端点（契约 8f）：聚合仅支持 mysql 档，sqlite/pg 档返回 501。
	fuego.Get(s, "/api/dashboard/leaderboard", h.Report.Leaderboard,
		slices.Concat(doc("getDashboardLeaderboard", "业绩排行榜", "report"), secured)...,
	)
	fuego.Get(s, "/api/dashboard/badges", h.Report.Badges,
		slices.Concat(doc("getDashboardBadges", "成就徽章", "report"), secured)...,
	)
	fuego.Post(s, "/api/dashboard/priority-tasks/batch-process", h.Report.PriorityTasksBatch,
		slices.Concat(doc("batchProcessPriorityTasks", "批量生成跟进优先级待办", "report"),
			secured, errorResponses(http.StatusForbidden))...,
	)
	fuego.Get(s, "/api/reports/executive", h.Report.Executive,
		slices.Concat(doc("getExecutiveReport", "经营快照", "report"), secured)...,
	)
	fuego.Patch(s, "/api/reports/executive/note", h.Report.SaveExecutiveNote,
		slices.Concat(doc("saveExecutiveReportNote", "保存经营快照备注", "report"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound))...,
	)
	// 单证三端点已接上真实查询：列表按 canSeeOwner 过滤团队全集；默认抬头与素材按本团队取。
	fuego.Get(s, "/api/trade-documents", h.TradeDocument.List,
		slices.Concat(doc("listTradeDocuments", "单证列表", "tradeDocument"), secured)...,
	)
	fuego.Get(s, "/api/document-defaults", h.TradeDocument.Defaults,
		slices.Concat(doc("getDocumentDefaults", "单证默认抬头", "tradeDocument"), secured)...,
	)
	fuego.Get(s, "/api/document-assets", h.TradeDocument.Assets,
		slices.Concat(doc("listDocumentAssets", "单证素材", "tradeDocument"), secured)...,
	)
	// 企微消息已接真实查询：取团队全集 → canSeeOwner 过滤，只透出 id/summary/status。
	fuego.Get(s, "/api/wecom/messages", h.WecomMessage.List,
		slices.Concat(doc("listWecomMessages", "企微消息", "wecom"), secured)...,
	)
	// 知识库素材已接真实查询：素材全集逐条过 canSeeKnowledgeAsset，再附当前身份可见的关联订单。
	fuego.Get(s, "/api/knowledge/assets", h.KnowledgeAsset.List,
		slices.Concat(doc("listKnowledgeAssets", "知识库素材", "knowledgeAsset"), secured)...,
	)
	// 考试列表已接真实查询：按 canAccessExam 过滤，报告与候选人对齐 Node 派生逻辑。
	fuego.Get(s, "/api/exams", h.Exam.List,
		slices.Concat(doc("listExams", "考试", "exam"), secured)...,
	)
	// OCR 当前任务已接真实查询（只读）：按 ocr_<userId> → ocr1 顺序找本人任务，缺失返回 null。
	fuego.Get(s, "/api/tools/ocr/jobs/current", h.OcrJob.Current,
		slices.Concat(doc("getCurrentOcrJob", "当前 OCR 任务", "ocrJob"), secured)...,
	)
	// 网站商机已接真实查询（只读）：按 canSeeOwner 过滤，派生 searchReport 与发信资格灯。
	fuego.Get(s, "/api/tools/website-opportunities", h.WebsiteOpportunity.List,
		slices.Concat(doc("listWebsiteOpportunities", "网站商机", "websiteOpportunity"), secured)...,
	)
	// 公海负责人已接真实查询：有 lead.assign（legacy 为 admin/manager）时返回本团队在职账号，否则空列表。
	fuego.Get(s, "/api/prospect-list/assignees", h.ProspectAssignee.List,
		slices.Concat(doc("listProspectAssignees", "公海负责人", "prospectList"), secured)...,
	)
	// AI 配置已接真实查询：只取本人配置，enabled DESC、updated_at DESC，apiKey 打码末四位。
	fuego.Get(s, "/api/tools/ai-config", h.AiConfig.Get,
		slices.Concat(doc("getAiConfig", "AI 配置", "aiConfig"), secured)...,
	)
	// 问题列表已接上真实查询：按 canSeeOwner 过滤团队全集，未解决的排前面。
	fuego.Get(s, "/api/problems", h.Problem.List,
		slices.Concat(doc("listProblems", "问题列表", "problem"), secured)...,
	)
	// 问题写端点（契约 6g.1）：PATCH 空体 400「至少需要修改一个字段」；非本人 404。
	fuego.Post(s, "/api/problems", h.Problem.Create,
		slices.Concat(doc("createProblem", "新建问题", "problem"),
			secured, errorResponses(http.StatusBadRequest, http.StatusForbidden))...,
	)
	fuego.Patch(s, "/api/problems/{id}", h.Problem.Update,
		slices.Concat(doc("updateProblem", "编辑问题", "problem"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound))...,
	)
	fuego.Patch(s, "/api/problems/{id}/status", h.Problem.UpdateStatus,
		slices.Concat(doc("updateProblemStatus", "变更问题状态", "problem"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound))...,
	)
	fuego.Delete(s, "/api/problems/{id}", h.Problem.Delete,
		slices.Concat(doc("deleteProblem", "删除问题", "problem"),
			secured, errorResponses(http.StatusNotFound))...,
	)
	// 提成模块的三条查询端点已接上真实数据（见 handler/commission.go），
	// 因此挂在 commission 标签下，而不再走兼容层。
	fuego.Get(s, "/api/commission/products", h.Commission.Products,
		slices.Concat(doc("listCommissionProducts", "提成产品", "commission"), secured)...,
	)

	fuego.Get(s, "/api/commission/sales-records", h.Commission.SalesRecords,
		slices.Concat(doc("listCommissionSalesRecords", "提成销售记录", "commission"), secured)...,
	)

	fuego.Get(s, "/api/commission/calculations", h.Commission.Calculations,
		slices.Concat(doc("listCommissionCalculations", "提成计算", "commission"), secured)...,
	)

	// 产品列表已接真实查询：可见产品（canSeeOwner）+ 分类（团队配置 ∪ 产品分类）。
	fuego.Get(s, "/api/tools/products", h.Product.List,
		slices.Concat(doc("listProducts", "产品列表", "product"), secured)...,
	)
	// 发货单列表已接真实查询：管理/经理看本团队，销售只看本人，平台身份看不到。
	fuego.Get(s, "/api/tools/shipments", h.Shipment.List,
		slices.Concat(doc("listShipments", "发货列表", "shipment"), secured)...,
	)

	// 订单域（契约 6i.1）：读 order.read、写 order.manage、回退与已发货取消需
	// order.status.override（403「无权执行该操作」）。回退（backward）缺 reason 400，
	// cancelled 缺 reason 400，已发货取消需 secondConfirm（409）；回退同状态/终态 409；
	// completed 缺 CI+PL 422。backfill 是静态段，Fuego 静态优先于 {id} 通配。
	fuego.Get(s, "/api/orders/summary", h.Order.Summary,
		slices.Concat(doc("getOrderSummary", "订单状态汇总", "order"), secured)...,
	)
	fuego.Get(s, "/api/orders", h.Order.List,
		slices.Concat(doc("listOrders", "订单列表", "order"), secured)...,
	)
	fuego.Get(s, "/api/orders/{id}", h.Order.Detail,
		slices.Concat(doc("getOrder", "订单详情", "order"),
			secured, errorResponses(http.StatusNotFound))...,
	)
	fuego.Post(s, "/api/orders", h.Order.Create,
		slices.Concat(doc("createOrder", "创建订单", "order"),
			secured, errorResponses(http.StatusBadRequest, http.StatusConflict, http.StatusForbidden))...,
	)
	fuego.Patch(s, "/api/orders/{id}", h.Order.Update,
		slices.Concat(doc("updateOrder", "编辑订单", "order"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound, http.StatusConflict, http.StatusForbidden))...,
	)
	fuego.Post(s, "/api/orders/{id}/status", h.Order.ChangeStatus,
		slices.Concat(doc("changeOrderStatus", "推进/回退订单状态", "order"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound, http.StatusConflict,
				http.StatusForbidden, http.StatusUnprocessableEntity))...,
	)
	fuego.Post(s, "/api/orders/{id}/notes", h.Order.AddNote,
		slices.Concat(doc("addOrderNote", "追加订单备注事件", "order"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound))...,
	)
	fuego.Post(s, "/api/orders/{id}/files", h.Order.CreateFile,
		slices.Concat(doc("createOrderFile", "关联文件到订单", "order"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound, http.StatusConflict,
				http.StatusForbidden, http.StatusServiceUnavailable))...,
	)
	fuego.Patch(s, "/api/orders/{id}/files/{fileId}", h.Order.UpdateFile,
		slices.Concat(doc("updateOrderFile", "修改订单文件分类/备注", "order"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound))...,
	)
	fuego.Delete(s, "/api/orders/{id}/files/{fileId}", h.Order.DeleteFile,
		slices.Concat(doc("deleteOrderFile", "取消订单文件关联", "order"),
			secured, errorResponses(http.StatusNotFound, http.StatusServiceUnavailable))...,
	)
	fuego.Post(s, "/api/orders/{id}/recalc", h.Order.Recalc,
		slices.Concat(doc("recalcOrder", "重算发货数量并同步商机履约", "order"),
			secured, errorResponses(http.StatusNotFound, http.StatusServiceUnavailable))...,
	)
	fuego.Post(s, "/api/orders/backfill", h.Order.Backfill,
		slices.Concat(doc("backfillOrders", "为成交商机补建订单", "order"),
			secured, errorResponses(http.StatusForbidden))...,
	)

	// 邮件中心（TODO D5，契约 8e 节）：账号设置 / IMAP 同步触发 / 连通性检查 /
	// 文件夹与邮件查询 / 已读标记 / SMTP 发件。全部纯 JSON，走 Fuego 常规链。
	fuego.Get(s, "/api/mail-center/accounts", h.Mail.ListAccounts,
		slices.Concat(doc("listMailAccounts", "邮件账号列表", "mailCenter"), secured)...,
	)
	fuego.Post(s, "/api/mail-center/accounts", h.Mail.SaveAccount,
		slices.Concat(doc("createMailAccount", "新建邮件账号", "mailCenter"),
			secured, errorResponses(http.StatusBadRequest, http.StatusForbidden))...,
	)
	fuego.Patch(s, "/api/mail-center/accounts/{id}", h.Mail.SaveAccount,
		slices.Concat(doc("updateMailAccount", "编辑邮件账号", "mailCenter"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound, http.StatusForbidden))...,
	)
	fuego.Post(s, "/api/mail-center/accounts/{id}/sync", h.Mail.TriggerSync,
		slices.Concat(doc("triggerMailSync", "手动触发邮件同步", "mailCenter"),
			secured, errorResponses(http.StatusBadGateway, http.StatusNotFound,
				http.StatusBadRequest, http.StatusServiceUnavailable))...,
	)
	fuego.Post(s, "/api/mail-center/accounts/{id}/check", h.Mail.CheckConnection,
		slices.Concat(doc("checkMailAccount", "检查邮件账号连通性", "mailCenter"),
			secured, errorResponses(http.StatusBadGateway, http.StatusNotFound, http.StatusServiceUnavailable))...,
	)
	fuego.Post(s, "/api/mail-center/test-connection", h.Mail.TestConnection,
		slices.Concat(doc("testMailConnection", "测试邮件连接参数", "mailCenter"),
			secured, errorResponses(http.StatusBadGateway, http.StatusServiceUnavailable))...,
	)
	fuego.Get(s, "/api/mail-center/folders", h.Mail.ListFolders,
		slices.Concat(doc("listMailFolders", "邮件文件夹列表", "mailCenter"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound))...,
	)
	fuego.Get(s, "/api/mail-center/messages", h.Mail.ListMessages,
		slices.Concat(doc("listMailMessages", "邮件列表", "mailCenter"), secured)...,
	)
	fuego.Get(s, "/api/mail-center/messages/{id}", h.Mail.GetMessage,
		slices.Concat(doc("getMailMessage", "邮件详情", "mailCenter"),
			secured, errorResponses(http.StatusNotFound))...,
	)
	fuego.Post(s, "/api/mail-center/messages/{id}/read", h.Mail.MarkRead,
		slices.Concat(doc("markMailRead", "标记邮件已读", "mailCenter"),
			secured, errorResponses(http.StatusNotFound))...,
	)
	fuego.Post(s, "/api/mail-center/messages/{id}/unread", h.Mail.MarkRead,
		slices.Concat(doc("markMailUnread", "标记邮件未读", "mailCenter"),
			secured, errorResponses(http.StatusNotFound))...,
	)
	fuego.Post(s, "/api/mail-center/send", h.Mail.Send,
		slices.Concat(doc("sendMail", "发送邮件", "mailCenter"),
			secured, errorResponses(http.StatusBadRequest, http.StatusNotFound,
				http.StatusBadGateway, http.StatusServiceUnavailable))...,
	)
}

// doc 是一条路由的通用文档选项。
func doc(operationID, summary, tag string) []fuego.RouteOption {
	return []fuego.RouteOption{
		fuego.OptionOperationID(operationID),
		fuego.OptionTags(tag),
		fuego.OptionSummary(summary),
	}
}

// errorResponses 为指定的状态码声明失败响应。
//
// 用 OptionAddResponse 而不是 OptionAddError：后者已被标记弃用，
// 且它走的是「已存在就不覆盖」的路径，400/500 会被框架的默认值占住。
func errorResponses(codes ...int) []fuego.RouteOption {
	opts := make([]fuego.RouteOption, 0, len(codes))
	for _, code := range codes {
		opts = append(opts, fuego.OptionAddResponse(
			code,
			errorResponseDescriptions[code],
			fuego.Response{
				Type:         response.ErrorBody{},
				ContentTypes: []string{"application/json"},
			},
		))
	}
	return opts
}

// errorSchemaName 是失败响应共用的 schema 组件名。
const errorSchemaName = "ErrorBody"

// errorResponseDescriptions 是各失败状态码在文档里的口径。
//
// 与 pkg/errs / pkg/response 一致：错误体只有 {message, code?}，code 是可选的字符串
// （如 INVALID_CREDENTIALS、TEAM_EXPIRED），大多数失败只有 message。
var errorResponseDescriptions = map[int]string{
	http.StatusBadRequest:            "参数错误：绑定失败或业务校验不通过",
	http.StatusUnauthorized:          "未登录或登录态失效（code 可能为 TEAM_EXPIRED / INVALID_CREDENTIALS）",
	http.StatusForbidden:             "已登录但无权限，或 CSRF 校验失败",
	http.StatusNotFound:              "资源不存在",
	http.StatusConflict:              "唯一约束 / 乐观锁命中 0 行 / 状态不允许",
	http.StatusTooManyRequests:       "请求过于频繁，同一个 IP 的登录尝试超过阈值",
	http.StatusRequestEntityTooLarge: "请求体过大",
	http.StatusUnprocessableEntity:   "业务规则不满足：缺少必需内容或关联数据",
	http.StatusServiceUnavailable:    "依赖的外部服务未配置或不可用（如 SMTP / IMAP 未配置）",
	http.StatusInternalServerError:   "服务器内部错误，真实原因只进日志",
	http.StatusGatewayTimeout:        "请求处理超时",
}

// sanitizeErrorResponses 把文档里所有失败响应的模型换成错误体 {message, code}。
//
// Fuego 默认给 400 与 500 挂的是它自己的 {title,status,detail}，而本服务实际返回
// {message, code?}（见 pkg/response.ErrorBody）。不改的话文档比没有文档更误导人。
func sanitizeErrorResponses(spec *openapi3.T) {
	if spec == nil || spec.Components == nil {
		return
	}
	if spec.Components.Schemas == nil {
		spec.Components.Schemas = openapi3.Schemas{}
	}

	// 无条件覆盖：OptionAddResponse 已经从 response.ErrorBody 生成过一份同名 schema，
	// 但那份没有字段说明；留着它等于把文档里最需要解释的两个字段写成一串类型名。
	spec.Components.Schemas[errorSchemaName] = &openapi3.SchemaRef{Value: openapi3.NewObjectSchema().
		WithProperty("message", described(openapi3.NewStringSchema(), "给人看的文案，可直接展示")).
		WithProperty("code", described(openapi3.NewStringSchema(), "可选的机器码，如 TEAM_EXPIRED")).
		WithRequired([]string{"message"})}

	// 用 $ref 而不是内联：43 处失败响应各写一份，等于把同一个结构复制 43 遍，
	// 改一处字段就得改 43 处，而漏改的表现是文档里两种错误形状并存。
	content := openapi3.NewContentWithSchemaRef(
		&openapi3.SchemaRef{Ref: "#/components/schemas/" + errorSchemaName},
		[]string{"application/json"},
	)

	for _, item := range spec.Paths.Map() {
		if item == nil {
			continue
		}
		for _, op := range item.Operations() {
			if op.Responses == nil {
				continue
			}
			for code, resp := range op.Responses.Map() {
				status, err := strconv.Atoi(code)
				if err != nil || status < http.StatusBadRequest || resp == nil || resp.Value == nil {
					continue
				}
				if desc, ok := errorResponseDescriptions[status]; ok {
					resp.Value.Description = &desc
				}
				resp.Value.Content = content
			}
		}
	}
}

// routeIndex 记录「路径模板 → 允许的方法」，用来区分 404 与 405。
//
// 兜底处理器挂在 mux 的 "/" 上，只能知道「没有路由接住这次请求」，不知道是
// 路径不存在还是方法不对。模板取自 OpenAPI 文档，与路由注册同源；文档路由在
// 生产只是不暴露，路径集合本身照样完整。
type routeIndex map[string][]string

func newRouteIndex(spec *openapi3.T) routeIndex {
	idx := make(routeIndex)
	if spec == nil {
		return idx
	}
	for path, item := range spec.Paths.Map() {
		if item == nil {
			continue
		}
		for method := range item.Operations() {
			// 文档里的方法键是小写（get/post），Allow 头按约定写成大写。
			idx[path] = append(idx[path], strings.ToUpper(method))
		}
	}
	return idx
}

// match 返回该路径允许的方法；路径本身不存在时返回 nil。
func (idx routeIndex) match(path string) []string {
	var methods []string
	for tpl, ms := range idx {
		if matchPathTemplate(tpl, path) {
			methods = append(methods, ms...)
		}
	}
	slices.Sort(methods)
	return methods
}

// matchPathTemplate 按段比较路径模板，{name} 段匹配任意非空段。
func matchPathTemplate(tpl, path string) bool {
	tplSegs := strings.Split(strings.Trim(tpl, "/"), "/")
	pathSegs := strings.Split(strings.Trim(path, "/"), "/")
	if len(tplSegs) != len(pathSegs) {
		return false
	}
	for i, seg := range tplSegs {
		if strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}") {
			if pathSegs[i] == "" {
				return false
			}
			continue
		}
		if seg != pathSegs[i] {
			return false
		}
	}
	return true
}

// notFound 是兜底处理器：路径存在但方法不匹配时给 405，其余给 404。
//
// 两个响应都是 text/plain 且不带换行——这是改造前就有的形状（走兜底说明不是
// 业务接口，不该套信封），网关的规则可能按它匹配。405 额外带 Allow，客户端据此
// 能自己纠正，不必去翻文档。
func notFound(idx routeIndex) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if allow := idx.match(r.URL.Path); len(allow) > 0 {
			w.Header().Set("Allow", strings.Join(allow, ", "))
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(http.StatusMethodNotAllowed)
			_, _ = w.Write([]byte("405 method not allowed"))
			return
		}

		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("404 page not found"))
	}
}

// described 设置 schema 的描述。kin-openapi 没有 WithDescription，
// 而字段说明对读文档的人是主要信息量，所以这里补一个短小的构造函数式辅助。
func described(s *openapi3.Schema, desc string) *openapi3.Schema {
	s.Description = desc
	return s
}
