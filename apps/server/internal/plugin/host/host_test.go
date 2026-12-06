package host_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
