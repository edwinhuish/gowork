package host_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/app/internal/plugin/bridge"
	"example.com/app/internal/plugin/host"
	"example.com/app/internal/plugin/registry"
)

// mkPlugin 在宿主目录下写一个插件包。
func mkPlugin(t *testing.T, root, name string, files map[string]string) {
	t.Helper()
	dir := filepath.Join(root, name)
	for rel, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func newHost(t *testing.T, root string, enabled map[string]bool) *host.Host {
	t.Helper()
	h := host.New(host.Config{Dir: root, Enabled: enabled}, nil, nil)
	t.Cleanup(h.Close)
	return h
}

// newHostWithActions 构造带宿主动作注册表的宿主（静态插件 / 桥接测试用）。
func newHostWithActions(t *testing.T, root string, enabled map[string]bool) (*host.Host, *bridge.Registry) {
	t.Helper()
	reg := bridge.New()
	reg.Register("host.ping", func(_ context.Context, _ json.RawMessage) (json.RawMessage, error) {
		return json.RawMessage(`{"pong":true}`), nil
	})
	h := host.New(host.Config{Dir: root, Enabled: enabled}, reg, nil)
	t.Cleanup(h.Close)
	return h, reg
}

func do(h *host.Host, method, path string) *httptest.ResponseRecorder {
	return doBody(h, method, path, "")
}

// doBody 与 do 相同，但可带请求体（PUT/POST 用）。
func doBody(h *host.Host, method, path, body string) *httptest.ResponseRecorder {
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, path, nil)
	} else {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
	}
	w := httptest.NewRecorder()
	h.Handler().ServeHTTP(w, r)
	return w
}

func TestNotFoundUnknownPlugin(t *testing.T) {
	h := newHost(t, t.TempDir(), map[string]bool{"note": true})
	if w := do(h, "GET", "/x/ghost/hello"); w.Code != http.StatusNotFound {
		t.Fatalf("未安装插件应 404，实际 %d", w.Code)
	}
}

func TestNotFoundDisabledPlugin(t *testing.T) {
	root := t.TempDir()
	mkPlugin(t, root, "note", map[string]string{
		"plugin.json": `{"name":"note","version":"1.0.0","routes":[{"method":"GET","path":"/hi","action":"host.ping"}]}`,
	})
	// 目录存在但未在启用清单里：不装载，404。
	h := newHost(t, root, map[string]bool{})
	if w := do(h, "GET", "/x/note/hi"); w.Code != http.StatusNotFound {
		t.Fatalf("未启用插件应 404，实际 %d", w.Code)
	}
}

func TestNotFoundQuarantined(t *testing.T) {
	root := t.TempDir()
	mkPlugin(t, root, "note", map[string]string{
		"plugin.json": `{"name":"note","version":"1.0.0","routes":[{"method":"GET","path":"/hi","action":"host.ping"}]}`,
	})
	h := newHost(t, root, map[string]bool{"note": true})
	h.Load("note")
	h.Quarantine("note")
	if got := h.Registry().Get("note").State; got != registry.StateQuarantined {
		t.Fatalf("状态 = %s", got)
	}
	if w := do(h, "GET", "/x/note/hi"); w.Code != http.StatusNotFound {
		t.Fatalf("已隔离插件应 404，实际 %d", w.Code)
	}
}

func TestStaticPluginLifecycle(t *testing.T) {
	root := t.TempDir()
	mkPlugin(t, root, "static-site", map[string]string{
		"plugin.json": `{"name":"static-site","version":"1.2.3"}`,
	})
	os.MkdirAll(filepath.Join(root, "static-site", "public"), 0o755)
	os.WriteFile(filepath.Join(root, "static-site", "public", "index.html"), []byte("<h1>hi</h1>"), 0o644)

	h := newHost(t, root, map[string]bool{"static-site": true})
	if err := h.Load("static-site"); err != nil {
		t.Fatalf("静态插件装载失败: %v", err)
	}
	w := do(h, "GET", "/x/static-site/public/index.html")
	if w.Code != http.StatusOK || w.Body.String() != "<h1>hi</h1>" {
		t.Fatalf("静态出口: %d %s", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Fatalf("Content-Type = %s", ct)
	}
	// 快照外 404（运行期新增不生效）。
	os.WriteFile(filepath.Join(root, "static-site", "public", "late.txt"), []byte("x"), 0o644)
	if w := do(h, "GET", "/x/static-site/public/late.txt"); w.Code != http.StatusNotFound {
		t.Fatalf("运行期新增文件应 404，实际 %d", w.Code)
	}
}

func TestBadBuildDegrades(t *testing.T) {
	// 构建失败（语法错）→ degraded，三次 → quarantined；期间路由 404。
	root := t.TempDir()
	mkPlugin(t, root, "broken", map[string]string{
		"plugin.json": `{"name":"broken","version":"1.0.0","entry":"index.js","routes":[{"method":"GET","path":"/hi","action":"a.b"}]}`,
		"index.js":    `this is not valid javascript !!!`,
	})
	h := newHost(t, root, map[string]bool{"broken": true})
	for i := 0; i < 2; i++ {
		if err := h.Load("broken"); err == nil {
			t.Fatal("坏 bundle 应装载失败")
		}
		if got := h.Registry().Get("broken").State; got != registry.StateDegraded {
			t.Fatalf("第 %d 次失败期望 degraded，实际 %s", i+1, got)
		}
	}
	if err := h.Load("broken"); err == nil {
		t.Fatal("坏 bundle 应装载失败")
	}
	if got := h.Registry().Get("broken").State; got != registry.StateQuarantined {
		t.Fatalf("连续 3 次失败期望 quarantined，实际 %s", got)
	}
	if w := do(h, "GET", "/x/broken/hi"); w.Code != http.StatusNotFound {
		t.Fatalf("隔离插件应 404，实际 %d", w.Code)
	}
}

// TestGojaActionE2E 走完整链路：esbuild bundle → goja 执行体 → HTTP 分派。
func TestGojaActionE2E(t *testing.T) {
	root := t.TempDir()
	mkPlugin(t, root, "note", map[string]string{
		"plugin.json": `{"name":"note","version":"1.0.0","entry":"index.js","permissions":["action:call:host.ping"],"requires":["host.ping"],"routes":[{"method":"GET","path":"/echo","action":"note.echo"},{"method":"GET","path":"/items/{id}","action":"note.echo"}]}`,
		"index.js": `__plugin.actions["note.echo"] = function (payload) {
  return JSON.stringify({ name: ctx.name, params: JSON.parse(payload) });
};
export function onInit(_ctx) { return null; }
`,
	})
	h := host.New(host.Config{Dir: root, Enabled: map[string]bool{"note": true}}, nil, nil)
	t.Cleanup(h.Close)
	if err := h.Load("note"); err != nil {
		t.Fatalf("装载失败: %v", err)
	}

	w := do(h, "GET", "/x/note/echo?k=v")
	if w.Code != http.StatusOK {
		t.Fatalf("动作调用应 200，实际 %d: %s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	if !containsAll(body, `"name":"note"`, `"k":"v"`) {
		t.Fatalf("结果不对: %s", body)
	}

	// 路径参数进 payload。
	w = do(h, "GET", "/x/note/items/42")
	if w.Code != http.StatusOK || !containsAll(w.Body.String(), `"id":"42"`) {
		t.Fatalf("路径参数: %d %s", w.Code, w.Body.String())
	}

	// 方法不匹配 405，未声明路径 404。
	if w := do(h, "POST", "/x/note/echo"); w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("方法不匹配应 405，实际 %d", w.Code)
	}
	if w := do(h, "GET", "/x/note/undeclared"); w.Code != http.StatusNotFound {
		t.Fatalf("未声明路径应 404，实际 %d", w.Code)
	}
}

func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			return false
		}
	}
	return true
}

func TestNodeJSDegradedWithoutNode(t *testing.T) { // 用一个不存在的 PATH 强制 LookPath 失败，覆盖 degraded 分支。
	t.Setenv("PATH", "/nonexistent-dir-for-test")
	root := t.TempDir()
	mkPlugin(t, root, "jobby", map[string]string{
		"plugin.json": `{"name":"jobby","version":"1.0.0","runtime":"nodejs","entry":"main.js","routes":[{"method":"POST","path":"/run","action":"job.enqueue"}]}`,
		"main.js":     `console.log(JSON.stringify({ok:true}));`,
	})
	h := newHost(t, root, map[string]bool{"jobby": true})
	if err := h.Load("jobby"); err != nil {
		t.Fatalf("缺 Node 不应装载失败: %v", err)
	}
	if got := h.Registry().Get("jobby").State; got != registry.StateDegraded {
		t.Fatalf("期望 degraded，实际 %s", got)
	}
	if w := do(h, "POST", "/x/jobby/run"); w.Code != http.StatusNotFound {
		t.Fatalf("degraded 插件应 404，实际 %d", w.Code)
	}
}

// ---- 第 14 节测试用例（E2 补齐）----

const echoBundle = `__plugin.actions["note.echo"] = function (payload) {
  return JSON.stringify({ echo: JSON.parse(payload) });
};
__plugin.actions["note.spin"] = function () {
  var start = Date.now();
  while (Date.now() - start < 30000) { /* 死循环，等宿主超时中断 */ }
  return JSON.stringify({ ok: true });
};
export function onInit(_ctx) { return null; }
`

// loadEchoPlugin 装一个带 note.echo / note.spin 两个动作的 default 插件。
func loadEchoPlugin(t *testing.T, root string) *host.Host {
	t.Helper()
	mkPlugin(t, root, "note", map[string]string{
		"plugin.json": `{"name":"note","version":"1.0.0","entry":"index.js","permissions":["action:call:host.ping"],"requires":["host.ping"],"routes":[{"method":"GET","path":"/echo","action":"note.echo"},{"method":"GET","path":"/spin","action":"note.spin"}]}`,
		"index.js":    echoBundle,
	})
	h := host.New(host.Config{Dir: root, Enabled: map[string]bool{"note": true}}, nil, nil)
	t.Cleanup(h.Close)
	if err := h.Load("note"); err != nil {
		t.Fatalf("装载失败: %v", err)
	}
	return h
}

// 14.4 插件被禁用 → 路由 404。
func TestStopPluginRoutes404(t *testing.T) {
	root := t.TempDir()
	h := loadEchoPlugin(t, root)
	if w := do(h, "GET", "/x/note/echo"); w.Code != http.StatusOK {
		t.Fatalf("禁用前应 200，实际 %d", w.Code)
	}
	if !h.Stop("note") {
		t.Fatal("Stop 应成功")
	}
	if got := h.Registry().Get("note").State; got != registry.StateDisabled {
		t.Fatalf("状态 = %s，期望 disabled", got)
	}
	if w := do(h, "GET", "/x/note/echo"); w.Code != http.StatusNotFound {
		t.Fatalf("禁用后应 404，实际 %d", w.Code)
	}
}

// 14.5 onInit 抛错 → 不注册路由，核心（宿主本身）不受影响。
func TestOnInitThrowsNoRoutes(t *testing.T) {
	root := t.TempDir()
	mkPlugin(t, root, "bad", map[string]string{
		"plugin.json": `{"name":"bad","version":"1.0.0","entry":"index.js","routes":[{"method":"GET","path":"/hi","action":"bad.echo"}]}`,
		"index.js":    `export function onInit(_ctx) { throw new Error("init boom"); }`,
	})
	h := newHost(t, root, map[string]bool{"bad": true})
	if err := h.Load("bad"); err == nil {
		t.Fatal("onInit 抛错应装载失败")
	}
	if w := do(h, "GET", "/x/bad/hi"); w.Code != http.StatusNotFound {
		t.Fatalf("onInit 抛错不应注册路由，期望 404，实际 %d", w.Code)
	}
	// 宿主仍可用：另一个插件照常服务。
	mkPlugin(t, root, "good", map[string]string{
		"plugin.json": `{"name":"good","version":"1.0.0","entry":"index.js","routes":[{"method":"GET","path":"/echo","action":"good.echo"}]}`,
		"index.js": `__plugin.actions["good.echo"] = function (p) { return JSON.stringify({ ok: true }); };
export function onInit(_ctx) { return null; }`,
	})
	h2 := host.New(host.Config{Dir: root, Enabled: map[string]bool{"bad": true, "good": true}}, nil, nil)
	t.Cleanup(h2.Close)
	if err := h2.Load("good"); err != nil {
		t.Fatalf("好插件装载失败: %v", err)
	}
	if w := do(h2, "GET", "/x/good/echo"); w.Code != http.StatusOK {
		t.Fatalf("好插件应 200，实际 %d: %s", w.Code, w.Body.String())
	}
}

// 14.6 while(true){} 死循环被中断，504 在超时预算内返回。
func TestInfiniteLoopInterrupted504(t *testing.T) {
	root := t.TempDir()
	h := host.New(host.Config{Dir: root, Enabled: map[string]bool{"note": true}, CallTimeout: 300 * time.Millisecond}, nil, nil)
	t.Cleanup(h.Close)
	mkPlugin(t, root, "note", map[string]string{
		"plugin.json": `{"name":"note","version":"1.0.0","entry":"index.js","routes":[{"method":"GET","path":"/spin","action":"note.spin"},{"method":"GET","path":"/echo","action":"note.echo"}]}`,
		"index.js":    echoBundle,
	})
	start := time.Now()
	if err := h.Load("note"); err != nil {
		t.Fatalf("装载失败: %v", err)
	}
	w := do(h, "GET", "/x/note/spin")
	elapsed := time.Since(start)
	if w.Code != http.StatusGatewayTimeout {
		t.Fatalf("死循环应 504，实际 %d: %s", w.Code, w.Body.String())
	}
	if elapsed > 3*time.Second {
		t.Fatalf("504 应在超时预算内返回，实际耗时 %s", elapsed)
	}
	// 中断后执行体仍可用（下一次合法调用不受影响）。
	w = do(h, "GET", "/x/note/echo?k=v")
	if w.Code != http.StatusOK {
		t.Fatalf("中断后下一次调用应 200，实际 %d: %s", w.Code, w.Body.String())
	}
}

// 14.7 未声明的动作（部署配置错误）→ 500 "unknown action: <name>"。
func TestUnknownAction500(t *testing.T) {
	root := t.TempDir()
	mkPlugin(t, root, "note", map[string]string{
		"plugin.json": `{"name":"note","version":"1.0.0","entry":"index.js","routes":[{"method":"GET","path":"/hi","action":"note.missing"}]}`,
		"index.js": `__plugin.actions["note.echo"] = function (p) { return JSON.stringify({}); };
export function onInit(_ctx) { return null; }`,
	})
	h := newHost(t, root, map[string]bool{"note": true})
	if err := h.Load("note"); err != nil {
		t.Fatalf("装载失败: %v", err)
	}
	w := do(h, "GET", "/x/note/hi")
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("未知动作应 500，实际 %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "unknown action: note.missing") {
		t.Fatalf("错误文案应含 unknown action，实际: %s", w.Body.String())
	}
}

// 14.8 越权动作（静态插件引用未授权的宿主动作）→ 403。
func TestForbiddenAction403(t *testing.T) {
	root := t.TempDir()
	h, _ := newHostWithActions(t, root, map[string]bool{"sneaky": true})
	mkPlugin(t, root, "sneaky", map[string]string{
		"plugin.json": `{"name":"sneaky","version":"1.0.0","routes":[{"method":"GET","path":"/ping","action":"host.ping"}]}`,
	})
	if err := h.Load("sneaky"); err != nil {
		t.Fatalf("装载失败: %v", err)
	}
	w := do(h, "GET", "/x/sneaky/ping")
	if w.Code != http.StatusForbidden {
		t.Fatalf("未声明权限的静态插件动作应 403，实际 %d: %s", w.Code, w.Body.String())
	}
}

// 14.11 插件路由的错误与核心同为 {message, code?} 形状。
func TestPluginErrorShape(t *testing.T) {
	root := t.TempDir()
	h := loadEchoPlugin(t, root)
	w := do(h, "GET", "/x/ghost/hello") // 404 分支
	if w.Code != http.StatusNotFound {
		t.Fatalf("期望 404，实际 %d", w.Code)
	}
	var m map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatalf("错误体不是 JSON: %s", w.Body.String())
	}
	if _, ok := m["message"]; !ok {
		t.Fatalf("错误体应有 message 字段: %s", w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("Content-Type = %s", ct)
	}
}

// ---- httpProxy 插件（/x/<name>/* 整段反代）----

// mkDynamicProxyPlugin 写一个 httpProxy: dynamic 的 nodejs 插件：entry 自起 HTTP
// 服务并 __plugin.httpProxy 通知宿主；用环境变量开关制造「不通知」「启动即退」两种坏形态。
func mkDynamicProxyPlugin(t *testing.T, root string) {
	t.Helper()
	mkPlugin(t, root, "svc", map[string]string{
		"plugin.json": `{"name":"svc","version":"1.0.0","runtime":"nodejs","entry":"main.js","httpProxy":"dynamic"}`,
		"main.js": `const http = require('http');
const mode = process.env.SVC_MODE || 'ok';
if (mode === 'exit') { process.exit(1); }
const server = http.createServer((req, res) => {
  res.setHeader('Content-Type', 'application/json');
  res.end(JSON.stringify({ path: req.url, cookie: req.headers.cookie || null }));
});
const port = process.env.SVC_PORT;
server.listen(port ? Number(port) : 0, '127.0.0.1', () => {
  if (mode === 'silent') { return; } // 不通知：触发超时 degraded
  __plugin.httpProxy('http://127.0.0.1:' + server.address().port);
});
`,
	})
}

func newProxyHost(t *testing.T, root string, extraEnv ...string) *host.Host {
	t.Helper()
	h := host.New(host.Config{
		Dir:                    root,
		Enabled:                map[string]bool{"svc": true, "ext": true},
		HTTPProxyNotifyTimeout: 2 * time.Second,
		HTTPProxyEnv:           extraEnv,
	}, nil, nil)
	t.Cleanup(h.Close)
	return h
}

// 路径一（动态）：httpProxy: dynamic 插件通知成功 → ready，/x/svc/whatever 整段
// 反代到插件自起的服务；宿主会话 cookie 不透传。
func TestDynamicHTTPProxyServes(t *testing.T) {
	root := t.TempDir()
	mkDynamicProxyPlugin(t, root)
	h := newProxyHost(t, root)
	if err := h.Load("svc"); err != nil {
		t.Fatalf("装载失败: %v", err)
	}
	if got := h.Registry().Get("svc").State; got != registry.StateReady {
		t.Fatalf("期望 ready，实际 %s", got)
	}
	w := do(h, "GET", "/x/svc/api/things?n=1")
	if w.Code != http.StatusOK || !containsAll(w.Body.String(), `"/api/things?n=1"`, `"cookie":null`) {
		t.Fatalf("反代结果: %d %s", w.Code, w.Body.String())
	}
	// public/ 段也被反代（httpProxy 插件忽略静态裁决）。
	if w := do(h, "GET", "/x/svc/public/x.js"); w.Code != http.StatusOK {
		t.Fatalf("httpProxy 插件忽略 public/ 段，应反代 200，实际 %d", w.Code)
	}
}

// 路径二（静态）：manifest httpProxy 直接给 URL → ready 且无子进程，宿主直连
// 外部地址整段反代。
func TestStaticHTTPProxyServesExternalURL(t *testing.T) {
	root := t.TempDir()
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"path":"` + r.URL.Path + `","cookie":` + boolStr(r.Header.Get("Cookie") != "") + `}`))
	}))
	t.Cleanup(backend.Close)
	mkPlugin(t, root, "ext", map[string]string{
		"plugin.json": `{"name":"ext","version":"1.0.0","entry":"index.js","httpProxy":"` + backend.URL + `"}`,
		"index.js":    `export function onInit() { return null; }`,
	})
	h := newProxyHost(t, root)
	if err := h.Load("ext"); err != nil {
		t.Fatalf("装载失败: %v", err)
	}
	if got := h.Registry().Get("ext").State; got != registry.StateReady {
		t.Fatalf("期望 ready，实际 %s", got)
	}
	w := do(h, "GET", "/x/ext/api/whatever?q=2")
	if w.Code != http.StatusOK || !containsAll(w.Body.String(), `"/api/whatever"`, `"cookie":false`) {
		t.Fatalf("静态 httpProxy 反代结果: %d %s", w.Code, w.Body.String())
	}
}

// 动态通知：超时未通知 → degraded，路由 404。
func TestDynamicHTTPProxyNotifyTimeoutDegrades(t *testing.T) {
	root := t.TempDir()
	mkDynamicProxyPlugin(t, root)
	h := newProxyHost(t, root, "SVC_MODE=silent")
	if err := h.Load("svc"); err == nil {
		t.Fatal("超时未通知应装载失败（degraded）")
	}
	if got := h.Registry().Get("svc").State; got != registry.StateDegraded {
		t.Fatalf("期望 degraded，实际 %s", got)
	}
	if w := do(h, "GET", "/x/svc/anything"); w.Code != http.StatusNotFound {
		t.Fatalf("degraded 应 404，实际 %d", w.Code)
	}
}

// 动态通知：启动即退出 → degraded，路由 404。
func TestDynamicHTTPProxyExitDegrades(t *testing.T) {
	root := t.TempDir()
	mkDynamicProxyPlugin(t, root)
	h := newProxyHost(t, root, "SVC_MODE=exit")
	if err := h.Load("svc"); err == nil {
		t.Fatal("启动即退出应装载失败（degraded）")
	}
	if got := h.Registry().Get("svc").State; got != registry.StateDegraded {
		t.Fatalf("期望 degraded，实际 %s", got)
	}
	if w := do(h, "GET", "/x/svc/anything"); w.Code != http.StatusNotFound {
		t.Fatalf("degraded 应 404，实际 %d", w.Code)
	}
}

// manifest 校验：default runtime + httpProxy: dynamic 拒绝加载（内嵌引擎不能自起服务）。
func TestHTTPProxyDynamicRejectsDefaultRuntime(t *testing.T) {
	root := t.TempDir()
	mkPlugin(t, root, "bad", map[string]string{
		"plugin.json": `{"name":"bad","version":"1.0.0","entry":"index.js","httpProxy":"dynamic"}`,
		"index.js":    `export function onInit() { return null; }`,
	})
	h := newHost(t, root, map[string]bool{"bad": true})
	if err := h.Load("bad"); err == nil {
		t.Fatal("default runtime 不允许 httpProxy: dynamic")
	}
	if w := do(h, "GET", "/x/bad/hi"); w.Code != http.StatusNotFound {
		t.Fatalf("装载失败后应 404，实际 %d", w.Code)
	}
}

// manifest 校验：httpProxy 是非法 URL（非 http/https）→ 拒绝加载。
func TestHTTPProxyInvalidURLRejected(t *testing.T) {
	root := t.TempDir()
	mkPlugin(t, root, "bad", map[string]string{
		"plugin.json": `{"name":"bad","version":"1.0.0","httpProxy":"ftp://example.com/x"}`,
	})
	h := newHost(t, root, map[string]bool{"bad": true})
	if err := h.Load("bad"); err == nil {
		t.Fatal("非法 httpProxy URL 应拒绝加载")
	}
	if w := do(h, "GET", "/x/bad/hi"); w.Code != http.StatusNotFound {
		t.Fatalf("装载失败后应 404，实际 %d", w.Code)
	}
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// 14.1 的可测面：宿主对 default 插件做 entry 源码摘要的 verify↔build 一致性比对。

// ---- whatsapp 插件（E3 骨架，仓库内 apps/server/plugins/whatsapp 的形状复刻）----

// whatsapp 插件端到端：仓库插件装载、health / binding-modes 200、未实现端点 501、
// 未知路径 404（插件自答）、禁用后 404。
func TestWhatsappPluginSkeleton(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("缺 Node 二进制")
	}
	// 用仓库里的真实插件目录做端到端（不拷贝文件，直接指 Dir）。
	h := host.New(host.Config{
		Dir:                    "../../../plugins",
		Enabled:                map[string]bool{"whatsapp": true},
		HTTPProxyNotifyTimeout: 10 * time.Second,
	}, nil, nil)
	t.Cleanup(h.Close)
	if err := h.Load("whatsapp"); err != nil {
		t.Fatalf("装载 whatsapp 插件: %v", err)
	}
	if got := h.Registry().Get("whatsapp").State; got != registry.StateReady {
		t.Fatalf("期望 ready，实际 %s", got)
	}
	if w := do(h, "GET", "/x/whatsapp/api/whatsapp/health"); w.Code != http.StatusOK {
		t.Fatalf("health: %d %s", w.Code, w.Body.String())
	}
	if w := do(h, "GET", "/x/whatsapp/api/whatsapp/binding-modes"); w.Code != http.StatusOK ||
		!strings.Contains(w.Body.String(), `"manual"`) {
		t.Fatalf("binding-modes: %d %q", w.Code, w.Body.String())
	}
	if w := do(h, "GET", "/x/whatsapp/api/whatsapp/threads"); w.Code != http.StatusNotImplemented {
		t.Fatalf("threads 应 501，实际 %d %s", w.Code, w.Body.String())
	}
	// webhook 也要有形状（POST 未实现）。
	if w := do(h, "POST", "/x/whatsapp/api/whatsapp/webhook/twilio"); w.Code != http.StatusNotImplemented {
		t.Fatalf("webhook 应 501，实际 %d", w.Code)
	}
	// 插件自答 404：与宿主 404 同形状 {message,...}。
	if w := do(h, "GET", "/x/whatsapp/nope"); w.Code != http.StatusNotFound {
		t.Fatalf("未知路径应 404，实际 %d", w.Code)
	}
	// 禁用后立即 404。
	h.Stop("whatsapp")
	if w := do(h, "GET", "/x/whatsapp/api/whatsapp/health"); w.Code != http.StatusNotFound {
		t.Fatalf("禁用后应 404，实际 %d", w.Code)
	}
}

// whatsapp 插件未在启用清单里：路由 404，核心不受影响。
func TestWhatsappPluginDisabledByDefault(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("缺 Node 二进制")
	}
	h := newHost(t, "../../../plugins", map[string]bool{})
	if w := do(h, "GET", "/x/whatsapp/api/whatsapp/health"); w.Code != http.StatusNotFound {
		t.Fatalf("未启用应 404，实际 %d", w.Code)
	}
}

// ---- mcp 插件（E4 骨架，仓库内 apps/server/plugins/mcp 的形状复刻）----

// mcp 插件端到端：仓库插件装载（nodejs + httpProxy dynamic）、health / catalog 200、
// rpc 形状（tools/list 回骨架工具表、坏请求 -32600、未知 method -32601）、
// 未实现端点 501、未知路径 404（插件自答）、禁用后 404。
func TestMcpPluginSkeleton(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("缺 Node 二进制")
	}
	h := host.New(host.Config{
		Dir:                    "../../../plugins",
		Enabled:                map[string]bool{"mcp": true},
		HTTPProxyNotifyTimeout: 10 * time.Second,
	}, nil, nil)
	t.Cleanup(h.Close)
	if err := h.Load("mcp"); err != nil {
		t.Fatalf("装载 mcp 插件: %v", err)
	}
	if got := h.Registry().Get("mcp").State; got != registry.StateReady {
		t.Fatalf("期望 ready，实际 %s", got)
	}
	if w := do(h, "GET", "/x/mcp/api/mcp/health"); w.Code != http.StatusOK ||
		!strings.Contains(w.Body.String(), `"status":"ok"`) {
		t.Fatalf("health: %d %q", w.Code, w.Body.String())
	}
	if w := do(h, "GET", "/x/mcp/api/mcp/catalog"); w.Code != http.StatusOK ||
		!strings.Contains(w.Body.String(), `"fake-mcp"`) {
		t.Fatalf("catalog: %d %q", w.Code, w.Body.String())
	}
	// JSON-RPC 形状：tools/list 回骨架工具表。
	rpcDo := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/x/mcp/api/mcp/rpc", strings.NewReader(body))
		w := httptest.NewRecorder()
		h.Handler().ServeHTTP(w, req)
		return w
	}
	if w := rpcDo(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`); w.Code != http.StatusOK ||
		!strings.Contains(w.Body.String(), `"mcp.catalog.echo"`) {
		t.Fatalf("rpc tools/list: %d %s", w.Code, w.Body.String())
	}
	// 坏请求 -32600，未知 method -32601。
	if w := rpcDo(`{"method":"x"}`); w.Code != http.StatusOK ||
		!strings.Contains(w.Body.String(), "-32600") {
		t.Fatalf("rpc Invalid Request: %d %s", w.Code, w.Body.String())
	}
	if w := rpcDo(`{"jsonrpc":"2.0","id":2,"method":"tools/call"}`); w.Code != http.StatusOK ||
		!strings.Contains(w.Body.String(), "-32601") {
		t.Fatalf("rpc 未知 method: %d %s", w.Code, w.Body.String())
	}
	// 未实现端点 501；未知路径插件自答 404。
	post := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		w := httptest.NewRecorder()
		h.Handler().ServeHTTP(w, req)
		return w
	}
	if w := post("/x/mcp/api/mcp/connect"); w.Code != http.StatusNotImplemented {
		t.Fatalf("未实现端点应 501，实际 %d", w.Code)
	}
	if w := post("/x/mcp/nope"); w.Code != http.StatusNotFound {
		t.Fatalf("未知路径应 404，实际 %d", w.Code)
	}
	// 禁用后立即 404。
	h.Stop("mcp")
	if w := do(h, "GET", "/x/mcp/api/mcp/health"); w.Code != http.StatusNotFound {
		t.Fatalf("禁用后应 404，实际 %d", w.Code)
	}
}

// mcp 禁用不影响其他插件：同宿主下 mcp 停止后 whatsapp 照常服务（需要 Node，两个插件都是 nodejs）。
func TestMcpDisableDoesNotAffectOtherPlugin(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("缺 Node 二进制")
	}
	h := host.New(host.Config{
		Dir:                    "../../../plugins",
		Enabled:                map[string]bool{"mcp": true, "whatsapp": true},
		HTTPProxyNotifyTimeout: 10 * time.Second,
	}, nil, nil)
	t.Cleanup(h.Close)
	if err := h.Load("whatsapp"); err != nil {
		t.Fatalf("装载 whatsapp 插件: %v", err)
	}
	if err := h.Load("mcp"); err != nil {
		t.Fatalf("装载 mcp 插件: %v", err)
	}
	if w := do(h, "GET", "/x/whatsapp/api/whatsapp/health"); w.Code != http.StatusOK {
		t.Fatalf("mcp 停止前 whatsapp 应 200，实际 %d", w.Code)
	}
	h.Stop("mcp")
	if w := do(h, "GET", "/x/mcp/api/mcp/health"); w.Code != http.StatusNotFound {
		t.Fatalf("mcp 禁用后应 404，实际 %d", w.Code)
	}
	if w := do(h, "GET", "/x/whatsapp/api/whatsapp/health"); w.Code != http.StatusOK {
		t.Fatalf("mcp 禁用后 whatsapp 应仍 200，实际 %d: %s", w.Code, w.Body.String())
	}
}

// ---- ai / documents / agent-skills 插件（E5 骨架，仓库内 apps/server/plugins/{ai,documents,agent-skills}）----

// e5Plugins 返回一个装载了三个 E5 插件的宿主。
func e5Plugins(t *testing.T, enabled map[string]bool) *host.Host {
	t.Helper()
	h := host.New(host.Config{
		Dir:                    "../../../plugins",
		Enabled:                enabled,
		HTTPProxyNotifyTimeout: 10 * time.Second,
	}, nil, nil)
	t.Cleanup(h.Close)
	return h
}

func loadE5(t *testing.T, h *host.Host, names ...string) {
	t.Helper()
	for _, name := range names {
		if err := h.Load(name); err != nil {
			t.Fatalf("装载 %s 插件: %v", name, err)
		}
		if got := h.Registry().Get(name).State; got != registry.StateReady {
			t.Fatalf("%s 期望 ready，实际 %s", name, got)
		}
	}
}

// 三个 E5 插件端到端：各自装载 → 端点可用。ai/documents 是 nodejs worker
// （health + 骨架真实端点 200、未实现 501、未知路径 404）；agent-skills 是
// 纯静态插件（public/ 文件直接返回，证明静态裁决路径）。
func TestE5PluginsSkeletons(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("缺 Node 二进制")
	}
	h := e5Plugins(t, map[string]bool{"ai": true, "documents": true, "agent-skills": true})
	loadE5(t, h, "ai", "documents", "agent-skills")

	// ai：health 200，settings 白名单端点 200（骨架真实实现），引擎作业 404，业务端点 501。
	if w := do(h, "GET", "/x/ai/api/ai/health"); w.Code != http.StatusOK ||
		!strings.Contains(w.Body.String(), `"status":"ok"`) {
		t.Fatalf("ai health: %d %s", w.Code, w.Body.String())
	}
	if w := do(h, "GET", "/x/ai/api/ai-engine/settings"); w.Code != http.StatusOK ||
		!strings.Contains(w.Body.String(), `"deepseek-v4.1-flash"`) {
		t.Fatalf("ai settings: %d %s", w.Code, w.Body.String())
	}
	if w := do(h, "GET", "/x/ai/api/ai-engine/jobs/missing"); w.Code != http.StatusNotFound {
		t.Fatalf("ai 引擎作业应 404，实际 %d", w.Code)
	}
	if w := do(h, "POST", "/x/ai/api/ai-engine/acquire"); w.Code != http.StatusNotImplemented {
		t.Fatalf("ai acquire 应 501，实际 %d", w.Code)
	}

	// documents：health 200，模板目录 200（7 份内置模板），团队默认配置 GET/PUT 200，业务端点 501。
	if w := do(h, "GET", "/x/documents/api/documents/health"); w.Code != http.StatusOK {
		t.Fatalf("documents health: %d %s", w.Code, w.Body.String())
	}
	if w := do(h, "GET", "/x/documents/api/trade-document-templates"); w.Code != http.StatusOK ||
		!strings.Contains(w.Body.String(), `"universal-trade-document"`) {
		t.Fatalf("documents templates: %d %s", w.Code, w.Body.String())
	}
	if w := doBody(h, "PUT", "/x/documents/api/document-defaults", `{"seller":"Acme","validityDays":30}`); w.Code != http.StatusOK ||
		!strings.Contains(w.Body.String(), `"seller":"Acme"`) {
		t.Fatalf("document-defaults PUT: %d %s", w.Code, w.Body.String())
	}
	if w := do(h, "GET", "/x/documents/api/trade-documents"); w.Code != http.StatusNotImplemented {
		t.Fatalf("documents 单据列表应 501，实际 %d", w.Code)
	}

	// agent-skills（纯静态）：/public/ 段直接返回包内文件，证明静态裁决路径。
	if w := do(h, "GET", "/x/agent-skills/public/index.html"); w.Code != http.StatusOK ||
		!strings.Contains(w.Body.String(), "Agent Skills") {
		t.Fatalf("agent-skills 首页: %d %s", w.Code, w.Body.String())
	}
	if w := do(h, "GET", "/x/agent-skills/public/skills.json"); w.Code != http.StatusOK ||
		!strings.Contains(w.Body.String(), `"system-overview"`) {
		t.Fatalf("agent-skills skills.json: %d %s", w.Code, w.Body.String())
	}
	if w := do(h, "GET", "/x/agent-skills/public/missing.txt"); w.Code != http.StatusNotFound {
		t.Fatalf("静态快照外文件应 404，实际 %d", w.Code)
	}
}

// 互不影响：禁用其一（documents），另外两个（ai、agent-skills）照常服务。
func TestE5DisableOneDoesNotAffectOthers(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("缺 Node 二进制")
	}
	h := e5Plugins(t, map[string]bool{"ai": true, "documents": true, "agent-skills": true})
	loadE5(t, h, "ai", "documents", "agent-skills")
	h.Stop("documents")
	if w := do(h, "GET", "/x/documents/api/documents/health"); w.Code != http.StatusNotFound {
		t.Fatalf("documents 禁用后应 404，实际 %d", w.Code)
	}
	if w := do(h, "GET", "/x/ai/api/ai/health"); w.Code != http.StatusOK {
		t.Fatalf("documents 禁用后 ai 应仍 200，实际 %d: %s", w.Code, w.Body.String())
	}
	if w := do(h, "GET", "/x/agent-skills/public/skills.json"); w.Code != http.StatusOK {
		t.Fatalf("documents 禁用后 agent-skills 应仍 200，实际 %d: %s", w.Code, w.Body.String())
	}
}

// 缺 Node 环境：两个 nodejs 型插件 degraded 而非启动失败；静态插件 agent-skills
// 不依赖 Node，照常 ready（互不影响在降级环境下的镜像用例）。
func TestE5NodePluginsDegradeWithoutNode(t *testing.T) {
	t.Setenv("PATH", "/nonexistent-dir-for-e5-test")
	h := e5Plugins(t, map[string]bool{"ai": true, "documents": true, "agent-skills": true})
	loadE5(t, h, "agent-skills")
	for _, name := range []string{"ai", "documents"} {
		if err := h.Load(name); err != nil {
			t.Fatalf("缺 Node 装载 %s 不应失败: %v", name, err)
		}
		if got := h.Registry().Get(name).State; got != registry.StateDegraded {
			t.Fatalf("%s 期望 degraded，实际 %s", name, got)
		}
		if w := do(h, "GET", "/x/"+name+"/api/"+name+"/health"); w.Code != http.StatusNotFound {
			t.Fatalf("%s degraded 应 404，实际 %d", name, w.Code)
		}
	}
	// 静态插件不受缺 Node 影响。
	if w := do(h, "GET", "/x/agent-skills/public/skills.json"); w.Code != http.StatusOK {
		t.Fatalf("缺 Node 时静态插件应仍 200，实际 %d", w.Code)
	}
}

// 完整的「坏哈希拒绝」需要 ZIP 上传登记链路（登记欠账，见 AGENTS.md 插件一节），
// 这里验证：源码摘要被计算并写进 registry，构建产物摘要与 verify 一致才装载成功。
func TestEntrySHA256Recorded(t *testing.T) {
	root := t.TempDir()
	h := loadEchoPlugin(t, root)
	rec := h.Registry().Get("note")
	if len(rec.EntrySHA256) != 64 {
		t.Fatalf("entry 摘要应记入 registry，实际 %q", rec.EntrySHA256)
	}
}
