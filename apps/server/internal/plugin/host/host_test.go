package host_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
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
	req := httptest.NewRequest(method, path, nil)
	w := httptest.NewRecorder()
	h.Handler().ServeHTTP(w, req)
	return w
}

func TestNotFoundUnknownPlugin(t *testing.T) {
	h := newHost(t, t.TempDir(), map[string]bool{"note": true})
	if w := do(h, "GET", "/api/x/ghost/hello"); w.Code != http.StatusNotFound {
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
	if w := do(h, "GET", "/api/x/note/hi"); w.Code != http.StatusNotFound {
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
	if w := do(h, "GET", "/api/x/note/hi"); w.Code != http.StatusNotFound {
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
	w := do(h, "GET", "/api/x/static-site/public/index.html")
	if w.Code != http.StatusOK || w.Body.String() != "<h1>hi</h1>" {
		t.Fatalf("静态出口: %d %s", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Fatalf("Content-Type = %s", ct)
	}
	// 快照外 404（运行期新增不生效）。
	os.WriteFile(filepath.Join(root, "static-site", "public", "late.txt"), []byte("x"), 0o644)
	if w := do(h, "GET", "/api/x/static-site/public/late.txt"); w.Code != http.StatusNotFound {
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
	if w := do(h, "GET", "/api/x/broken/hi"); w.Code != http.StatusNotFound {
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

	w := do(h, "GET", "/api/x/note/echo?k=v")
	if w.Code != http.StatusOK {
		t.Fatalf("动作调用应 200，实际 %d: %s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	if !containsAll(body, `"name":"note"`, `"k":"v"`) {
		t.Fatalf("结果不对: %s", body)
	}

	// 路径参数进 payload。
	w = do(h, "GET", "/api/x/note/items/42")
	if w.Code != http.StatusOK || !containsAll(w.Body.String(), `"id":"42"`) {
		t.Fatalf("路径参数: %d %s", w.Code, w.Body.String())
	}

	// 方法不匹配 405，未声明路径 404。
	if w := do(h, "POST", "/api/x/note/echo"); w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("方法不匹配应 405，实际 %d", w.Code)
	}
	if w := do(h, "GET", "/api/x/note/undeclared"); w.Code != http.StatusNotFound {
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
	if w := do(h, "POST", "/api/x/jobby/run"); w.Code != http.StatusNotFound {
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
	if w := do(h, "GET", "/api/x/note/echo"); w.Code != http.StatusOK {
		t.Fatalf("禁用前应 200，实际 %d", w.Code)
	}
	if !h.Stop("note") {
		t.Fatal("Stop 应成功")
	}
	if got := h.Registry().Get("note").State; got != registry.StateDisabled {
		t.Fatalf("状态 = %s，期望 disabled", got)
	}
	if w := do(h, "GET", "/api/x/note/echo"); w.Code != http.StatusNotFound {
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
	if w := do(h, "GET", "/api/x/bad/hi"); w.Code != http.StatusNotFound {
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
	if w := do(h2, "GET", "/api/x/good/echo"); w.Code != http.StatusOK {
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
	w := do(h, "GET", "/api/x/note/spin")
	elapsed := time.Since(start)
	if w.Code != http.StatusGatewayTimeout {
		t.Fatalf("死循环应 504，实际 %d: %s", w.Code, w.Body.String())
	}
	if elapsed > 3*time.Second {
		t.Fatalf("504 应在超时预算内返回，实际耗时 %s", elapsed)
	}
	// 中断后执行体仍可用（下一次合法调用不受影响）。
	w = do(h, "GET", "/api/x/note/echo?k=v")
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
	w := do(h, "GET", "/api/x/note/hi")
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
	w := do(h, "GET", "/api/x/sneaky/ping")
	if w.Code != http.StatusForbidden {
		t.Fatalf("未声明权限的静态插件动作应 403，实际 %d: %s", w.Code, w.Body.String())
	}
}

// 14.11 插件路由的错误与核心同为 {message, code?} 形状。
func TestPluginErrorShape(t *testing.T) {
	root := t.TempDir()
	h := loadEchoPlugin(t, root)
	w := do(h, "GET", "/api/x/ghost/hello") // 404 分支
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

// 14.1 的可测面：宿主对 default 插件做 entry 源码摘要的 verify↔build 一致性比对。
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
