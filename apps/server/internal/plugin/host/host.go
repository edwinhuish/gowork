// Package host 是插件宿主：从磁盘装载插件、落生命周期状态、服务 /api/x/<plugin>/...。
//
// 装载流程（plugins.md 第 5 节）：扫描目录 → manifest → verify（ZIP 摘要 +
// public/ 配额 + requires 与权限声明对齐）→ build（default 有 entry 时 esbuild）→
// 初始化执行体 → ready。nodejs 缺二进制 / 单个插件装载失败 → degraded（不失败
// 不重启）；连续 3 次启动失败 → quarantined（进程内计数）。degraded 的 nodejs
// 插件找到二进制后可恢复：宿主用 Go 侧定时器每 30s 重试一次探测。
//
// 路由段语义（plugins.md 第 2 节 + AGENTS.md 第 1 节）：
//   - /api/x/<plugin>/public/<path> 是包内 public/ 的 GET/HEAD 静态出口；
//   - /api/x/<plugin>/<path> 按 manifest.routes 匹配后分派到动作；
//   - 未启用 / 未安装 / 已隔离 / 降级一律 404，不区分原因；manifest 里没声明的
//     路径也 404（已启用插件只 405 方法不匹配）；
//   - 未知动作（部署配置错误）500，越权 403（宿主记 warn），处理超时 504。
package host

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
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
	nodes    map[string]*node.Runner    // name → nodejs 执行器（ready 才有）
	pub      map[string]*static.Snapshot
	failCnt  map[string]int
	stopCh   chan struct{}
	stopOnce sync.Once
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
	return &Host{
		cfg:      cfg,
		reg:      registry.New(),
		log:      log,
		calls:    bridge.NewCaller(actions, log, 5*time.Second),
		eng:      engine.New(),
		runtimes: map[string]*engine.Runtime{},
		nodes:    map[string]*node.Runner{},
		pub:      map[string]*static.Snapshot{},
		failCnt:  map[string]int{},
		stopCh:   make(chan struct{}),
	}
}

// Registry 暴露生命周期状态（健康检查 / 运维查询用）。
func (h *Host) Registry() *registry.Registry { return h.reg }

// Start 装载全部启用的插件并启动 nodejs degraded 重试循环。
// 单个插件失败只记日志并落状态，不阻断其余插件。
func (h *Host) Start() {
	h.LoadAll()
	go h.retryDegradedNodeJS()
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
		Actions: m.Actions, Requires: m.Requires, Permissions: m.Permissions,
	}
	for _, r := range m.Routes {
		rec.Routes = append(rec.Routes, registry.RouteSpec{Method: r.Method, Path: r.Path, Action: r.Action})
	}

	switch {
	case !m.HasCode:
		// 静态插件：无执行体，直接 ready（动作走宿主登记的宿主动作）。
		rec.State = registry.StateReady
		h.reg.Upsert(rec)
		h.setSide(m.Name, nil, nil, snap)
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
		rt, err := engine.InitRuntime(h.eng, res.Bundle, engine.RuntimeOptions{
			Name:        m.Name,
			Version:     m.Version,
			Permissions: m.Permissions,
			Requires:    m.Requires,
			Call:        (&bridge.Bridge{Caller: h.calls, Perms: m.Permissions, Reqs: m.Requires}).Call,
			Log:         h.log,
		}, 10*time.Second)
		if err != nil {
			rec.State = registry.StateDegraded
			h.reg.Upsert(rec)
			h.setSide(m.Name, nil, nil, snap)
			h.markFailure(name, dir, m)
			return fmt.Errorf("初始化执行体失败: %w", err)
		}
		rec.State = registry.StateReady
		h.reg.Upsert(rec)
		h.setSide(m.Name, rt, nil, snap)
		return nil

	case m.Runtime == manifest.RuntimeNodeJS:
		bin, err := exec.LookPath("node")
		if err != nil {
			// 缺 Node 二进制：degraded 而不是启动失败（文档 8.2 节）。
			rec.State = registry.StateDegraded
			h.reg.Upsert(rec)
			h.setSide(m.Name, nil, nil, snap)
			h.log.Warn("nodejs 插件缺 Node 二进制，进入 degraded", "plugin", m.Name)
			return nil
		}
		rec.State = registry.StateReady
		h.reg.Upsert(rec)
		h.setSide(m.Name, nil, &node.Runner{
			NodeBin: bin,
			Entry:   filepath.Join(dir, filepath.FromSlash(m.Entry)),
			Dir:     dir,
		}, snap)
		return nil
	}
	h.markFailure(name, dir, m)
	return fmt.Errorf("插件 %s 的 runtime %q 未知", name, m.Runtime)
}

// setSide 原子地更新插件的三份运行期旁表（runtimes / nodes / pub），并清失败计数。
func (h *Host) setSide(name string, rt *engine.Runtime, nr *node.Runner, snap *static.Snapshot) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if rt != nil {
		h.runtimes[name] = rt
	} else {
		delete(h.runtimes, name)
	}
	if nr != nil {
		h.nodes[name] = nr
	} else {
		delete(h.nodes, name)
	}
	h.pub[name] = snap
	delete(h.failCnt, name)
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
	h.mu.Lock()
	rt := h.runtimes[name]
	delete(h.runtimes, name)
	delete(h.nodes, name)
	h.mu.Unlock()
	if rt != nil {
		rt.Close()
	}
	return true
}

// Stop 禁用插件：执行体销毁、状态置 disabled、路由 404。
func (h *Host) Stop(name string) bool {
	if !h.reg.SetState(name, registry.StateDisabled) {
		return false
	}
	h.mu.Lock()
	rt := h.runtimes[name]
	delete(h.runtimes, name)
	delete(h.nodes, name)
	h.mu.Unlock()
	if rt != nil {
		rt.Close()
	}
	return true
}

// Close 停止重试循环并销毁全部执行体。
func (h *Host) Close() {
	h.stopOnce.Do(func() { close(h.stopCh) })
	h.mu.Lock()
	rts := h.runtimes
	h.runtimes = map[string]*engine.Runtime{}
	h.nodes = map[string]*node.Runner{}
	h.mu.Unlock()
	for _, rt := range rts {
		rt.Close()
	}
}

// ---- HTTP ----

// Handler 返回挂在 /api/x/ 下的 http.Handler；请求路径带不带 /api/x/ 前缀都能处理。
func (h *Host) Handler() http.Handler {
	return http.HandlerFunc(h.serveHTTP)
}

func (h *Host) serveHTTP(w http.ResponseWriter, r *http.Request) {
	// 形如 /api/x/<plugin>/<rest>；挂载点把 /api/x/ 交给这里，也可能整段进来
	// （测试直调），两种都剥掉前缀。
	seg := strings.TrimPrefix(r.URL.Path, "/api/x/")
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

	if rest == "public" || strings.HasPrefix(rest, "public/") {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			writeErr(w, http.StatusMethodNotAllowed, "静态资源只支持 GET / HEAD")
			return
		}
		h.servePublic(w, rec, strings.TrimPrefix(rest, "public/"))
		return
	}

	h.serveRoute(w, r, rec, rest)
}

// serveRoute 按 manifest 声明的路由匹配方法与路径，分派到动作。
func (h *Host) serveRoute(w http.ResponseWriter, r *http.Request, rec registry.Plugin, rest string) {
	matched := false
	for _, rt := range rec.Routes {
		params, ok := matchRoute(rt.Path, rest)
		if !ok {
			continue
		}
		matched = true
		if rt.Method == r.Method {
			h.dispatch(w, r, rec, rt.Action, params)
			return
		}
	}
	if matched {
		// 文档 2 节：已启用插件「方法不匹配」给 405；未声明路径仍 404。
		w.Header().Set("Allow", h.allowedMethods(rec, rest))
		writeErr(w, http.StatusMethodNotAllowed, "方法不被允许")
		return
	}
	notFound(w)
}

// dispatch 执行动作：default 走执行体，nodejs 走子进程；两者失败对外折叠。
func (h *Host) dispatch(w http.ResponseWriter, r *http.Request, rec registry.Plugin, action string, params map[string]string) {
	payload, err := buildPayload(r, params)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	var out json.RawMessage
	switch {
	case rec.HasCode && rec.Runtime == manifest.RuntimeDefault:
		h.mu.Lock()
		rt := h.runtimes[rec.Name]
		h.mu.Unlock()
		if rt == nil {
			notFound(w)
			return
		}
		// 处理请求超时（plugins.md 5 节）：default 执行体也吃 CallTimeout，
		// 不能只等客户端断开。
		ctx, cancel := context.WithTimeout(r.Context(), h.cfg.CallTimeout)
		defer cancel()
		if !rt.HasAction(action) {
			// 插件没登记这个动作：部署配置错误，按第 6 节给 unknown action 文案。
			writeErr(w, http.StatusInternalServerError, "unknown action: "+action)
			return
		}
		out, err = rt.Invoke(ctx, action, payload)
	case rec.HasCode && rec.Runtime == manifest.RuntimeNodeJS:
		h.mu.Lock()
		nr := h.nodes[rec.Name]
		h.mu.Unlock()
		if nr == nil {
			notFound(w)
			return
		}
		out, err = nr.Invoke(r.Context(), action, string(payload), h.cfg.CallTimeout)
	default:
		// 静态插件：动作必须是宿主登记的宿主动作（没有插件执行体参与）。
		if !sandbox.AllowsCall(rec.Permissions, action) {
			h.log.Warn("插件动作越权", "plugin", rec.Name, "action", action)
			writeErr(w, http.StatusForbidden, "forbidden action")
			return
		}
		fn, ok := h.calls.LookupHostAction(action)
		if !ok {
			writeErr(w, http.StatusInternalServerError, "unknown action: "+action)
			return
		}
		out, err = fn(r.Context(), payload)
	}
	if err != nil {
		h.dispatchError(w, r, rec, action, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// dispatchError 折叠动作错误：超时 504，其余 500；真实原因只进日志。
func (h *Host) dispatchError(w http.ResponseWriter, r *http.Request, rec registry.Plugin, action string, err error) {
	h.log.Error("插件动作失败", "plugin", rec.Name, "action", action, "err", err)
	switch {
	case errors.Is(err, context.DeadlineExceeded) || errors.Is(err, r.Context().Err()):
		writeErr(w, http.StatusGatewayTimeout, "请求处理超时，请稍后重试")
	default:
		writeErr(w, http.StatusInternalServerError, "服务器内部错误")
	}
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

// buildPayload 把查询参数、路径参数与请求体合成动作 payload（JSON 对象）。
// query 值恒为字符串；body 的对象字段覆盖同名 query 键。
func buildPayload(r *http.Request, params map[string]string) (json.RawMessage, error) {
	obj := map[string]any{}
	for k, v := range r.URL.Query() {
		if len(v) == 1 {
			obj[k] = v[0]
		} else {
			obj[k] = v
		}
	}
	for k, v := range params {
		obj[k] = v
	}
	if r.Body != nil && r.Method != http.MethodGet && r.Method != http.MethodHead {
		var body map[string]any
		dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, sandbox.MaxPayload))
		if err := dec.Decode(&body); err == nil {
			for k, v := range body {
				obj[k] = v
			}
		}
	}
	b, err := json.Marshal(obj)
	if err != nil {
		return nil, errors.New("payload 编码失败")
	}
	if len(b) > sandbox.MaxPayload {
		return nil, fmt.Errorf("payload 超过 %d 字节上限", sandbox.MaxPayload)
	}
	return b, nil
}

// matchRoute 匹配路径模板（段式 {param}），返回参数表。
func matchRoute(pattern, path string) (map[string]string, bool) {
	pp := splitSegments(pattern)
	sp := splitSegments(path)
	if len(pp) != len(sp) {
		return nil, false
	}
	params := map[string]string{}
	for i, seg := range pp {
		if strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}") {
			params[seg[1:len(seg)-1]] = sp[i]
			continue
		}
		if seg != sp[i] {
			return nil, false
		}
	}
	return params, true
}

func splitSegments(p string) []string {
	p = strings.Trim(p, "/")
	if p == "" {
		return nil
	}
	return strings.Split(p, "/")
}

func (h *Host) allowedMethods(rec registry.Plugin, rest string) string {
	set := map[string]bool{}
	for _, rt := range rec.Routes {
		if _, ok := matchRoute(rt.Path, rest); ok {
			set[rt.Method] = true
		}
	}
	m := "GET, HEAD"
	for k := range set {
		m += ", " + k
	}
	return m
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
