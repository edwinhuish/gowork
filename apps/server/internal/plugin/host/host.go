// Package host 是插件宿主：从磁盘装载插件、落生命周期状态、服务 /x/<plugin>/...。
//
// 装载流程（plugins.md 第 5 节）：扫描目录 → manifest → verify（ZIP 摘要 +
// public/ 配额）→ build（esbuild IIFE）→ 初始化执行体 → ready。单个插件装载
// 失败 → degraded（不失败不重启）；连续 QuarantineAfter 次（默认 3）启动失败 →
// quarantined（进程内计数）。degraded 插件由宿主定时器每 30s 重试装载，成功即
// 恢复 ready 可路由；隔离后不再自动重试。
//
// /x/<plugin>/... 的裁决统一在宿主完成（plugins.md 第 2 节 + AGENTS.md 第 1 节），
// 顺序（正本 plugin-dev-guide.md 6.1 节）：public/ 静态（最高）→ httpProxy 路由命中
// → 沙箱 dispatch → 404：
//   - public/<path>：包内静态出口（GET/HEAD；文件不存在与未启用同形 404）；
//   - httpProxy 路由：插件 setup 内 app.router.httpProxy(route, target) 声明的
//     路由级反代，命中即整条转发（target + route 后剩余路径，原前缀记
//     X-Forwarded-Prefix），不再进插件代码；
//   - 其余全部交给插件的 dispatch（ctx 模型：原始 method/path/query/headers/
//     body，响应由插件自管，见「HTTP 过桥协议」）；entry 对所有插件必填，
//     纯静态出口由 public/ 路由承担，宿主动作映射由 coded 插件经 dispatch +
//     __plugin.call 实现，响应恒为 envelope JSON。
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
	"net/http"
	"net/http/httputil"
	neturl "net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"example.com/app/internal/plugin/bridge"
	"example.com/app/internal/plugin/builder"
	"example.com/app/internal/plugin/capabilities"
	"example.com/app/internal/plugin/engine"
	// blank import 拉起内嵌引擎实现（经 init 注册进 engine 工厂表；engine.New
	// 返回唯一实现）。
	_ "example.com/app/internal/plugin/engine/quickjs"
	"example.com/app/internal/plugin/manifest"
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
	// MemLimit 是每个插件执行体（内嵌引擎 runtime）的内存硬上限（字节）；
	// 0 取默认 64MB。超出即引擎侧分配失败（OOM），表现与插件 bug 相同：
	// 装载 / 请求失败并落 degraded，不击穿宿主进程。
	MemLimit int64
	// IdleTimeout 是插件执行体连续无 dispatch 请求的空闲驱逐时限；
	// 0 = 禁用驱逐（默认值在配置层给：未配置 10m，显式 0 禁用）。到时执行体
	// Close（含 onStop）并回退到未装载态，registry 保持 ready，public 快照与
	// 反代路由表保留，下次命中重新装载（onStart 重跑）。声明了 httpProxy 的
	// 插件不驱逐（路由表是装载期求值的，重装语义复杂化，首版排除）。
	IdleTimeout time.Duration
	// RuntimeDir 是装载期预构建产物的根目录；0 值取 "runtime/plugins"（相对
	// 进程工作目录，New 里转绝对路径）。每个插件一个子目录，内嵌引擎的 IIFE
	// 产物写在这里——插件源码目录保持纯源码。
	RuntimeDir string
	// AllowedHTTPHosts 是 http.request 的宿主级出站域名白名单（裸域名清单）；
	// nil/空 = 未配置，出站请求全部拒绝。经 CallerOption 透传给派发器。
	AllowedHTTPHosts []string
}

// Host 管理插件装载与 HTTP 分派。
type Host struct {
	cfg   Config
	reg   *registry.Registry
	log   *slog.Logger
	calls *bridge.Caller
	eng   engine.Engine

	mu       sync.Mutex
	runtimes map[string]*engine.Runtime // name → 执行体（ready 才有）
	servers  map[string]*serverState    // name → 路由级反代状态
	pub      map[string]*static.Snapshot
	failCnt  map[string]int
	// lastUsed 是执行体最近一次 dispatch 的时间（空闲驱逐计时，
	// 每次请求后重置）。
	lastUsed map[string]time.Time
	// loadGroup 合并并发首命中的懒加载（key=插件名，一组并发只装载一次）。
	loadGroup singleflight.Group
	stopCh    chan struct{}
	stopOnce  sync.Once
}

// serverState 是一个插件的运行期路由级反代状态：proxyRoutes = setup 内
// app.router.httpProxy 声明的路由级反代表（注册顺序），命中才转发，未命中
// 仍走沙箱 dispatch。
type serverState struct {
	proxyRoutes []engine.HTTPProxyRoute
}

// bridgeFor 返回一个插件执行体的动作调用适配器（按 manifest 权限声明判权）。
// Bridge 指针由宿主持有：serveCodedHTTP 每次请求经 BindCallCtx 绑定请求
// 上下文（含鉴权 actor），动作调用才能拿到真实身份——否则 crm / lead 这类
// 按归属过滤的动作在生产路径恒空（SystemActor 无 TeamID）。
func (h *Host) bridgeFor(perms []string) *bridge.Bridge {
	return &bridge.Bridge{Caller: h.calls, Perms: perms}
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
	if cfg.MemLimit <= 0 {
		cfg.MemLimit = 64 << 20 // 每执行体 64MB
	}
	// 相对路径在子进程（工作目录不同）里会解析错位，装载前统一转绝对路径。
	if cfg.Dir != "" {
		if abs, err := filepath.Abs(cfg.Dir); err == nil {
			cfg.Dir = abs
		}
	}
	if cfg.RuntimeDir == "" {
		cfg.RuntimeDir = "runtime/plugins"
	}
	if abs, err := filepath.Abs(cfg.RuntimeDir); err == nil {
		cfg.RuntimeDir = abs
	}
	h := &Host{
		cfg:      cfg,
		reg:      registry.New(),
		log:      log,
		calls:    bridge.NewCaller(actions, log, 5*time.Second, bridge.WithAllowedHTTPHosts(cfg.AllowedHTTPHosts)),
		eng:      engine.New(),
		runtimes: map[string]*engine.Runtime{},
		servers:  map[string]*serverState{},
		pub:      map[string]*static.Snapshot{},
		failCnt:  map[string]int{},
		lastUsed: map[string]time.Time{},
		stopCh:   make(chan struct{}),
	}
	// 字节码缓存目录：runtime 产物目录的下游（quickjs 实现读取；内容寻址，
	// 缓存文件按 key 自动失效，卸载 / 关闭时整目录清理）。
	if qe, ok := h.eng.(interface{ SetCacheDir(string) }); ok {
		qe.SetCacheDir(filepath.Join(cfg.RuntimeDir, "bytecode-cache"))
	}
	return h
}

// Registry 暴露生命周期状态（健康检查 / 运维查询用）。
func (h *Host) Registry() *registry.Registry { return h.reg }

// Start 装载全部启用的插件并启动 degraded 重试循环。
// 单个插件失败只记日志并落状态，不阻断其余插件。
func (h *Host) Start() {
	h.LoadAll()
	go h.retryDegraded()
	go h.reapIdleRuntimes()
}

// LoadAll 扫描插件目录并装载全部启用的插件。全部插件走懒加载：这里只做
// manifest 求值 + verify + 快照登记（路由级反代表依赖 setup 求值，故声明了
// httpProxy 的插件立即全量装载；纯 coded 插件的 InitRuntime/onStart 延迟到
// 路由首命中）。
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
		if err := h.loadOne(e.Name()); err != nil {
			h.log.Error("装载插件失败", "plugin", e.Name(), "err", err)
		}
	}
}

// loadOne 装载单个启用插件：懒加载第一段（manifest 求值 + verify + public
// 快照登记，registry 落 ready 路由可命中）。声明了 httpProxy 的插件此处不知情
// （反代表要 setup 求值才知道），首命中装载后登记。
func (h *Host) loadOne(name string) error {
	r, err := h.loadManifestOnly(name)
	if err != nil {
		return err
	}
	rec := registry.Plugin{
		Name: r.m.Name, Version: r.m.Version,
		State: registry.StateReady, Dir: r.dir,
		EntrySHA256: r.entrySHA, PublicDir: r.m.PublicDir,
		Permissions: r.m.Permissions,
	}
	h.reg.Upsert(rec)
	h.setSide(name, nil, r.snap)
	return nil
}

// loadManifestResult 是懒加载的第一段：manifest + verify + public 快照。
// manifest 失败 / verify 失败直接落状态并返回错误（与全量装载同一失败语义）。
type loadManifestResult struct {
	m        *manifest.Manifest
	dir      string
	entrySHA string
	snap     *static.Snapshot
}

// loadManifestOnly 做装载管线的前半段（manifest → verify → public/ 快照）。
func (h *Host) loadManifestOnly(name string) (*loadManifestResult, error) {
	dir := filepath.Join(h.cfg.Dir, name)
	m, err := loadManifest(dir)
	if err != nil {
		h.reg.Upsert(registry.Plugin{Name: name, Dir: dir, State: registry.StateBuildFailed})
		h.markFailure(name, dir, nil)
		return nil, err
	}
	src, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(m.Entry)))
	if err != nil {
		h.reg.Upsert(registry.Plugin{Name: m.Name, Dir: dir, State: registry.StateBuildFailed})
		h.markFailure(name, dir, m)
		return nil, fmt.Errorf("读取 entry: %w", err)
	}
	sum := sha256.Sum256(src)
	snap, err := static.Scan(dir, m.PublicDir)
	if err != nil {
		h.reg.Upsert(registry.Plugin{Name: m.Name, Dir: dir, State: registry.StateBuildFailed})
		h.markFailure(name, dir, m)
		return nil, err
	}
	return &loadManifestResult{
		m: m, dir: dir, entrySHA: hex.EncodeToString(sum[:]), snap: snap,
	}, nil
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
		Name: m.Name, Version: m.Version,
		State: registry.StateVerified, Dir: dir,
		EntrySHA256: entrySHA, PublicDir: m.PublicDir,
		Permissions: m.Permissions,
	}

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
	// 预构建产物落盘（runtime/plugins/<name>/，内嵌引擎执行 IIFE）。
	if _, err := h.writeBundle(m.Name, "index.js", res.Bundle); err != nil {
		rec.State = registry.StateBuildFailed
		h.reg.Upsert(rec)
		h.markFailure(name, dir, m)
		return fmt.Errorf("写入预构建产物: %w", err)
	}
	rt, err := engine.InitRuntime(h.eng, res.Bundle, engine.RuntimeOptions{
		Name:             m.Name,
		Version:          m.Version,
		Permissions:      m.Permissions,
		CapabilitiesJSON: capabilities.GrantedJSON(m.Permissions),
		Call:             h.bridgeFor(m.Permissions).Call,
		Log:              h.log,
		MemLimit:         h.cfg.MemLimit,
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
		h.servers[m.Name] = &serverState{proxyRoutes: routes}
		h.mu.Unlock()
	} else {
		rec.State = registry.StateReady
		h.reg.Upsert(rec)
		h.setSide(m.Name, rt, snap)
	}
	h.reg.SetState(m.Name, registry.StateReady)
	return nil
}

// setSide 原子地更新插件的运行期旁表（runtimes / servers / pub），并清失败计数。
func (h *Host) setSide(name string, rt *engine.Runtime, snap *static.Snapshot) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if rt != nil {
		h.runtimes[name] = rt
		h.lastUsed[name] = time.Now()
	} else {
		delete(h.runtimes, name)
	}
	delete(h.servers, name)
	h.pub[name] = snap
	delete(h.failCnt, name)
}

// evictBytecodeCache 清掉插件的字节码缓存目录项。缓存是内容寻址的单文件
// （key = sha256(bundle) + 引擎版本），插件卸载 / 热重载后旧产物随 key 失效，
// 不主动删除也能被新 key 挤掉——这里只做尽力清理，失败不影响装载。
func (h *Host) evictBytecodeCache() {
	_ = os.RemoveAll(filepath.Join(h.cfg.RuntimeDir, "bytecode-cache"))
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

// retryDegraded 每 30s 重试一次全部 degraded 插件的装载（自愈语义覆盖所有
// degraded 插件）：装载成功即恢复 ready 可路由（Load 内部 setSide 清
// failCnt）；每次失败经 markFailure 计数，连续 QuarantineAfter 次 → quarantined
// （隔离后不再自动重试，需运维干预解隔离）。
func (h *Host) retryDegraded() {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-h.stopCh:
			return
		case <-t.C:
			for _, p := range h.reg.List() {
				if p.State != registry.StateDegraded {
					continue
				}
				if err := h.Load(p.Name); err != nil {
					h.log.Warn("degraded 插件重试装载失败", "plugin", p.Name, "err", err)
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

// killSide 销毁插件的执行体（内嵌 runtime）。
// 调用前先落状态（路由已 404）；rt.Close 内部先 onStop 再销毁，本函数在锁外调它。
func (h *Host) killSide(name string) {
	h.mu.Lock()
	rt := h.runtimes[name]
	delete(h.runtimes, name)
	delete(h.lastUsed, name)
	delete(h.servers, name)
	h.mu.Unlock()
	if rt != nil {
		rt.Close()
	}
}

// ensureLoaded 保证插件的执行体就位：registry 状态 ready 但执行体缺位
// （懒加载未命中 / 被空闲驱逐）时经 singleflight 装载。并发首命中同一插件只装载
// 一次（其余调用等同一结果）；disabled / quarantined / degraded 不装载（与 404
// 语义一致，由调用方的 registry 状态门控）。装载沿用现有失败语义：失败计
// failCnt，连续 QuarantineAfter 次 → quarantined，不反复重试。
func (h *Host) ensureLoaded(name string) (*engine.Runtime, error) {
	// 快路径：执行体已在位（锁内读，避免 singleflight 空转）。
	h.mu.Lock()
	rt, ok := h.runtimes[name]
	h.mu.Unlock()
	if ok {
		return rt, nil
	}
	rec := h.reg.Get(name)
	if rec.Name == "" || rec.State != registry.StateReady {
		return nil, errNotLoadable
	}
	_, err, _ := h.loadGroup.Do(name, func() (any, error) {
		// 双检查：等前面的装载完成时执行体可能已就位或状态已变。
		h.mu.Lock()
		rt, ok := h.runtimes[name]
		h.mu.Unlock()
		if ok {
			return rt, nil
		}
		rec := h.reg.Get(name)
		if rec.Name == "" || rec.State != registry.StateReady {
			return nil, errNotLoadable
		}
		// 懒加载第二段：构建 → InitRuntime（含 onStart）→ 登记反代表。失败
		// 语义与启动期全量装载一致（Load 内部已落状态 / 计失败）。
		if err := h.Load(name); err != nil {
			h.log.Warn("插件懒加载失败", "plugin", name, "err", err)
			return nil, err
		}
		h.mu.Lock()
		rt = h.runtimes[name]
		h.mu.Unlock()
		if rt == nil {
			return nil, errNotLoadable
		}
		return rt, nil
	})
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	rt, ok = h.runtimes[name]
	h.mu.Unlock()
	if !ok {
		return nil, errNotLoadable
	}
	return rt, nil
}

// errNotLoadable 表示插件当前不可装载（未安装 / 非 ready）。
var errNotLoadable = errors.New("插件当前不可装载")

// reapIdleRuntimes 空闲驱逐插件执行体：IdleTimeout=0 禁用；连续无
// dispatch 超过时限的执行体 Close（含 onStop）并回退到未装载态，registry 保持
// ready，public 快照保留，下次命中经 ensureLoaded 重新装载（onStart 重跑）。
// 声明了 httpProxy 的插件不驱逐（反代表是装载期求值的）。
func (h *Host) reapIdleRuntimes() {
	if h.cfg.IdleTimeout <= 0 {
		return
	}
	interval := h.cfg.IdleTimeout / 2
	if interval < time.Second {
		interval = h.cfg.IdleTimeout // 测试用极短时限时按原频率扫，避免 0 周期
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-h.stopCh:
			return
		case <-t.C:
			h.sweepIdleLocked()
		}
	}
}

// reapOne 关闭一个被驱逐插件的执行体（rt.Close 内部先 onStop 再销毁，锁外调用）。
func (h *Host) reapOne(name string) {
	h.mu.Lock()
	rt := h.runtimes[name]
	h.mu.Unlock()
	if rt != nil {
		rt.Close()
	}
}

// ExpireIdleForTest 把指定插件拨回「空闲超时」并立即跑一轮驱逐扫描——测试用
// （生产路径走 reapIdleRuntimes 的 ticker）。
func (h *Host) ExpireIdleForTest(name string) {
	h.mu.Lock()
	if _, ok := h.lastUsed[name]; ok {
		h.lastUsed[name] = time.Now().Add(-2 * h.cfg.IdleTimeout)
	}
	h.mu.Unlock()
	h.sweepIdleLocked()
}

// sweepIdleLocked 跑一轮驱逐扫描（无 ticker），逻辑与 reapIdleRuntimes 的一轮相同。
func (h *Host) sweepIdleLocked() {
	if h.cfg.IdleTimeout <= 0 {
		return
	}
	h.mu.Lock()
	var dead []string
	for name, last := range h.lastUsed {
		if time.Since(last) > h.cfg.IdleTimeout {
			if ss := h.servers[name]; ss != nil && len(ss.proxyRoutes) > 0 {
				continue
			}
			delete(h.runtimes, name)
			delete(h.lastUsed, name)
			dead = append(dead, name)
		}
	}
	h.mu.Unlock()
	for _, name := range dead {
		h.log.Info("插件空闲超时，驱逐执行体", "plugin", name, "idle_timeout", h.cfg.IdleTimeout)
		h.reapOne(name)
	}
}

// Close 停止重试循环并销毁全部执行体。
func (h *Host) Close() {
	h.stopOnce.Do(func() { close(h.stopCh) })
	h.mu.Lock()
	rts := h.runtimes
	h.runtimes = map[string]*engine.Runtime{}
	h.servers = map[string]*serverState{}
	h.lastUsed = map[string]time.Time{}
	h.mu.Unlock()
	for _, rt := range rts {
		rt.Close()
	}
	h.evictBytecodeCache()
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

	// 静态路由（public/）最高优先（正本 plugin-dev-guide.md 6.1 节）；文件不存在时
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

	// 反代路由裁决（次高）：插件按 setup 内声明的反代表逐条匹配（注册顺序，
	// {param} 语义与普通路由一致）。命中即整条转发，不再进入插件的任何代码。
	// 宿主鉴权已在前置中间件完成，会话 Cookie 不透传。
	//
	// 懒加载注意：httpProxy 反代表要 setup 求值才知道——执行体缺位时先
	// ensureLoaded（onStart 会重跑），再读反代表。
	h.mu.Lock()
	ss := h.servers[name]
	h.mu.Unlock()
	if ss == nil {
		if _, err := h.ensureLoaded(name); err != nil {
			h.log.Warn("插件执行体未就绪", "plugin", name, "err", err)
			notFound(w)
			return
		}
		h.mu.Lock()
		ss = h.servers[name]
		h.mu.Unlock()
	}
	if ss != nil {
		if hit := matchProxyRoute(ss.proxyRoutes, rest); hit != nil {
			// 路由级转发，目标 = target + 剩余路径。
			h.serveProxy(w, r, name, hit.target, hit.rest)
			return
		}
	}

	// coded 插件：整段交给插件的 dispatch（统一上下文 ctx 模型）。
	h.serveCodedHTTP(w, r, rec, rest)
}

// proxyHit 是一次反代路由命中：转发目标与目标侧路径。
type proxyHit struct {
	target string
	rest   string
}

// matchProxyRoute 在插件的反代路由表里按注册顺序找第一个命中的路由。
// route 段匹配语义与 SDK 路由一致：按 / 切段、{param} 通配一段、段数相等；
// 命中后 rest = target + route 之后的剩余路径（/db 命中 /db/query → /query）。
// route 为 "/"（或空）时通配整段。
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

// serveProxy 把请求转发到 target + rest（httpProxy 命中 route 后的剩余路径）。
// 走到这里时宿主的登录与 CSRF 鉴权已经完成（Fuego 中间件链在前），插件收到的
// 是已鉴权请求；目标侧看到的路径不含 /x/<name> 前缀，原前缀记到
// X-Forwarded-Prefix。target 非法 → 404（与未启用同一形状，不区分原因）。
func (h *Host) serveProxy(w http.ResponseWriter, r *http.Request, name, target, rest string) {
	// target 由 SDK 构建期校验（http/https、端口 0 拒绝），这里兜底再验一次。
	pu, err := neturl.Parse(target)
	if err != nil || pu == nil || (pu.Scheme != "http" && pu.Scheme != "https") {
		notFound(w)
		return
	}
	proxy := httputil.NewSingleHostReverseProxy(pu)
	// 插件服务只看到自己名下的路径：宿主已裁决过的转发路径直接生效
	// （命中 /db → 请求 /db/query 转发 /query）。原前缀记到
	// X-Forwarded-Prefix，插件要拼绝对地址时可还原。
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
	// 懒加载 + 空闲驱逐回装：执行体缺位（首命中 / 被驱逐）时经 singleflight
	// 装载；装载失败按现有语义 404（degraded / quarantined 同形不可区分）。
	rt, err := h.ensureLoaded(rec.Name)
	if err != nil {
		h.log.Warn("插件执行体未就绪", "plugin", rec.Name, "err", err)
		notFound(w)
		return
	}
	// 空闲驱逐计时：每次 dispatch 命中重置（含 httpProxy 命中的插件，
	// 但后者不会被驱逐，见 reapIdleRuntimes）。
	h.mu.Lock()
	h.lastUsed[rec.Name] = time.Now()
	h.mu.Unlock()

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
	// 请求 ctx 绑定到动作调用通道：插件经 __ctxCall → Bridge.Call 的每次
	// 宿主动作调用都携带本请求的鉴权身份（InvokeHTTP 持 rt.mu 串行，
	// 绑定 / 清除与引擎内的同步回调之间无并发交叠）。
	b := h.bridgeFor(rec.Permissions)
	unbind := b.BindCallCtx(ctx)
	defer unbind()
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
