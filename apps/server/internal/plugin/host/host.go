// Package host 是插件宿主：从磁盘装载插件、落生命周期状态、服务 /x/<plugin>/...。
//
// 装载流程（plugins.md 第 5 节）：扫描目录 → manifest → verify（ZIP 摘要 +
// public/ 配额）→ build（default 有 entry 时 esbuild）→
// 初始化执行体 → ready。nodejs 缺二进制 / 单个插件装载失败 → degraded（不失败
// 不重启）；连续 3 次启动失败 → quarantined（进程内计数）。degraded 的 nodejs
// 插件找到二进制后可恢复：宿主用 Go 侧定时器每 30s 重试一次探测。
//
// /x/<plugin>/... 的裁决统一在宿主完成（plugins.md 第 2 节 + AGENTS.md 第 1 节）：
//   - httpProxy 插件（manifest 声明 httpProxy URL 或 httpProxy: dynamic）：忽略
//     public/，/x/<name>/* 全部反代到目标地址。静态 URL 由外部进程承载
//     服务，宿主直连；dynamic 由 nodejs 插件自起 HTTP 服务并在启动超时内经
//     __plugin.httpProxy(url) 通知宿主地址（超时未通知或启动失败 → degraded）。
//     反代之前宿主已统一完成登录与 CSRF 鉴权，插件收到的是已鉴权请求；
//   - default 有 entry 的插件（onRequest 模型）：/x/<name>/<rest> 整段交给插件的
//     onRequest（原始 method/path/query/headers/body，响应由插件自管，见「HTTP
//     过桥协议」）；/x/<name>/public/<path> 仍是包内静态出口；
//   - 静态插件（无 entry）：只暴露 public/ 静态文件；宿主动作映射由 coded
//     插件经 onRequest + __plugin.call 实现
//     宿主动作，响应恒为 envelope JSON；
//   - 未启用 / 未安装 / 已隔离 / 降级一律 404，不区分原因；静态插件未声明的路径
//     404（已启用只 405 方法不匹配）；未知动作（部署配置错误）500，越权 403
//     （宿主记 warn），处理超时 504。
package host

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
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
	"os/exec"
	"path/filepath"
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
)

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

	mu       sync.Mutex
	runtimes map[string]*engine.Runtime // name → default 执行体（ready 才有）
	servers  map[string]*serverState    // name → http proxy 插件的反代目标（dynamic 模式含子进程）
	pub      map[string]*static.Snapshot
	failCnt  map[string]int
	stopCh   chan struct{}
	stopOnce sync.Once
}

// serverState 是一个 http proxy 插件的运行期状态：反代目标 + dynamic 模式的
// 长驻 node 子进程（静态 URL 模式 srv 为 nil，由外部进程承载服务）。
type serverState struct {
	srv      *node.Server // 仅 dynamic 模式非 nil
	proxyURL string       // 反代目标：静态来自 manifest，dynamic 来自插件通知
	lastUsed time.Time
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
	return &Host{
		cfg:      cfg,
		reg:      registry.New(),
		log:      log,
		calls:    bridge.NewCaller(actions, log, 5*time.Second),
		eng:      engine.New(),
		runtimes: map[string]*engine.Runtime{},
		servers:  map[string]*serverState{},
		pub:      map[string]*static.Snapshot{},
		failCnt:  map[string]int{},
		stopCh:   make(chan struct{}),
	}
}

// Registry 暴露生命周期状态（健康检查 / 运维查询用）。
func (h *Host) Registry() *registry.Registry { return h.reg }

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

// Load 装载单个插件：manifest → verify → build → init → ready。
func (h *Host) Load(name string) error {
	dir := filepath.Join(h.cfg.Dir, name)
	m, err := manifest.Load(dir)
	if err != nil {
		h.markFailure(name, dir, nil)
		return err
	}

	// verify：entry 源码摘要（防篡改比对由部署层拿登记值做，这里负责计算）。
	var entrySHA string
	if m.HasCode {
		src, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(m.Entry)))
		if err != nil {
			h.markFailure(name, dir, m)
			return fmt.Errorf("读取 entry: %w", err)
		}
		sum := sha256.Sum256(src)
		entrySHA = hex.EncodeToString(sum[:])
	}

	// public/ 配额（无 public/ 时返回空快照，不报错）。
	snap, err := static.Scan(dir, m.PublicDir)
	if err != nil {
		h.markFailure(name, dir, m)
		return err
	}

	rec := registry.Plugin{
		Name: m.Name, Version: m.Version, Runtime: m.Runtime, HasCode: m.HasCode,
		State: registry.StateVerified, Dir: dir,
		EntrySHA256: entrySHA, PublicDir: m.PublicDir,
		Permissions: m.Permissions,
		HTTPProxy:   m.HTTPProxy,
	}

	// 静态 httpProxy：manifest 直接给出反代目标，外部进程承载服务，插件代码
	// 不参与 /x/<name>/* 的处理——直接 ready 并登记反代目标，不初始化执行体。
	if m.HTTPProxy != "" && m.HTTPProxy != manifest.ProxyDynamic {
		rec.State = registry.StateReady
		h.reg.Upsert(rec)
		h.mu.Lock()
		h.servers[m.Name] = &serverState{proxyURL: m.HTTPProxy, lastUsed: time.Now()}
		h.mu.Unlock()
		return nil
	}

	switch {
	case !m.HasCode:
		// 静态插件：无执行体，直接 ready（动作走宿主登记的宿主动作）。
		rec.State = registry.StateReady
		h.reg.Upsert(rec)
		h.setSide(m.Name, nil, snap)
		return nil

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
		rec.State = registry.StateReady
		h.reg.Upsert(rec)
		h.setSide(m.Name, rt, snap)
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
		if m.HTTPProxy == manifest.ProxyDynamic {
			// dynamic proxy 插件：启动长驻子进程执行产物，等插件在超时内经
			// SDK 的 notifyHTTPProxy(url) 通知地址；通知不到 → degraded
			//（走 retryDegradedNodeJS 的重试链路）。
			if err := h.startProxyServer(m, dir, bin, bundlePath); err != nil {
				h.markFailure(name, dir, m)
				return fmt.Errorf("httpProxy 插件启动失败: %w", err)
			}
			return nil
		}
		// manifest 校验已拒绝 nodejs 非 dynamic 的 httpProxy，这里只剩
		// 无 httpProxy 的 nodejs 插件——当前没有服务出口，直接 ready（静态
		// 出口照常服务）。
		h.reg.SetState(m.Name, registry.StateReady)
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

// startProxyServer 为 dynamic proxy 插件拉起长驻 node 子进程（执行预构建产物
// bundlePath），并等待插件在 HTTPProxyNotifyTimeout 内经 SDK 的
// notifyHTTPProxy(url) 通知服务地址。
// 超时未通知 → degraded（插件进程被停掉，走重试链路重新装载）。
func (h *Host) startProxyServer(m *manifest.Manifest, dir, bin, bundlePath string) error {
	srv, err := node.StartServer(node.ServerConfig{
		NodeBin:   bin,
		Entry:     bundlePath,
		Dir:       dir,
		Env:       h.cfg.HTTPProxyEnv,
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

// proxyDied 在 dynamic proxy 子进程退出时把插件落 degraded。
func (h *Host) proxyDied(name string) {
	h.mu.Lock()
	ss, ok := h.servers[name]
	if ok && ss.srv == nil {
		// 静态 URL 模式没有子进程，不会「退出」；reap 也不该碰它。
		h.mu.Unlock()
		return
	}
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

// reapIdleServers 周期回收空闲的 dynamic proxy 子进程：连续 HTTPProxyIdleTimeout
// 没有请求的插件停掉进程并落 degraded，下次请求按重试链路重新拉起。
// 静态 URL 模式（无子进程）不受空闲回收影响。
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
	h.mu.Unlock()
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

	rec := h.reg.Get(name)
	switch {
	case rec.Name == "":
		notFound(w) // 未安装
		return
	case rec.State != registry.StateReady:
		notFound(w) // 未启用 / 已隔离 / 降级一律 404，不区分原因
		return
	}

	// httpProxy 插件（manifest 静态 URL 或插件动态通知）：忽略 public/，
	// 整段反代。注意用 servers 表（而非 registry 字段）裁决：dynamic 插件在通知
	// 到达前这里没有条目，走 404。
	h.mu.Lock()
	_, hasProxy := h.servers[name]
	h.mu.Unlock()
	if rec.HTTPProxy != "" || hasProxy {
		h.serveProxy(w, r, name, rest)
		return
	}

	if rest == "public" || strings.HasPrefix(rest, "public/") {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			writeErr(w, http.StatusMethodNotAllowed, "静态资源只支持 GET / HEAD")
			return
		}
		h.servePublic(w, rec, strings.TrimPrefix(rest, "public/"))
		return
	}

	// coded 插件（default + entry）：整段交给插件的 onRequest 自管 HTTP。
	if rec.HasCode && rec.Runtime == manifest.RuntimeDefault {
		h.serveCodedHTTP(w, r, rec, rest)
		return
	}

	// 其余形态没有 /x/<name>/* 出口（manifest 校验保证不会到这）。
	notFound(w)
}

// serveProxy 把 /x/<name>/* 反代到插件的目标地址（manifest 静态 URL 或
// dynamic 插件经 __plugin.httpProxy(url) 通知的地址）。
// 走到这里时宿主的登录与 CSRF 鉴权已经完成（Fuego 中间件链在前），插件收到的是
// 已鉴权请求。目标未通知 / 进程不在 → 404（与未启用同一形状，不区分原因）。
// https 目标经 ReverseProxy 原样转发（TLS 由目标端点终止或验证）。
func (h *Host) serveProxy(w http.ResponseWriter, r *http.Request, name string, rest string) {
	h.mu.Lock()
	ss := h.servers[name]
	if ss == nil || ss.proxyURL == "" {
		h.mu.Unlock()
		notFound(w)
		return
	}
	ss.lastUsed = time.Now()
	proxyURL := ss.proxyURL
	h.mu.Unlock()
	target, perr := neturl.Parse(proxyURL)
	if perr != nil || target == nil || (target.Scheme != "http" && target.Scheme != "https") {
		writeErr(w, http.StatusBadGateway, "插件服务地址非法")
		return
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	// 插件服务只看到自己名下的路径：宿主已裁决过的 rest 直接作为转发路径
	// （/x/whatsapp/api/... → /api/...）。原前缀记到 X-Forwarded-Prefix，
	// 插件要拼绝对地址时可还原。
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

// codedReqMaxBody 是 onRequest 模式下请求体的字节上限。
const codedReqMaxBody = sandbox.MaxPayload

// serveCodedHTTP 把原始 HTTP 请求交给插件的 onRequest，并把插件返回的
// HTTPResponse 原样写出（宿主只补 X-Request-ID 与缺省 Content-Type）。
// 请求/响应过桥形状见 plugins.md「HTTP 过桥协议」；框架层错误（超限 413、
// 超时 504、插件异常 500）仍走 {message} 形状。
func (h *Host) serveCodedHTTP(w http.ResponseWriter, r *http.Request, rec registry.Plugin, rest string) {
	h.mu.Lock()
	rt := h.runtimes[rec.Name]
	h.mu.Unlock()
	if rt == nil {
		notFound(w)
		return
	}

	// 组 HTTPRequest JSON：query 保多值、headers 小写键剥 Cookie、body base64。
	var bodyB64 string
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
		bodyB64 = base64.StdEncoding.EncodeToString(raw)
	}
	headers := map[string]string{}
	for k, v := range r.Header {
		lk := strings.ToLower(k)
		if lk == "cookie" {
			continue // 凭据不出宿主（与 serveProxy 一致）
		}
		headers[lk] = strings.Join(v, ", ")
	}
	reqJSON, err := json.Marshal(map[string]any{
		"method":  r.Method,
		"path":    "/" + rest,
		"query":   r.URL.Query(),
		"headers": headers,
		"body":    bodyB64,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "服务器内部错误")
		return
	}

	// 处理请求超时（plugins.md 5 节）：default 执行体吃 CallTimeout。
	ctx, cancel := context.WithTimeout(r.Context(), h.cfg.CallTimeout)
	defer cancel()
	resJSON, err := rt.InvokeHTTP(ctx, string(reqJSON))
	if err != nil {
		h.log.Error("插件 onRequest 失败", "plugin", rec.Name, "path", rest, "err", err)
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			writeErr(w, http.StatusGatewayTimeout, "请求处理超时，请稍后重试")
		} else {
			writeErr(w, http.StatusInternalServerError, "服务器内部错误")
		}
		return
	}

	var res struct {
		Status  int               `json:"status"`
		Headers map[string]string `json:"headers"`
		Body    string            `json:"body"`
	}
	if err := json.Unmarshal([]byte(resJSON), &res); err != nil || res.Status < 200 || res.Status > 599 {
		// 插件 bug：响应不是合法形状/状态码越界，折叠成 500，原因只进日志。
		h.log.Error("插件 onRequest 返回非法响应", "plugin", rec.Name, "path", rest, "err", err, "status", res.Status)
		writeErr(w, http.StatusInternalServerError, "服务器内部错误")
		return
	}
	rawBody, derr := base64.StdEncoding.DecodeString(res.Body)
	if derr != nil || len(rawBody) > codedReqMaxBody {
		h.log.Error("插件 onRequest 响应体非法", "plugin", rec.Name, "path", rest, "err", derr, "size", len(rawBody))
		writeErr(w, http.StatusInternalServerError, "服务器内部错误")
		return
	}

	// X-Request-ID 归宿主：入站有则回显，否则生成；插件写的同名头被覆盖。
	reqID := r.Header.Get("X-Request-ID")
	if reqID == "" {
		reqID = newRequestID()
	}
	for k, v := range res.Headers {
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
	w.WriteHeader(res.Status)
	_, _ = w.Write(rawBody)
}

// newRequestID 生成 16 字节 hex 的请求 ID。
func newRequestID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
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

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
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
