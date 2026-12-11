// Package bridge 是插件与宿主的调用协议：动作注册表、能力方法（内部通道
// __plugin.call）判权、按 runtime 分派。
//
// 规则（plugins.md 第 6 节）：
//   - payload 与结果只能是 JSON 可序列化的值，过桥一律 JSON 字符串，宿主侧限 1MB；
//   - 未知动作返回 unknown action: <name>（部署配置错误，映射 500）；
//   - 只有权限允许（permissions 前缀匹配）的能力方法可被调用，越权 403 并记 warn；
//     动作 → 权限要求的映射在能力目录（internal/plugin/capabilities）显式登记，
//     调用期只查目录、不再从动作名推导（借鉴 songloft extractPermFromAction 的
//     强制映射教训：推导式判权让「加一个动作」隐式改变了权限语义）；未入目录的
//     动作回退按动作名判权（行为与旧版一致）；
//   - 特例判权在通用 Perm 之上叠加（都在派发前完成）：
//     · secret.get 是参数化权限（secret:<key>）：按 payload 里的 key 逐项精确
//     匹配 manifest 声明，未声明该 key 即拒绝——目录的 Perm 只是登记占位；
//     · http.request 在 Perm 之外还查宿主级域名白名单（plugin.allowed_http_hosts，
//     CallerOption 注入；白名单为空 = 拒绝全部）。动作实现层对私网段的 SSRF
//     阻断是另一道独立防线，与本处互为双保险；
//   - 内嵌引擎的 Promise 需要宿主泵：resolve 后必须再进一次执行才 drain 微任务；
//   - 动作在同一执行体内串行：一个执行体一把锁。
//
// 动作注册表由 bootstrap 构建，运行期只读。plugin 包不 import service：
// 动作体由外部以 ActionFunc 注入。
package bridge

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"example.com/app/internal/plugin/capabilities"
	"example.com/app/internal/plugin/sandbox"
)

// ActionFunc 是宿主登记的一个动作：payload 是 JSON，返回 JSON 结果。
type ActionFunc func(ctx context.Context, payload json.RawMessage) (json.RawMessage, error)

// Registry 是只读动作注册表（bootstrap 构建，加载后不再改）。
type Registry struct {
	mu      sync.RWMutex
	actions map[string]ActionFunc
}

// New 构造空注册表。
func New() *Registry { return &Registry{actions: map[string]ActionFunc{}} }

// Register 登记一个动作；同名重复直接 panic（装配期错误要早暴露）。
func (r *Registry) Register(name string, fn ActionFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, dup := r.actions[name]; dup {
		panic(fmt.Sprintf("bridge: 动作 %q 重复注册", name))
	}
	r.actions[name] = fn
}

// Lookup 查一个动作。
func (r *Registry) Lookup(name string) (ActionFunc, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	fn, ok := r.actions[name]
	return fn, ok
}

// Len 报告已登记的动作数（日志观测用）。
func (r *Registry) Len() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.actions)
}

// Caller 是插件侧的动作调用入口：校验权限，再派发到注册表。
type Caller struct {
	reg   *Registry
	log   *slog.Logger
	mu    sync.Mutex // 同一执行体串行（这里以宿主侧派发锁实现）
	callT time.Duration
	// httpHosts 是 http.request 的宿主级出站域名白名单（小写，段边界含子域）；
	// nil = 未配置（拒绝全部出站请求）。
	httpHosts map[string]bool
}

// CallerOption 定制派发器（可变参数追加在 NewCaller 之后，既有调用点零改动）。
type CallerOption func(*Caller)

// WithAllowedHTTPHosts 设置 http.request 的出站域名白名单。每项是裸域名
// （如 api.example.com，不带 scheme / 端口 / 路径），匹配按段边界、子域名放行
// （与 sandbox.AllowsNetHost 同语义）；传入 nil 或空清单 = 未配置，出站全部拒绝。
func WithAllowedHTTPHosts(hosts []string) CallerOption {
	return func(c *Caller) {
		if len(hosts) == 0 {
			return
		}
		c.httpHosts = make(map[string]bool, len(hosts))
		for _, h := range hosts {
			if h = strings.ToLower(strings.TrimSpace(h)); h != "" {
				c.httpHosts[h] = true
			}
		}
	}
}

// NewCaller 构造派发器。reg 可为 nil（无宿主动作的部署）：此时一切动作
// 按未知动作拒绝，不 panic。
func NewCaller(reg *Registry, log *slog.Logger, callTimeout time.Duration, opts ...CallerOption) *Caller {
	if callTimeout <= 0 {
		callTimeout = 5 * time.Second // 文档：动作默认 5s
	}
	if log == nil {
		log = slog.Default()
	}
	if reg == nil {
		reg = New()
	}
	c := &Caller{reg: reg, log: log, callT: callTimeout}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// Call 执行一次能力方法调用（插件代码经内部通道 __plugin.call 到这里）。
//
// payload / 结果都是 JSON 字符串；超限、越权、未知动作、超时的错误文案写进
// 返回的 error，插件侧拿到的就是这段前缀。
//
// 判权按能力目录（internal/plugin/capabilities）的映射：动作 → 能力权限要求
// （如 crm.customer.* → crm.customer）；未入目录的动作回退按动作名判权，
// 行为与旧版一致。插件须在 manifest 声明 action:call:<Perm> 或其前缀超集，
// 参数化能力（secret）除外——见 authorize。
func (c *Caller) Call(ctx context.Context, perms []string, action string, payload json.RawMessage) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if len(payload) > sandbox.MaxPayload {
		return nil, fmt.Errorf("payload 超过 %d 字节上限", sandbox.MaxPayload)
	}
	if _, ok := c.reg.Lookup(action); !ok {
		return nil, fmt.Errorf("unknown action: %s", action)
	}
	if err := c.authorize(perms, action, payload); err != nil {
		return nil, err
	}

	tctx, cancel := context.WithTimeout(ctx, c.callT)
	defer cancel()
	fn, _ := c.reg.Lookup(action)
	out, err := fn(tctx, payload)
	if err != nil {
		return nil, err
	}
	if len(out) > sandbox.MaxPayload {
		return nil, fmt.Errorf("结果超过 %d 字节上限", sandbox.MaxPayload)
	}
	return out, nil
}

// authorize 是调用期守门：通用 Perm 判权 + 特例动作叠加校验。越权返回与
// 旧版一致的 forbidden 文案（插件侧按前缀识别）。
func (c *Caller) authorize(perms []string, action string, payload json.RawMessage) error {
	if err := c.authorizeSpecial(perms, action, payload); err != nil {
		return err
	}
	if action == "secret.get" {
		// 参数化能力不走 action:call 判权：authorizeSpecial 已按 secret:<key>
		// 逐项校验完（manifest 的动作级 action:call:secret 声明不是它的口径）。
		return nil
	}
	key := capabilities.PermOf(action)
	if key == "" {
		key = action // 未入目录的动作：按动作名判权（与旧版行为一致）
	}
	if !sandbox.AllowsCall(perms, key) {
		c.log.Warn("插件动作越权", "action", action)
		return fmt.Errorf("forbidden action: %s", action)
	}
	return nil
}

// authorizeSpecial 处理目录判权之外的动作特例；未命中返回 nil（走通用路径）。
func (c *Caller) authorizeSpecial(perms []string, action string, payload json.RawMessage) error {
	switch action {
	case "secret.get":
		// 参数化权限：manifest 逐 key 声明 secret:<key>，payload 里的 key 必须
		// 精确命中其中一项（无通配、无前缀超集）。解析失败 / 缺 key 按越权拒绝。
		var req struct {
			Key string `json:"key"`
		}
		if err := json.Unmarshal(payload, &req); err != nil || req.Key == "" {
			c.log.Warn("插件动作越权", "action", action)
			return fmt.Errorf("forbidden action: %s", action)
		}
		if !sandbox.AllowsSecret(perms, req.Key) {
			c.log.Warn("插件动作越权", "action", action, "secret_key", req.Key)
			return fmt.Errorf("forbidden action: %s", action)
		}
		return nil

	case "http.request":
		// 白名单与 Perm 判权独立成两道：先查域名（不带凭据语义），再走通用
		// action:call:http.request 判权（在 authorize 主路径）。目标 host 取不出
		// （URL 非法 / 无 host）保守拒绝。
		host := httpTargetHost(payload)
		if !c.allowsHTTPHost(host) {
			c.log.Warn("插件动作越权", "action", action, "http_host", host)
			return fmt.Errorf("forbidden action: %s", action)
		}
		return nil
	}
	return nil
}

// allowsHTTPHost 判定出站域名是否在宿主白名单内（段边界、子域放行；与
// sandbox.AllowsNetHost 同语义）。白名单未配置 = 拒绝全部。
func (c *Caller) allowsHTTPHost(host string) bool {
	if host == "" || len(c.httpHosts) == 0 {
		return false
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if c.httpHosts[host] {
		return true
	}
	for h := range c.httpHosts {
		if strings.HasSuffix(host, "."+h) {
			return true
		}
	}
	return false
}

// httpTargetHost 从 http.request 的 payload 里取目标 URL 的 host；取不到返回 ""。
// 这里只读 url 字段做判权，不校验完整形状（那是动作实现的职责）。
func httpTargetHost(payload json.RawMessage) string {
	var req struct {
		Options struct {
			URL string `json:"url"`
		} `json:"options"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return ""
	}
	u, err := url.Parse(req.Options.URL)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// LookupHostAction 查宿主登记的动作（不经插件侧权限校验，供静态插件
// 直调宿主动作）。调用方自行做权限判定。
func (c *Caller) LookupHostAction(name string) (ActionFunc, bool) {
	return c.reg.Lookup(name)
}

// Runtime 与 Invoke 已下沉到 engine 包（engine.InitRuntime / Runtime.Invoke）：
// 引擎的 VM、ctx 注入与 Promise 泵都离不开具体引擎类型，留在 engine 才能守住
// 「引擎类型不出 engine 包」的边界。本包只保留动作注册表与派发守门。

// Bridge 实现了 engine.RuntimeOptions 的 Call 回调形态：把插件侧的
// (action, payloadJSON) 字符串桥接回宿主的注册表，并带上权限声明。
// （原 requires 字段已并入 permissions：动作调用守门只看 permissions。）
type Bridge struct {
	Caller *Caller
	Perms  []string
	// callCtx 是当前 HTTP 请求的上下文槽位（含鉴权 actor），由宿主在每次
	// InvokeHTTP 前绑定、后清除。装载期 onStart/onStop 等无请求场景不绑定，
	// Call 回退 context.Background()——动作实现收到无 actor 的 ctx 时按系统
	// 身份兜底（bootstrap 的动作实现口径）。请求经 serveCodedHTTP →
	// InvokeHTTP 串行（引擎运行时持 rt.mu），槽位的绑定 / 清除与 Call 读取
	// 之间不存在并发交叠。
	callCtx atomic.Pointer[context.Context]
}

// BindCallCtx 把一次 HTTP 请求的上下文（含鉴权 actor）绑定为后续 Call 的
// 基础 ctx，返回解除绑定的函数（defer 调用）。宿主 serveCodedHTTP 在
// InvokeHTTP 外层成对调用。
func (b *Bridge) BindCallCtx(ctx context.Context) (unbind func()) {
	b.callCtx.Store(&ctx)
	return func() { b.callCtx.Store(nil) }
}

// Call 是 engine.RuntimeOptions.Call 的适配器：字符串进出。
func (b *Bridge) Call(action, payloadJSON string) (string, error) {
	base := context.Background()
	if p := b.callCtx.Load(); p != nil {
		base = *p
	}
	out, err := b.Caller.Call(base, b.Perms, action, json.RawMessage(payloadJSON))
	if err != nil {
		return "", err
	}
	return string(out), nil
}
