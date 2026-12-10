// Package host 是插件宿主：从磁盘装载插件、落生命周期状态、服务 /x/<plugin>/...。
//
// 装载流程（plugins.md 第 5 节）：扫描目录 → manifest → verify（ZIP 摘要 +
// public/ 配额）→ build（default 有 entry 时 esbuild）→
// 初始化执行体 → ready。nodejs 缺二进制 / 单个插件装载失败 → degraded（不失败
// 不重启）；连续 3 次启动失败 → quarantined（进程内计数）。degraded 的 nodejs
// 插件找到二进制后可恢复：宿主用 Go 侧定时器每 30s 重试一次探测。
//
// /x/<plugin>/... 的裁决统一在宿主完成（plugins.md 第 2 节 + AGENTS.md 第 1 节），
// 顺序（正本 plugin-dev.md 6.1 节）：public/ 静态（最高）→ httpProxy 路由命中
// → 沙箱 dispatch → 404：
//   - public/<path>：包内静态出口（GET/HEAD；文件不存在与未启用同形 404）；
//   - httpProxy 路由：default 插件 setup 内 app.router.httpProxy(route, target)
//     声明的路由级反代，命中即整条转发（target + route 后剩余路径，原前缀记
//     X-Forwarded-Prefix），不再进插件代码；nodejs 插件整段转发到自起服务
//     （启动超时内经 GOWORK_PLUGIN_ENDPOINT 通知地址，超时未通知 → degraded）；
//   - default 有 entry 的插件（ctx 模型）：/x/<name>/<rest> 整段交给插件的
//     dispatch（原始 method/path/query/headers/body，响应由插件自管，见「HTTP
//     过桥协议」）；
//   - 静态插件（无 entry）：只暴露 public/ 静态文件；宿主动作映射由 coded
//     插件经 dispatch + __plugin.call 实现宿主动作，响应恒为 envelope JSON。
//
// 反代之前宿主已统一完成登录与 CSRF 鉴权，插件收到的是已鉴权请求，会话
// Cookie 不透传；未启用 / 未安装 / 已隔离 / 降级一律 404，不区分原因；未知
// 动作（部署配置错误）500，越权 403（宿主记 warn），处理超时 504。
package host

import (
	"context"
	crand "crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	neturl "net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"example.com/app/internal/plugin/bridge"
	"example.com/app/internal/plugin/builder"
	"example.com/app/internal/plugin/engine"
	"example.com/app/internal/plugin/manifest"
	"example.com/app/internal/plugin/node"
	"example.com/app/internal/plugin/registry"
	"example.com/app/internal/plugin/sandbox"
	"example.com/app/internal/plugin/static"
	"example.com/app/internal/server/ctxs"
)

// identityHeaders 是宿主 → 插件的身份透传头（AGENTS.md 插件一节欠账）：
// serveHTTP 在进插件（dispatch / 反代）之前把已鉴权身份写进请求头，
// HTTPRequest.headers 与反代目标看到的是同一组。X- 开头保证与宿主原请求头
// 不可能撞名（宿主会剥 Cookie，插件侧不会拿到原始凭据）；空值不下发。
//
// 插件侧约定（ai / documents）：teamId 取 X-Team-Id（缺省 default）；
// canManage = X-Iam-Permissions 含 system.settings.manage（宿主服务端同码表）。
var identityHeaders = struct{ UserID, Name, TeamID, Role, IamSource, IamPermissions string }{
	UserID:         "X-User-Id",
	Name:           "X-User-Name",
	TeamID:         "X-Team-Id",
	Role:           "X-User-Role",
	IamSource:      "X-Iam-Source",
	IamPermissions: "X-Iam-Permissions",
}

// Config 是宿主配置。
type Config struct {
	// Dir 是插件根目录（每个插件一个子目录）。
	Dir string
	// Enabled 是启用清单；缺失或空 = 全部不启用（白名单语义）。
	Enabled map[string]bool
	// QuarantineAfter 是连续启动失败多少次后隔离；0 取默认 3。
	QuarantineAfter int
	// CallTimeout 是动作调用超时；0 取 3s（处理请求）。初始化固定 10s。
	CallTimeout time.Duration
	// HTTPProxyNotifyTimeout 是 httpProxy: dynamic 插件启动后通知服务地址的时限；
	// 0 取 15s。超时未通知 → degraded。
	HTTPProxyNotifyTimeout time.Duration
	// HTTPProxyIdleTimeout 是 dynamic proxy 插件连续无请求的回收时限；0 取 10 分钟。
	// 到时宿主停掉子进程，下一次请求按 degraded 重试链路重新拉起。
	HTTPProxyIdleTimeout time.Duration
	// HTTPProxyEnv 是注入全部 dynamic proxy 子进程的额外环境变量（部署层配置）。
	HTTPProxyEnv []string
	// RuntimeDir 是装载期预构建产物的根目录；0 值取 "runtime/plugins"（相对
	// 进程工作目录，New 里转绝对路径）。每个插件一个子目录，goja 的 IIFE 与
	// node 的 CJS 产物都写在这里——插件源码目录保持纯源码。
	RuntimeDir string
}

// Host 管理插件装载与 HTTP 分派。
type Host struct {
	cfg   Config
	reg   *registry.Registry
	log   *slog.Logger
	calls *bridge.Caller
	eng   engine.Engine

	// bridgeHTTP 是 nodejs 插件的动作调用通道（goja 走注入的 __plugin.call，
	// node 子进程拿不到宿主内存，改走本机回环 HTTP——见 serveBridge）。
	bridgeHTTP *http.Server
	bridgeAddr string
	bridgeTok  map[string]string // plugin → 每次装载期生成的调用令牌

	mu       sync.Mutex
	runtimes map[string]*engine.Runtime // name → default 执行体（ready 才有）
	servers  map[string]*serverState    // name → 反代目标（nodejs 含子进程；default 含执行体）
	pub      map[string]*static.Snapshot
	failCnt  map[string]int
	// manifests 是已装载插件的 manifest（nodejs 动作通道取权限声明用）。
	manifests map[string]*manifest.Manifest
	stopCh    chan struct{}
	stopOnce  sync.Once
}

// serverState 是一个插件的运行期反代状态。两种形态：
//   - nodejs：srv 非 nil（长驻子进程），proxyURL = 自起服务通知地址，整段转发
//     （隐式 route "/"：/x/<name>/<rest> → proxyURL + /<rest>）；
//   - default：srv 为 nil，proxyRoutes = setup 内 app.router.httpProxy 声明的
//     路由级反代表（注册顺序），命中才转发，未命中仍走沙箱 dispatch。
type serverState struct {
	srv         *node.Server            // nodejs 非 nil；default 为 nil
	proxyURL    string                  // nodejs：自起服务地址（通知协议 GOWORK_PLUGIN_ENDPOINT）
	proxyRoutes []engine.HTTPProxyRoute // default：路由级反代表
	lastUsed    time.Time
}

// New 构造宿主。动作注册表可为 nil（没有任何宿主动作时的合法形态）。
func New(cfg Config, actions *bridge.Registry, log *slog.Logger) *Host {
	if log == nil {
		log = slog.Default()
	}
	if cfg.CallTimeout <= 0 {
		cfg.CallTimeout = 3 * time.Second
	}
	if cfg.QuarantineAfter <= 0 {
		cfg.QuarantineAfter = 3
	}
	// 相对路径在子进程（工作目录不同）里会解析错位，装载前统一转绝对路径。
	if cfg.Dir != "" {
		if abs, err := filepath.Abs(cfg.Dir); err == nil {
			cfg.Dir = abs
		}
	}
	if cfg.HTTPProxyNotifyTimeout <= 0 {
		cfg.HTTPProxyNotifyTimeout = 15 * time.Second
	}
	if cfg.HTTPProxyIdleTimeout <= 0 {
		cfg.HTTPProxyIdleTimeout = 10 * time.Minute
	}
	if cfg.RuntimeDir == "" {
		cfg.RuntimeDir = "runtime/plugins"
	}
	if abs, err := filepath.Abs(cfg.RuntimeDir); err == nil {
		cfg.RuntimeDir = abs
	}
	h := &Host{
		cfg:       cfg,
		reg:       registry.New(),
		log:       log,
		calls:     bridge.NewCaller(actions, log, 5*time.Second),
		eng:       engine.New(),
		runtimes:  map[string]*engine.Runtime{},
		servers:   map[string]*serverState{},
		pub:       map[string]*static.Snapshot{},
		failCnt:   map[string]int{},
		manifests: map[string]*manifest.Manifest{},
		stopCh:    make(chan struct{}),
		bridgeTok: map[string]string{},
	}
	// 动作调用通道只在登记了宿主动作时起（空注册表起服务也没人调得到）。
	if actions != nil && actions.Len() > 0 {
		if addr, err := h.startBridgeHTTP(); err == nil {
			h.bridgeAddr = addr
		} else {
			log.Warn("动作调用通道启动失败，nodejs 插件的 ctx.call 将不可用", "err", err)
		}
	}
	return h
}

// Registry 暴露生命周期状态（健康检查 / 运维查询用）。
func (h *Host) Registry() *registry.Registry { return h.reg }

// ---- nodejs 动作调用通道 ----------------------------------------------------
//
// goja 插件的 ctx.call 走宿主注入的 __plugin.call（同进程内存直调）；nodejs
// 插件跑在子进程里，够不到宿主内存，改走本机回环 HTTP：宿主起一个只绑
// 127.0.0.1 的调用端点，装载 nodejs 插件时经环境变量 GOWORK_BRIDGE_URL 下发
// 地址与令牌，nodejs 外壳据此注入 __plugin.call（POST JSON）。
//
// 安全面很窄：只绑回环、令牌只在宿主内存与子进程环境里、动作派发仍走 Caller
// 的权限守门（manifest 的 action:call:*）与 1MB 限额。

func (h *Host) startBridgeHTTP() (string, error) {
	mux := http.NewServeMux()
	mux.HandleFunc("/call", h.serveBridge)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	h.bridgeHTTP = &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		_ = h.bridgeHTTP.Serve(ln)
	}()
	return "http://" + ln.Addr().String(), nil
}

// bridgeEnvFor 返回装载 nodejs 插件时要追加的动作通道环境变量；
// 通道未启动 / 不是 nodejs 插件时返回 nil。
func (h *Host) bridgeEnvFor(name string) []string {
	if h.bridgeAddr == "" {
		return nil
	}
	tok, _ := cryptoRandToken()
	h.mu.Lock()
	h.bridgeTok[name] = tok
	h.mu.Unlock()
	return []string{
		"GOWORK_BRIDGE_URL=" + h.bridgeAddr + "/call",
		"GOWORK_BRIDGE_TOKEN=" + tok,
		"GOWORK_PLUGIN_NAME=" + name,
	}
}

// serveBridge 处理子进程的动作调用：POST body 是 {action, payload} JSON。
// 令牌与插件名必须成对匹配（防串插件调用），派发走 Caller（权限 + 限额 + 串行）。
func (h *Host) serveBridge(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	plugin := r.URL.Query().Get("plugin")
	tok := r.Header.Get("X-Bridge-Token")
	h.mu.Lock()
	want, ok := h.bridgeTok[plugin]
	h.mu.Unlock()
	if !ok || want == "" || tok != want {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	var req struct {
		Action  string          `json:"action"`
		Payload json.RawMessage `json:"payload"`
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, sandbox.MaxPayload+64<<10))
	if err != nil {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		return
	}
	if err := json.Unmarshal(body, &req); err != nil || req.Action == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	m, ok := h.manifestOf(plugin)
	if !ok {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	out, err := h.calls.Call(r.Context(), m.Permissions, req.Action, req.Payload)
	if err != nil {
		h.log.Warn("nodejs 动作调用失败", "plugin", plugin, "action", req.Action, "err", err)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":` + strconv.Quote(err.Error()) + `}`))
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(out)
}

// manifestOf 读已装载插件的 manifest（只取权限声明；不存在返回 false）。
func (h *Host) manifestOf(name string) (*manifest.Manifest, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, ok := h.manifests[name]
	return m, ok
}

// cryptoRandToken 生成 128-bit 十六进制随机令牌。
func cryptoRandToken() (string, error) {
	b := make([]byte, 16)
	if _, err := crand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// Start 装载全部启用的插件并启动 degraded 重试循环。
// 单个插件失败只记日志并落状态，不阻断其余插件。
func (h *Host) Start() {
	h.LoadAll()
	go h.retryDegradedNodeJS()
	go h.reapIdleServers()
}

// LoadAll 扫描插件目录并装载全部启用的插件。
func (h *Host) LoadAll() {
	entries, err := os.ReadDir(h.cfg.Dir)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			h.log.Error("扫描插件目录失败", "dir", h.cfg.Dir, "err", err)
		}
		return
	}
	for _, e := range entries {
		if !e.IsDir() || !h.cfg.Enabled[e.Name()] {
			continue // 未启用的插件不装载，请求一律 404
		}
		if err := h.Load(e.Name()); err != nil {
			h.log.Error("装载插件失败", "plugin", e.Name(), "err", err)
		}
	}
}

// loadManifest 提取插件 manifest：事实源是 entry 的 definePlugin 定义
// （plugins.md 第 4 节）。plugin.json 不再是合法声明来源——出现即拒绝，不猜
// 意图（旧包形态必须迁移到 index.{ts,js,cjs,mjs}）。
func loadManifest(dir string) (*manifest.Manifest, error) {
	if _, statErr := os.Stat(filepath.Join(dir, "plugin.json")); statErr == nil {
		return nil, fmt.Errorf("检测到 plugin.json：新包形态已废除 plugin.json，请在 index.{ts,js,cjs,mjs} 里用 definePlugin 声明")
	}
	return manifest.Eval(dir)
}

// Load 装载单个插件：manifest → verify → build → init → ready。
func (h *Host) Load(name string) error {
	dir := filepath.Join(h.cfg.Dir, name)
	m, err := loadManifest(dir)
	if err != nil {
		// manifest 失败没有名字可用（eval 前不知 name）→ 记一条占位记录，
		// 让 markFailure 的计数照常推进（连续 3 次 → quarantined）。
		h.reg.Upsert(registry.Plugin{Name: name, Dir: dir, State: registry.StateBuildFailed})
		h.markFailure(name, dir, nil)
		return err
	}

	// verify：entry 源码摘要（防篡改比对由部署层拿登记值做，这里负责计算）。
	// entry 对所有插件必填（manifest 校验保证非空）。
	src, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(m.Entry)))
	if err != nil {
		h.reg.Upsert(registry.Plugin{Name: m.Name, Dir: dir, State: registry.StateBuildFailed})
		h.markFailure(name, dir, m)
		return fmt.Errorf("读取 entry: %w", err)
	}
	sum := sha256.Sum256(src)
	entrySHA := hex.EncodeToString(sum[:])

	// public/ 配额（无 public/ 时返回空快照，不报错）。
	snap, err := static.Scan(dir, m.PublicDir)
	if err != nil {
		h.reg.Upsert(registry.Plugin{Name: m.Name, Dir: dir, State: registry.StateBuildFailed})
		h.markFailure(name, dir, m)
		return err
	}

	rec := registry.Plugin{
		Name: m.Name, Version: m.Version, Runtime: m.Runtime,
		State: registry.StateVerified, Dir: dir,
		EntrySHA256: entrySHA, PublicDir: m.PublicDir,
		Permissions: m.Permissions,
	}
	// manifest 存旁表（nodejs 动作通道按它做权限守门；Unload 时清除）。
	h.mu.Lock()
	h.manifests[name] = m
	h.mu.Unlock()

	switch {
	case m.Runtime == manifest.RuntimeDefault:
		res, err := builder.Build(dir, m.Entry)
		if err != nil {
			rec.State = registry.StateBuildFailed
			h.reg.Upsert(rec)
			h.markFailure(name, dir, m)
			return fmt.Errorf("构建失败: %w", err)
		}
		// 防篡改比对：entry 摘要与构建期值不一致 = 包在 verify 与 build 之间被动过。
		if res.EntrySHA256 != rec.EntrySHA256 {
			h.markFailure(name, dir, m)
			return fmt.Errorf("entry 摘要不一致（verify=%s build=%s）", rec.EntrySHA256, res.EntrySHA256)
		}
		// 预构建产物落盘（runtime/plugins/<name>/，goja 执行 IIFE）。
		if _, err := h.writeBundle(m.Name, "index.js", res.Bundle); err != nil {
			rec.State = registry.StateBuildFailed
			h.reg.Upsert(rec)
			h.markFailure(name, dir, m)
			return fmt.Errorf("写入预构建产物: %w", err)
		}
		rt, err := engine.InitRuntime(h.eng, res.Bundle, engine.RuntimeOptions{
			Name:        m.Name,
			Version:     m.Version,
			Permissions: m.Permissions,
			Call:        (&bridge.Bridge{Caller: h.calls, Perms: m.Permissions}).Call,
			Log:         h.log,
		}, 10*time.Second)
		if err != nil {
			rec.State = registry.StateDegraded
			h.reg.Upsert(rec)
			h.setSide(m.Name, nil, snap)
			h.markFailure(name, dir, m)
			return fmt.Errorf("初始化执行体失败: %w", err)
		}
		// setup 内 app.router.httpProxy(route, target) 声明的路由级反代表：
		// 命中的路由整条转发（不进沙箱），未命中仍走 dispatch。无声明 = 纯
		// coded 插件，/x/<name>/<rest> 全部进沙箱。
		routes := rt.DeclaredHTTPProxies()
		if len(routes) > 0 {
			h.reg.Upsert(rec)
			h.setSide(m.Name, rt, snap)
			h.mu.Lock()
			h.servers[m.Name] = &serverState{proxyRoutes: routes, lastUsed: time.Now()}
			h.mu.Unlock()
		} else {
			rec.State = registry.StateReady
			h.reg.Upsert(rec)
			h.setSide(m.Name, rt, snap)
		}
		h.reg.SetState(m.Name, registry.StateReady)
		return nil

	case m.Runtime == manifest.RuntimeNodeJS:
		bin, err := exec.LookPath("node")
		if err != nil {
			// 缺 Node 二进制：degraded 而不是启动失败（文档 8.2 节）。
			rec.State = registry.StateDegraded
			h.reg.Upsert(rec)
			h.setSide(m.Name, nil, snap)
			h.log.Warn("nodejs 插件缺 Node 二进制，进入 degraded", "plugin", m.Name)
			return nil
		}
		// 预构建：把源码 bundle 成 CJS（platform=node）写入
		// runtime/plugins/<name>/，node 子进程直接执行产物——插件包内不需要
		// node_modules，SDK 在构建期 bundle 进产物（与 default 共用同一份实现）。
		res, err := builder.BuildNodeBundle(dir, m.Entry)
		if err != nil {
			rec.State = registry.StateBuildFailed
			h.reg.Upsert(rec)
			h.setSide(m.Name, nil, snap)
			h.markFailure(name, dir, m)
			return fmt.Errorf("构建失败: %w", err)
		}
		bundlePath, err := h.writeBundle(m.Name, "index.cjs", res.Bundle)
		if err != nil {
			rec.State = registry.StateBuildFailed
			h.reg.Upsert(rec)
			h.setSide(m.Name, nil, snap)
			h.markFailure(name, dir, m)
			return fmt.Errorf("写入预构建产物: %w", err)
		}
		h.reg.Upsert(rec)
		h.setSide(m.Name, nil, snap)
		// nodejs 插件一律拉起长驻子进程执行产物：构建期注入的外壳自起本机
		// HTTP 服务并在启动超时内经通知行（stdout GOWORK_PLUGIN_ENDPOINT）通知
		// 宿主地址；超时未通知 → degraded（走重试链路）。
		if err := h.startProxyServer(m, dir, bin, bundlePath); err != nil {
			h.markFailure(name, dir, m)
			return fmt.Errorf("nodejs 插件启动失败: %w", err)
		}
		return nil
	}
	h.markFailure(name, dir, m)
	return fmt.Errorf("插件 %s 的 runtime %q 未知", name, m.Runtime)
}

// setSide 原子地更新插件的运行期旁表（runtimes / servers / pub），并清失败计数。
// 清掉 servers 时会顺手停掉旧子进程。
func (h *Host) setSide(name string, rt *engine.Runtime, snap *static.Snapshot) {
	h.mu.Lock()
	if rt != nil {
		h.runtimes[name] = rt
	} else {
		delete(h.runtimes, name)
	}
	var old *serverState
	if ss, ok := h.servers[name]; ok {
		delete(h.servers, name)
		old = ss
	}
	h.pub[name] = snap
	delete(h.failCnt, name)
	h.mu.Unlock()
	if old != nil {
		old.srv.Close()
	}
}

// writeBundle 把预构建产物写入 runtime/plugins/<name>/<file> 并返回绝对路径。
// 目录按需创建，旧文件直接覆盖（重新装载 = 重新构建）。
func (h *Host) writeBundle(name, file string, bundle []byte) (string, error) {
	pluginDir := filepath.Join(h.cfg.RuntimeDir, name)
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(pluginDir, file)
	if err := os.WriteFile(path, bundle, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// startProxyServer 为 nodejs 插件拉起长驻子进程（执行预构建产物 bundlePath），
// 并等待插件在 HTTPProxyNotifyTimeout 内经通知行（stdout GOWORK_PLUGIN_ENDPOINT）
// 通知服务地址（构建期注入的外壳自起的服务；宿主只接受本机回环目标）。
// 超时未通知 → degraded（插件进程被停掉，走重试链路重新装载）。
func (h *Host) startProxyServer(m *manifest.Manifest, dir, bin, bundlePath string) error {
	srv, err := node.StartServer(node.ServerConfig{
		NodeBin:   bin,
		Entry:     bundlePath,
		Dir:       dir,
		Env:       append(h.cfg.HTTPProxyEnv, h.bridgeEnvFor(m.Name)...),
		StderrLog: slogWriter{h.log},
		OnExit: func() {
			// 子进程意外退出：落 degraded，路由立即 404，由重试循环恢复。
			h.proxyDied(m.Name)
		},
	})
	if err != nil {
		return err
	}
	// OnExit 在 cmd.Start 后立刻可能触发；先落旁表再挂接收器，避免通知/退出
	// 与旁表写入交错。
	h.mu.Lock()
	h.servers[m.Name] = &serverState{srv: srv, lastUsed: time.Now()}
	h.mu.Unlock()
	// 先挂宿主端通知接收器，再等通知（防竞态：插件可能在等待前就通知了）。
	srv.SetHostAccept(func(u string) bool {
		// 只接受 http://127.0.0.1 与 http://localhost 目标（插件自己的回环
		// 地址）；别的协议/主机一律拒收。
		pu, err := neturl.Parse(u)
		if err != nil || pu.Scheme != "http" || (pu.Hostname() != "127.0.0.1" && pu.Hostname() != "localhost") {
			return false
		}
		h.mu.Lock()
		ss, ok := h.servers[m.Name]
		if ok {
			ss.proxyURL = u
		}
		h.mu.Unlock()
		return ok
	})
	// 通知等待：超时未通知即 degraded。
	if err := srv.WaitEndpoint(h.cfg.HTTPProxyNotifyTimeout); err != nil {
		h.mu.Lock()
		ss := h.servers[m.Name]
		delete(h.servers, m.Name)
		h.mu.Unlock()
		if ss != nil {
			ss.srv.Close()
		}
		h.reg.SetState(m.Name, registry.StateDegraded)
		h.log.Warn("httpProxy 插件未在时限内通知服务地址，进入 degraded", "plugin", m.Name)
		return err
	}
	h.reg.SetState(m.Name, registry.StateReady)
	return nil
}

// slogWriter 把 slog.Logger 包成 io.Writer（子进程 stderr 逐行进宿主日志）。
type slogWriter struct{ l *slog.Logger }

func (w slogWriter) Write(p []byte) (int, error) {
	w.l.Warn("插件子进程输出", "out", strings.TrimRight(string(p), "\n"))
	return len(p), nil
}

// proxyDied 在 nodejs proxy 子进程退出时把插件落 degraded。
func (h *Host) proxyDied(name string) {
	h.mu.Lock()
	ss, ok := h.servers[name]
	if ok {
		delete(h.servers, name)
	}
	h.mu.Unlock()
	if ok {
		ss.srv.Close()
		h.reg.SetState(name, registry.StateDegraded)
		h.log.Warn("httpProxy 插件进程退出，进入 degraded", "plugin", name)
	}
}

// reapIdleServers 周期回收空闲的 nodejs proxy 子进程：连续 HTTPProxyIdleTimeout
// 没有请求的插件停掉进程并落 degraded，下次请求按重试链路重新拉起。
// default 声明模式（无子进程）不受空闲回收影响。
func (h *Host) reapIdleServers() {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-h.stopCh:
			return
		case <-t.C:
			h.mu.Lock()
			var dead []string
			for name, ss := range h.servers {
				if ss.srv != nil && time.Since(ss.lastUsed) > h.cfg.HTTPProxyIdleTimeout {
					delete(h.servers, name)
					dead = append(dead, name)
				}
			}
			h.mu.Unlock()
			for _, name := range dead {
				h.proxyDied(name)
			}
		}
	}
}

// retryDegradedNodeJS 每 30s 重试一次 degraded 的 nodejs 插件（文档 5 节）：
// 二进制就位 → 重新装载；连续 3 次失败 → quarantined，退出循环。
func (h *Host) retryDegradedNodeJS() {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-h.stopCh:
			return
		case <-t.C:
			for _, p := range h.reg.List() {
				if p.State != registry.StateDegraded || p.Runtime != manifest.RuntimeNodeJS {
					continue
				}
				if _, err := exec.LookPath("node"); err == nil {
					if err := h.Load(p.Name); err != nil {
						h.log.Warn("nodejs 插件重试装载失败", "plugin", p.Name, "err", err)
					}
					continue
				}
				h.mu.Lock()
				h.failCnt[p.Name]++
				stop := h.failCnt[p.Name] >= h.cfg.QuarantineAfter
				h.mu.Unlock()
				if stop {
					if h.reg.SetState(p.Name, registry.StateQuarantined) {
						h.log.Warn("nodejs 插件重试连续失败，进入隔离", "plugin", p.Name)
					}
				}
			}
		}
	}
}

// markFailure 记一次启动失败；连续 QuarantineAfter 次进入隔离。
func (h *Host) markFailure(name, dir string, m *manifest.Manifest) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.failCnt[name]++
	if h.failCnt[name] < h.cfg.QuarantineAfter {
		if h.reg.Has(name) {
			h.reg.SetState(name, registry.StateDegraded)
		}
		return
	}
	rec := h.reg.Get(name)
	if rec.Name == "" {
		rec = registry.Plugin{Name: name, Dir: dir}
		if m != nil {
			rec.Version = m.Version
		}
	}
	rec.State = registry.StateQuarantined
	h.reg.Upsert(rec)
	h.log.Warn("插件连续启动失败，进入隔离", "plugin", name, "count", h.failCnt[name])
}

// Quarantine 把插件移入隔离区：立即 404，执行体销毁。
func (h *Host) Quarantine(name string) bool {
	if !h.reg.SetState(name, registry.StateQuarantined) {
		return false
	}
	h.killSide(name)
	return true
}

// Stop 禁用插件：执行体销毁、状态置 disabled、路由 404。
func (h *Host) Stop(name string) bool {
	if !h.reg.SetState(name, registry.StateDisabled) {
		return false
	}
	h.killSide(name)
	return true
}

// killSide 销毁插件的全套执行体（内嵌 runtime / dynamic proxy 子进程）。
// 调用前先落状态（路由已 404）；rt.Close 内部先 onStop 再销毁，本函数在锁外调它。
func (h *Host) killSide(name string) {
	h.mu.Lock()
	rt := h.runtimes[name]
	delete(h.runtimes, name)
	ss, hasSS := h.servers[name]
	if hasSS {
		delete(h.servers, name)
	}
	h.mu.Unlock()
	if rt != nil {
		rt.Close()
	}
	if hasSS && ss.srv != nil {
		ss.srv.Close()
	}
}

// Close 停止重试循环并销毁全部执行体。
func (h *Host) Close() {
	h.stopOnce.Do(func() { close(h.stopCh) })
	h.mu.Lock()
	rts := h.runtimes
	h.runtimes = map[string]*engine.Runtime{}
	servers := h.servers
	h.servers = map[string]*serverState{}
	h.manifests = map[string]*manifest.Manifest{}
	h.bridgeTok = map[string]string{}
	h.mu.Unlock()
	if h.bridgeHTTP != nil {
		_ = h.bridgeHTTP.Close()
	}
	for _, rt := range rts {
		rt.Close()
	}
	for _, ss := range servers {
		if ss.srv != nil {
			ss.srv.Close()
		}
	}
}

// ---- HTTP ----

// Handler 返回挂在 /x/ 下的 http.Handler；请求路径带不带 /x/ 前缀都能处理。
func (h *Host) Handler() http.Handler {
	return http.HandlerFunc(h.serveHTTP)
}

func (h *Host) serveHTTP(w http.ResponseWriter, r *http.Request) {
	// 形如 /x/<plugin>/<rest>；挂载点把 /x/ 交给这里，也可能整段进来
	// （测试直调），两种都剥掉前缀。
	seg := strings.TrimPrefix(r.URL.Path, "/x/")
	seg = strings.TrimPrefix(seg, "/")
	parts := strings.SplitN(seg, "/", 2)
	name := parts[0]
	rest := ""
	if len(parts) == 2 {
		rest = parts[1]
	}

	// 身份透传（AGENTS.md 插件一节欠账）：挂载点已用 middleware.Auth 鉴权，
	// 这里把登录身份写进请求头下发给插件（HTTPRequest.headers 与反代目标同源）。
	// 凭据（RawToken / Cookie）不透传——插件拿到的只是判定结果。无身份（测试直调
	// 未包 Auth）时保持原样，插件按匿名处理。
	if p, ok := ctxs.ActorFrom(r.Context()); ok {
		r.Header.Set(identityHeaders.UserID, p.UserID)
		r.Header.Set(identityHeaders.Name, p.Name)
		r.Header.Set(identityHeaders.TeamID, p.TeamID())
		r.Header.Set(identityHeaders.Role, p.Role)
		r.Header.Set(identityHeaders.IamSource, p.IamSource())
		// 权限码逐个下发（multi-value 头）：插件侧 canManage = 包含 system.settings.manage。
		if p.User != nil {
			for _, scopes := range p.User.IamPermissions {
				for _, perm := range scopes {
					r.Header.Add(identityHeaders.IamPermissions, perm)
				}
			}
		}
	}

	rec := h.reg.Get(name)
	switch {
	case rec.Name == "":
		notFound(w) // 未安装
		return
	case rec.State != registry.StateReady:
		notFound(w) // 未启用 / 已隔离 / 降级一律 404，不区分原因
		return
	}

	// 静态路由（public/）最高优先（正本 plugin-dev.md 6.1 节）；文件不存在时
	// servePublic 内部已 404（与路由未命中同一形状）。
	if rest == "public" || strings.HasPrefix(rest, "public/") {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			writeErr(w, http.StatusMethodNotAllowed, "静态资源只支持 GET / HEAD")
			return
		}
		h.servePublic(w, rec, strings.TrimPrefix(rest, "public/"))
		return
	}

	// 反代路由裁决（次高）：default 插件按声明的反代表逐条匹配（注册顺序，
	// {param} 语义与普通路由一致）；nodejs 插件隐式整段转发（隐式 route "/"）。
	// 命中即整条转发，不再进入插件的任何代码。宿主鉴权已在前置中间件完成，
	// 会话 Cookie 不透传。
	h.mu.Lock()
	ss := h.servers[name]
	h.mu.Unlock()
	if ss != nil {
		if ss.srv != nil && ss.proxyURL != "" {
			// nodejs：整段转发到自起服务（空闲回收按这次使用续期）。
			h.mu.Lock()
			ss.lastUsed = time.Now()
			h.mu.Unlock()
			h.serveProxy(w, r, name, ss.proxyURL, rest)
			return
		}
		if hit := matchProxyRoute(ss.proxyRoutes, rest); hit != nil {
			// default：路由级转发，目标 = target + 剩余路径。
			h.serveProxy(w, r, name, hit.target, hit.rest)
			return
		}
	}

	// coded 插件（default）：整段交给插件的 dispatch（统一上下文 ctx 模型）。
	if rec.Runtime == manifest.RuntimeDefault {
		h.serveCodedHTTP(w, r, rec, rest)
		return
	}

	// 其余形态没有 /x/<name>/* 出口（manifest 校验保证不会到这）。
	notFound(w)
}

// proxyHit 是一次反代路由命中：转发目标与目标侧路径。
type proxyHit struct {
	target string
	rest   string
}

// matchProxyRoute 在插件的反代路由表里按注册顺序找第一个命中的路由。
// route 段匹配语义与 SDK 路由一致：按 / 切段、{param} 通配一段、段数相等；
// 命中后 rest = target + route 之后的剩余路径（/db 命中 /db/query → /query）。
// route 为 "/"（或空）时整段转发（nodejs 隐式模式同形）。
func matchProxyRoute(routes []engine.HTTPProxyRoute, rest string) *proxyHit {
	pathOnly := strings.SplitN(rest, "?", 2)[0]
	segs := strings.Split(strings.Trim(pathOnly, "/"), "/")
	if len(segs) == 1 && segs[0] == "" {
		segs = nil
	}
	for _, rt := range routes {
		routeSegs := strings.Split(strings.Trim(rt.Route, "/"), "/")
		if len(routeSegs) == 1 && routeSegs[0] == "" {
			routeSegs = nil // route "/"：通配整段
		}
		if len(routeSegs) > len(segs) {
			continue
		}
		// 前缀匹配：route 段逐一比对（{param} 通配），剩余段作为转发路径。
		matched := true
		for i, rs := range routeSegs {
			if strings.HasPrefix(rs, "{") && strings.HasSuffix(rs, "}") {
				continue
			}
			if rs != segs[i] {
				matched = false
				break
			}
		}
		if !matched {
			continue
		}
		restSegs := segs[len(routeSegs):]
		rest := "/" + strings.Join(restSegs, "/")
		if routeSegs == nil {
			rest = "/" + strings.Join(segs, "/")
		}
		return &proxyHit{target: rt.Target, rest: rest}
	}
	return nil
}

// serveProxy 把请求转发到 target + rest（default：httpProxy 命中 route 的剩余
// 路径；nodejs：自起服务的整段路径）。走到这里时宿主的登录与 CSRF 鉴权已经
// 完成（Fuego 中间件链在前），插件收到的是已鉴权请求；目标侧看到的路径不含
// /x/<name> 前缀，原前缀记到 X-Forwarded-Prefix。target 非法 / nodejs 服务
// 未通知 → 404（与未启用同一形状，不区分原因）。
func (h *Host) serveProxy(w http.ResponseWriter, r *http.Request, name, target, rest string) {
	// nodejs 未通知地址时不会进到这里（裁决要求 proxyURL 非空）；default 的
	// target 由 SDK 构建期校验（http/https、端口 0 拒绝），这里兜底再验一次。
	pu, err := neturl.Parse(target)
	if err != nil || pu == nil || (pu.Scheme != "http" && pu.Scheme != "https") {
		notFound(w)
		return
	}
	proxy := httputil.NewSingleHostReverseProxy(pu)
	// 插件服务只看到自己名下的路径：宿主已裁决过的转发路径直接生效
	// （default 命中 /db → 请求 /db/query 转发 /query；nodejs 整段转发
	// /api/... → /api/...）。原前缀记到 X-Forwarded-Prefix，插件要拼
	// 绝对地址时可还原。
	if rest == "" {
		rest = "/"
	} else if !strings.HasPrefix(rest, "/") {
		rest = "/" + rest
	}
	r.URL.Path = rest
	r.Header.Set("X-Forwarded-Prefix", "/x/"+name)
	// 不透传宿主会话 cookie：插件收到的请求已经鉴权，凭据不出宿主。
	r.Header.Del("Cookie")
	r.RequestURI = ""
	proxy.ServeHTTP(w, r)
}

// codedReqMaxBody 是 dispatch 模式下请求体的字节上限。
const codedReqMaxBody = sandbox.MaxPayload

// serveCodedHTTP 把原始 HTTP 请求交给插件的 dispatch（统一上下文 ctx 模型），
// 并把插件返回的 Response 原样写出（宿主只补 X-Request-ID 与缺省
// Content-Type）。请求/响应过桥形状见 plugins.md「HTTP 过桥协议」；框架层
// 错误（超限 413、超时 504、插件异常 500）仍走 {message} 形状。
func (h *Host) serveCodedHTTP(w http.ResponseWriter, r *http.Request, rec registry.Plugin, rest string) {
	h.mu.Lock()
	rt := h.runtimes[rec.Name]
	h.mu.Unlock()
	if rt == nil {
		notFound(w)
		return
	}

	// 组 HTTPRequest JSON：query 保多值、headers 小写键剥 Cookie、body UTF-8 文本。
	var bodyText string
	if r.Body != nil && r.Method != http.MethodGet && r.Method != http.MethodHead {
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, codedReqMaxBody))
		if err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				writeErr(w, http.StatusRequestEntityTooLarge,
					fmt.Sprintf("请求体超过 %d 字节上限", codedReqMaxBody))
				return
			}
			writeErr(w, http.StatusBadRequest, "读取请求体失败")
			return
		}
		bodyText = string(raw)
	}
	reqHeaders := map[string]string{}
	for k, v := range r.Header {
		lk := strings.ToLower(k)
		if lk == "cookie" {
			continue // 凭据不出宿主（与 serveProxy 一致）
		}
		reqHeaders[lk] = strings.Join(v, ", ")
	}
	reqJSON, err := json.Marshal(map[string]any{
		"method": r.Method,
		"path":   "/" + rest,
		// 完整请求地址含 query（SDK 的 req.url，Express 对齐；path 无 query）。
		"url":     r.URL.RequestURI(),
		"query":   r.URL.Query(),
		"headers": reqHeaders,
		"body":    bodyText,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "服务器内部错误")
		return
	}

	// 处理请求超时（plugins.md 5 节）：default 执行体吃 CallTimeout。
	ctx, cancel := context.WithTimeout(r.Context(), h.cfg.CallTimeout)
	defer cancel()
	frame, binBody, err := rt.InvokeHTTP(ctx, string(reqJSON))
	if err != nil {
		h.log.Error("插件 onRequest 失败", "plugin", rec.Name, "path", rest, "err", err)
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			writeErr(w, http.StatusGatewayTimeout, "请求处理超时，请稍后重试")
		} else {
			writeErr(w, http.StatusInternalServerError, "服务器内部错误")
		}
		return
	}

	// 响应帧解析（plugins.md「HTTP 过桥协议」）：frame = <status> \x1f <enc> \x1f
	// <headersJSON> \x1f [body]。按「前 3 个 \x1f」切分，body 吞剩余全部
	//（payload-last，注入安全——headersJSON 即使被塞入控制字符也只会破坏自身
	// 段，不前移帧边界）；enc=t 时 body 是第 4 段文本，enc=bin 时第 4 段恒空、
	// 真实字节在 binBody（Uint8Array Export 直通，零转义零膨胀），enc=file 时
	// 第 4 段是插件包内相对路径（宿主按 rec.Dir 读盘直写，字节不进沙箱）。帧是
	// 唯一合法形态，任何不合法（分隔符不足 / status 非数字或越界 / enc 非枚举 /
	// headersJSON 非法）一律折叠 500，真实原因只进日志。
	statusStr, frameRest, ok1 := strings.Cut(frame, "\x1f")
	enc, frameRest, ok2 := strings.Cut(frameRest, "\x1f")
	hj, frameBody, ok3 := strings.Cut(frameRest, "\x1f")
	if !ok1 || !ok2 || !ok3 {
		h.log.Error("插件 onRequest 返回非法响应帧", "plugin", rec.Name, "path", rest)
		writeErr(w, http.StatusInternalServerError, "服务器内部错误")
		return
	}
	status, serr := strconv.Atoi(statusStr)
	if serr != nil || status < 200 || status > 599 {
		// 插件 bug：状态码越界，折叠成 500，原因只进日志。
		h.log.Error("插件 onRequest 返回非法响应帧", "plugin", rec.Name, "path", rest, "status", statusStr)
		writeErr(w, http.StatusInternalServerError, "服务器内部错误")
		return
	}
	var headers map[string]string
	if len(hj) > 2 { // "{}" 短路灯：免解析
		if herr := json.Unmarshal([]byte(hj), &headers); herr != nil {
			h.log.Error("插件 onRequest 响应头非法", "plugin", rec.Name, "path", rest, "err", herr)
			writeErr(w, http.StatusInternalServerError, "服务器内部错误")
			return
		}
	}
	var rawBody []byte
	switch enc {
	case "t":
		if len(frameBody) > codedReqMaxBody {
			// 在 []byte 拷贝之前拦截，不为超限响应支付拷贝。
			h.log.Error("插件 onRequest 响应体非法", "plugin", rec.Name, "path", rest, "size", len(frameBody))
			writeErr(w, http.StatusInternalServerError, "服务器内部错误")
			return
		}
		rawBody = []byte(frameBody)
	case "bin":
		if len(binBody) > codedReqMaxBody { // Export 直通，无解码放大
			h.log.Error("插件 onRequest 响应体非法", "plugin", rec.Name, "path", rest, "size", len(binBody))
			writeErr(w, http.StatusInternalServerError, "服务器内部错误")
			return
		}
		rawBody = binBody
	case "file":
		// 文件引用：ctx.file(<插件包内相对路径>)。路径必须落在插件目录内
		//（filepath.IsLocal 拒绝绝对路径与 ".." 穿越）；缺文件 / 读失败是插件
		// bug，折叠 500，原因只进日志。Content-Type 缺省按扩展名推定（与
		// public/ 静态路由同一张表）。
		//
		// 文件字节不经过沙箱（帧里只有路径），不受 1MB 响应体配额约束——
		// 那条配额保护的是过桥进宿主内存的帧体 / Export 字节。实现上分两档：
		// 小文件（≤1MB）整读进 rawBody 走统一写出段；大文件流式直写（io.Copy，
		// 常量内存），Context 生命周期内逐块下发，ctx.file 由此成为 default
		// 插件下发包内大文件的合规出口。
		if !filepath.IsLocal(frameBody) {
			h.log.Error("插件 onRequest 文件引用非法", "plugin", rec.Name, "path", rest, "file", frameBody)
			writeErr(w, http.StatusInternalServerError, "服务器内部错误")
			return
		}
		abs := filepath.Join(rec.Dir, filepath.FromSlash(frameBody))
		f, rerr := os.Open(abs)
		if rerr != nil {
			h.log.Error("插件 onRequest 文件读取失败", "plugin", rec.Name, "path", rest, "file", frameBody, "err", rerr)
			writeErr(w, http.StatusInternalServerError, "服务器内部错误")
			return
		}
		defer f.Close()
		if headers["Content-Type"] == "" && w.Header().Get("Content-Type") == "" {
			if ct := contentTypeOf(frameBody); ct != "" {
				w.Header().Set("Content-Type", ct)
			}
		}
		// 预读探测大小：≤1MB 并入统一写出段（走头治理与 X-Request-ID 路径，
		// 行为与 t/bin 完全一致）；>1MB 流式直写。
		head := make([]byte, codedReqMaxBody+1)
		n, _ := io.ReadFull(f, head)
		if n <= codedReqMaxBody {
			rawBody = head[:n]
			break
		}
		// 大文件：此刻尚未 WriteHeader，先落头治理再拷贝，失败即断流
		//（客户端按连接异常感知，不影响其它请求）。
		reqID := r.Header.Get("X-Request-ID")
		if reqID == "" {
			reqID = newRequestID()
		}
		for k, v := range headers {
			lk := strings.ToLower(k)
			if lk == "set-cookie" {
				h.log.Warn("插件响应头 Set-Cookie 被丢弃", "plugin", rec.Name)
				continue
			}
			if lk == "x-request-id" {
				continue
			}
			w.Header().Set(k, v)
		}
		if w.Header().Get("Content-Type") == "" {
			w.Header().Set("Content-Type", "application/octet-stream")
		}
		w.Header().Set("X-Request-ID", reqID)
		w.WriteHeader(status)
		// 先落预读缓冲（ReadFull 已消费的前 1MB+1 字节），再拷贝剩余部分。
		if _, werr := w.Write(head[:n]); werr != nil {
			h.log.Warn("插件文件流式下发中断", "plugin", rec.Name, "path", rest, "file", frameBody, "err", werr)
			return
		}
		if _, cerr := io.Copy(w, f); cerr != nil && cerr != io.ErrUnexpectedEOF {
			h.log.Warn("插件文件流式下发中断", "plugin", rec.Name, "path", rest, "file", frameBody, "err", cerr)
		}
		return
	default:
		h.log.Error("插件 onRequest 返回非法响应帧", "plugin", rec.Name, "path", rest, "enc", enc)
		writeErr(w, http.StatusInternalServerError, "服务器内部错误")
		return
	}

	// X-Request-ID 归宿主：入站有则回显，否则生成；插件写的同名头被覆盖。
	reqID := r.Header.Get("X-Request-ID")
	if reqID == "" {
		reqID = newRequestID()
	}
	for k, v := range headers {
		lk := strings.ToLower(k)
		if lk == "set-cookie" {
			h.log.Warn("插件响应头 Set-Cookie 被丢弃", "plugin", rec.Name)
			continue
		}
		if lk == "x-request-id" {
			continue
		}
		w.Header().Set(k, v)
	}
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	w.Header().Set("X-Request-ID", reqID)
	w.WriteHeader(status)
	_, _ = w.Write(rawBody)
}

// newRequestID 生成 16 字节 hex 的请求 ID。
func newRequestID() string {
	var b [16]byte
	if _, err := crand.Read(b[:]); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

// servePublic 服务静态文件；路径不在加载期快照里一律 404。
func (h *Host) servePublic(w http.ResponseWriter, rec registry.Plugin, name string) {
	h.mu.Lock()
	snap := h.pub[rec.Name]
	h.mu.Unlock()
	if snap == nil {
		notFound(w)
		return
	}
	path, err := snap.Resolve(name)
	if err != nil {
		notFound(w)
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		notFound(w)
		return
	}
	w.Header().Set("Content-Type", contentTypeOf(name))
	_, _ = w.Write(data)
}

func notFound(w http.ResponseWriter) {
	writeErr(w, http.StatusNotFound, "not found")
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"message": msg})
}

// contentTypeOf 按扩展名给最小 Content-Type 集。
func contentTypeOf(name string) string {
	switch {
	case strings.HasSuffix(name, ".html"):
		return "text/html; charset=utf-8"
	case strings.HasSuffix(name, ".js"), strings.HasSuffix(name, ".mjs"):
		return "text/javascript; charset=utf-8"
	case strings.HasSuffix(name, ".css"):
		return "text/css; charset=utf-8"
	case strings.HasSuffix(name, ".json"):
		return "application/json"
	case strings.HasSuffix(name, ".svg"):
		return "image/svg+xml"
	case strings.HasSuffix(name, ".png"):
		return "image/png"
	case strings.HasSuffix(name, ".jpg"), strings.HasSuffix(name, ".jpeg"):
		return "image/jpeg"
	case strings.HasSuffix(name, ".txt"):
		return "text/plain; charset=utf-8"
	default:
		return "application/octet-stream"
	}
}
