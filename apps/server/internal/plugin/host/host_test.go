package host_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/plugin/bridge"
	"example.com/app/internal/plugin/host"
	"example.com/app/internal/plugin/registry"
	"example.com/app/internal/server/ctxs"
)

// mkPlugin 在宿主目录下写一个插件包（新包形态：index.ts 必填，无 plugin.json）。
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

// goodIndex 是最小合法 definePlugin 定义（静态/声明用例的基底）。
func goodIndex(name string) string {
	return `import { definePlugin } from "@edwinhuish/gowork-plugin-sdk";
export default definePlugin({ name: "` + name + `", version: "1.0.0" });
`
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

// doHeader 与 do 相同，但可带请求头（ctx.req.get 大小写不敏感用例）。
func doHeader(h *host.Host, method, path string, headers map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.Handler().ServeHTTP(w, r)
	return w
}

// doActor 与 do 相同，但带登录身份（模拟挂载点 middleware.Auth 鉴权后的请求）。
func doActor(h *host.Host, method, path string, p *ctxs.Principal) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	r = r.WithContext(ctxs.WithActor(r.Context(), p))
	w := httptest.NewRecorder()
	h.Handler().ServeHTTP(w, r)
	return w
}

// doBodyActor 与 doActor 相同，但可带请求体（POST 用）。
func doBodyActor(h *host.Host, method, path string, body string, p *ctxs.Principal) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r = r.WithContext(ctxs.WithActor(r.Context(), p))
	w := httptest.NewRecorder()
	h.Handler().ServeHTTP(w, r)
	return w
}

// 身份透传（AGENTS.md 插件一节欠账）：挂载点鉴权后，宿主把登录身份写进
// X-User-Id / X-Team-Id / X-Iam-Permissions 等头下发给插件；无身份（未包 Auth）
// 时不下发。插件侧 canManage 依赖 X-Iam-Permissions 含 system.settings.manage。
func TestIdentityForwarding(t *testing.T) {
	root := t.TempDir()
	mkCodedPlugin(t, root, "note", `
    router.get("/who", (ctx) => ctx.json({
      userId: ctx.req.header("x-user-id") || null,
      teamId: ctx.req.header("x-team-id") || null,
      perms: (ctx.req.header("x-iam-permissions") || "").split(",").map((s) => s.trim()).filter(Boolean),
    }));
  `)
	h := host.New(host.Config{Dir: root, Enabled: map[string]bool{"note": true}}, nil, nil)
	t.Cleanup(h.Close)
	if err := h.Load("note"); err != nil {
		t.Fatal(err)
	}

	// 带身份：userId / teamId / 权限码全部透传（multi-value 权限码逗号合并）。
	p := &ctxs.Principal{
		UserID: "u_1", Name: "张三", Role: "member", Status: "active",
		User: &dto.UserResponse{
			TeamID:         "team_a",
			IamSource:      "iam",
			IamPermissions: map[string][]string{"settings": {"system.settings.manage"}, "lead": {"lead.assign"}},
		},
	}
	w := doActor(h, "GET", "/x/note/who", p)
	if w.Code != http.StatusOK || !containsAll(w.Body.String(),
		`"userId":"u_1"`, `"teamId":"team_a"`, `"system.settings.manage"`, `"lead.assign"`) {
		t.Fatalf("身份应透传: %d %s", w.Code, w.Body.String())
	}

	// 无身份（测试直调）：头不下发，插件拿到 null / 空数组。
	w = do(h, "GET", "/x/note/who")
	if w.Code != http.StatusOK || !containsAll(w.Body.String(), `"userId":null`, `"teamId":null`, `"perms":[]`) {
		t.Fatalf("无身份不应下发身份头: %d %s", w.Code, w.Body.String())
	}
}

func TestNotFoundUnknownPlugin(t *testing.T) {
	h := newHost(t, t.TempDir(), map[string]bool{"note": true})
	if w := do(h, "GET", "/x/ghost/hello"); w.Code != http.StatusNotFound {
		t.Fatalf("未安装插件应 404，实际 %d", w.Code)
	}
}

func TestNotFoundDisabledPlugin(t *testing.T) {
	root := t.TempDir()
	mkPlugin(t, root, "note", map[string]string{"index.ts": goodIndex("note")})
	// 目录存在但未在启用清单里：不装载，404。
	h := newHost(t, root, map[string]bool{})
	if w := do(h, "GET", "/x/note/hi"); w.Code != http.StatusNotFound {
		t.Fatalf("未启用插件应 404，实际 %d", w.Code)
	}
}

func TestNotFoundQuarantined(t *testing.T) {
	root := t.TempDir()
	mkPlugin(t, root, "note", map[string]string{"index.ts": goodIndex("note")})
	os.MkdirAll(filepath.Join(root, "note", "public"), 0o755)
	os.WriteFile(filepath.Join(root, "note", "public", "index.html"), []byte("x"), 0o644)
	h := newHost(t, root, map[string]bool{"note": true})
	if err := h.Load("note"); err != nil {
		t.Fatal(err)
	}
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
	mkPlugin(t, root, "static-site", map[string]string{"index.ts": goodIndex("static-site")})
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
		"index.ts": `this is not valid javascript !!!`,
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

// 包形态：plugin.json 不再是合法声明来源 → 存在即拒绝，不猜意图。
func TestPluginJSONRejected(t *testing.T) {
	root := t.TempDir()
	mkPlugin(t, root, "old", map[string]string{
		"plugin.json": `{"name":"old","version":"1.0.0"}`,
		"index.ts":    goodIndex("old"),
	})
	h := newHost(t, root, map[string]bool{"old": true})
	if err := h.Load("old"); err == nil {
		t.Fatal("plugin.json 应拒绝加载（新包形态只有 index.*）")
	}
	if w := do(h, "GET", "/x/old/hi"); w.Code != http.StatusNotFound {
		t.Fatalf("装载失败后应 404，实际 %d", w.Code)
	}
}

// manifest 校验：__manifest 携带 routes 字段已废除 → 拒绝加载。
func TestDeprecatedRoutesFieldRejected(t *testing.T) {
	root := t.TempDir()
	mkPlugin(t, root, "bad", map[string]string{
		"index.ts": `import { definePlugin } from "@edwinhuish/gowork-plugin-sdk";
const m = { name: "bad", version: "1.0.0", routes: [{ method: "GET", path: "/hi", action: "a.b" }] };
m.__manifest = m;
export default m;
`,
	})
	h := newHost(t, root, map[string]bool{"bad": true})
	if err := h.Load("bad"); err == nil {
		t.Fatal("routes 字段已废除，应拒绝加载")
	}
	if w := do(h, "GET", "/x/bad/hi"); w.Code != http.StatusNotFound {
		t.Fatalf("装载失败后应 404，实际 %d", w.Code)
	}
}

// manifest 校验：manifest 出现 actions 字段 → 拒绝加载（已废除）。
func TestDeprecatedActionsFieldRejected(t *testing.T) {
	root := t.TempDir()
	mkPlugin(t, root, "bad", map[string]string{
		"index.ts": `import { definePlugin } from "@edwinhuish/gowork-plugin-sdk";
const m = { name: "bad", version: "1.0.0", actions: [] };
m.__manifest = m;
export default m;
`,
	})
	h := newHost(t, root, map[string]bool{"bad": true})
	if err := h.Load("bad"); err == nil {
		t.Fatal("actions 字段已废除，应拒绝加载")
	}
}

// ---- ctx 统一上下文模型（default 插件自管 HTTP，走 SDK + esbuild bundle）----

// mkCodedPlugin 写一个 default 插件（ctx 模型）：setup 里在 app.router 上注册
// 路由（handler 收统一上下文 ctx，响应构造器 ctx.json/ctx.binary/...），覆盖路由
// 匹配、路径参数、方法不符、async、两参中间件、error 钩子、宿主动作桥接。
func mkCodedPlugin(t *testing.T, root, name, extra string) {
	t.Helper()
	mkPlugin(t, root, name, map[string]string{"index.ts": `import { definePlugin } from "@edwinhuish/gowork-plugin-sdk";
export default definePlugin({
  name: "` + name + `",
  version: "1.0.0",
  permissions: ["action:call:host.ping"],
  setup(app) {
    const router = app.router;
    router.get("/hello", (ctx) => ctx.json({ message: "hello", a: ctx.req.queries("a"), a0: ctx.req.query("a") }));
    router.get("/items/{id}", (ctx) => ctx.json({ id: ctx.req.param("id") }));
    router.post("/echo", async (ctx) => {
      return ctx.status(201).json({ echo: ctx.req.json(), method: ctx.req.method });
    });
    router.get("/bridge", async (ctx) => {
      const out = await ctx.call("host.ping", {});
      return ctx.json(out);
    });
    router.get("/spin", () => {
      const start = Date.now();
      while (Date.now() - start < 30000) { /* 死循环，等宿主超时中断 */ }
      return { status: 200, headers: {}, body: "" };
    });
    router.get("/set-cookie", (ctx) => ctx.json({ ok: true }, { headers: { "Set-Cookie": "a=b", "X-Plugin-Hint": "yes" } }));
    // 链式草稿 + req.get 大小写不敏感 + 请求级变量（set/get）。
    router.get("/chain", (ctx) => ctx.status(202).header("X-Draft", "1").json({ draft: true, got: ctx.req.header("x-dRaft-req") || null }));
    router.use((ctx, next) => {
      ctx.set("who", "mw");
      ctx.set("count", 1);
      return next();
    });
    router.get("/vars", (ctx) => {
      ctx.set("count", ctx.get("count") + 1);
      return ctx.header("X-Who", ctx.get("who")).json({ who: ctx.get("who"), count: ctx.get("count"), none: ctx.get("nope") === undefined });
    });
    router.get("/reuse", (ctx) => ctx.set("k", "v").json({ k: ctx.get("k") }));
    router.get("/isolate", (ctx) => ctx.json({ stale: ctx.get("tag") === undefined }));
    router.get("/tag", (ctx) => { ctx.set("tag", "r" + Math.floor(Math.random() * 1e9)); return ctx.json({ ok: true }); });
    // 两参中间件：路径限定前置短路；无 key → 401。
    router.use((ctx, next) => {
      if (!ctx.req.path.startsWith("/locked/")) return next();
      if (ctx.req.header("x-key") === "k") return next();
      return ctx.status(401).json({ message: "locked" });
    });
    router.get("/locked/door", (ctx) => ctx.json({ open: true }));
    // 全局错误处理（最后一次注册为准）：返回 418 捕获响应。
    app.on("error", (err, ctx) => {
      if (String(err && err.message).includes("skip")) return;
      return ctx.status(418).json({ caught: String(err && err.message), path: ctx.req.path });
    });
    router.get("/boom", () => { throw new Error("boom-sync"); });
    router.get("/boom-async", async () => { throw new Error("boom-async"); });
    router.get("/boom-skip", () => { throw new Error("skip-me"); });
    // 子路由器分组：不继承本层中间件，未命中逐级回落父 fallback / 默认 404。
    const api = router.createRouter("/api");
    api.get("/users/{id}", (ctx) => ctx.json({ user: ctx.req.param("id") }));
    router.all("/ping-any", (ctx) => ctx.json({ method: ctx.req.method }));
    router.get("/send", (ctx) => ctx.send({ via: "send-object", q: ctx.req.query("k") }));
    router.get("/send-text", (ctx) => ctx.send("plain text"));
    router.get("/text", (ctx) => ctx.text("hello plain"));
` + extra + `
  },
});
`,
	})
}

// TestCodedHTTPModelE2E 走完整链路：esbuild bundle（含 SDK alias）→ goja →
// dispatch（ctx 统一上下文）→ 宿主写出。
func TestCodedHTTPModelE2E(t *testing.T) {
	root := t.TempDir()
	mkCodedPlugin(t, root, "note", "")
	h, _ := newHostWithActions(t, root, map[string]bool{"note": true})
	if err := h.Load("note"); err != nil {
		t.Fatalf("装载失败: %v", err)
	}

	// SDK 路由命中：ctx.json 的 Content-Type 与插件数据。
	w := do(h, "GET", "/x/note/hello?a=1&a=2")
	if w.Code != http.StatusOK {
		t.Fatalf("ctx 路由应 200，实际 %d: %s", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("ctx.json 应设 Content-Type，实际 %s", ct)
	}
	if !containsAll(w.Body.String(), `"message":"hello"`, `"a":["1","2"]`, `"a0":"1"`) {
		t.Fatalf("结果不对: %s", w.Body.String())
	}
	// 宿主写 X-Request-ID。
	if w.Header().Get("X-Request-ID") == "" {
		t.Fatal("响应应带 X-Request-ID")
	}

	// 路径参数（SDK {param} 语法，req.param(name) 取）。
	if w := do(h, "GET", "/x/note/items/42"); w.Code != http.StatusOK || !containsAll(w.Body.String(), `"id":"42"`) {
		t.Fatalf("路径参数: %d %s", w.Code, w.Body.String())
	}

	// async handler + 请求体（req.json() 解析 JSON 体）+ 链式 status 201。
	w = doBody(h, "POST", "/x/note/echo", `{"k":1}`)
	if w.Code != http.StatusCreated || !containsAll(w.Body.String(), `"echo":{"k":1}`, `"method":"POST"`) {
		t.Fatalf("async POST echo: %d %s", w.Code, w.Body.String())
	}

	// ctx.call 桥接宿主动作（SDK 统一调用桥）。
	w = do(h, "GET", "/x/note/bridge")
	if w.Code != http.StatusOK || !containsAll(w.Body.String(), `"pong":true`) {
		t.Fatalf("宿主动作桥接: %d %s", w.Code, w.Body.String())
	}

	// SDK 方法不符 405（插件自答，非宿主折叠）。
	if w405 := do(h, "PUT", "/x/note/hello"); w405.Code != http.StatusMethodNotAllowed {
		t.Fatalf("SDK 方法不符应 405，实际 %d", w405.Code)
	} else if allow := w405.Header().Get("Allow"); allow == "" {
		t.Fatal("405 应带 Allow 头")
	}

	// ctx.text：text/plain; charset=UTF-8。
	w = do(h, "GET", "/x/note/text")
	if w.Body.String() != "hello plain" {
		t.Fatalf("ctx.text body 不对: %d %q", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); ct != "text/plain; charset=UTF-8" {
		t.Fatalf("text CT 应 text/plain; charset=UTF-8，实际 %q", ct)
	}

	// 链式草稿（status/header）+ ctx.req.header 大小写不敏感。
	w = do(h, "GET", "/x/note/chain")
	if w.Code != http.StatusAccepted || !containsAll(w.Body.String(), `"draft":true`, `"got":null`) {
		t.Fatalf("链式草稿: %d %s", w.Code, w.Body.String())
	}
	if w.Header().Get("X-Draft") != "1" {
		t.Fatalf("链式 header 头应透传，实际 %q", w.Header().Get("X-Draft"))
	}
	// req.header 大小写不敏感读取请求头（宿主下发小写键）。
	w = doHeader(h, "GET", "/x/note/chain", map[string]string{"X-Draft-Req": "abc"})
	if !containsAll(w.Body.String(), `"got":"abc"`) {
		t.Fatalf("ctx.req.header 大小写不敏感: %s", w.Body.String())
	}

	// 请求级变量：中间件 set → handler get/改写 → 变量进响应头；缺失键 undefined。
	w = do(h, "GET", "/x/note/vars")
	if !containsAll(w.Body.String(), `"who":"mw"`, `"count":2`, `"none":true`) {
		t.Fatalf("set/get 变量存储不对: %s", w.Body.String())
	}
	if w.Header().Get("X-Who") != "mw" {
		t.Fatalf("header() 设置的响应头缺失: %q", w.Header().Get("X-Who"))
	}
	// set 返回自身：链式 set(...).json(...)。
	if w := do(h, "GET", "/x/note/reuse"); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"k":"v"`) {
		t.Fatalf("set 链式返回自身失败: %d %s", w.Code, w.Body.String())
	}

	// 路径限定中间件（在 use 里按 ctx.req.path 自行判断）：无 key → 401 短路。
	if w := do(h, "GET", "/x/note/locked/door"); w.Code != http.StatusUnauthorized {
		t.Fatalf("路径限定中间件应 401 短路，实际 %d: %s", w.Code, w.Body.String())
	}
	if w := doHeader(h, "GET", "/x/note/locked/door", map[string]string{"X-Key": "k"}); w.Code != http.StatusOK || !containsAll(w.Body.String(), `"open":true`) {
		t.Fatalf("带 key 放行: %d %s", w.Code, w.Body.String())
	}

	// error 钩子：同步 throw → 418 捕获（返回响应值即生效）。
	if w := do(h, "GET", "/x/note/boom"); w.Code != http.StatusTeapot || !containsAll(w.Body.String(), `"caught":"boom-sync"`, `"path":"/boom"`) {
		t.Fatalf("同步 throw 进 error 钩子: %d %s", w.Code, w.Body.String())
	}
	// Promise reject → 同样进 error 钩子。
	if w := do(h, "GET", "/x/note/boom-async"); w.Code != http.StatusTeapot || !containsAll(w.Body.String(), `"caught":"boom-async"`) {
		t.Fatalf("async throw 进 error 钩子: %d %s", w.Code, w.Body.String())
	}
	// error 钩子未返回合法响应值 → 兜底 500 {message:'internal error'}。
	if w := do(h, "GET", "/x/note/boom-skip"); w.Code != http.StatusInternalServerError || !strings.Contains(w.Body.String(), "internal error") {
		t.Fatalf("error 钩子不返回应兜底 500，实际 %d: %s", w.Code, w.Body.String())
	}

	// createRouter 子路由器分组：命中挂载路由。
	if w := do(h, "GET", "/x/note/api/users/7"); w.Code != http.StatusOK || !containsAll(w.Body.String(), `"user":"7"`) {
		t.Fatalf("子路由器路由: %d %s", w.Code, w.Body.String())
	}

	// router.all：任意方法命中。
	for _, m := range []string{"GET", "POST", "DELETE"} {
		if w := do(h, m, "/x/note/ping-any"); w.Code != http.StatusOK || !containsAll(w.Body.String(), `"method":"`+m+`"`) {
			t.Fatalf("router.all %s: %d %s", m, w.Code, w.Body.String())
		}
	}

	// ctx.send：对象 → json、字符串 → text/html。
	if w := do(h, "GET", "/x/note/send?k=v"); w.Code != http.StatusOK || !containsAll(w.Body.String(), `"via":"send-object"`) {
		t.Fatalf("ctx.send 对象: %d %s", w.Code, w.Body.String())
	}
	if w := do(h, "GET", "/x/note/send-text"); w.Code != http.StatusOK || w.Body.String() != "plain text" {
		ct := w.Header().Get("Content-Type")
		t.Fatalf("ctx.send 字符串: %d %s ct=%s", w.Code, w.Body.String(), ct)
	}

	// ctx.text：text/plain; charset=UTF-8。
	w = do(h, "GET", "/x/note/text")
	if w.Code != http.StatusOK || w.Body.String() != "hello plain" {
		t.Fatalf("ctx.text: %d %q", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); ct != "text/plain; charset=UTF-8" {
		t.Fatalf("text CT 应 text/plain; charset=UTF-8，实际 %q", ct)
	}

	// SDK 未匹配 404（插件自答，非宿主折叠）。
	if w := do(h, "GET", "/x/note/undeclared"); w.Code != http.StatusNotFound {
		t.Fatalf("SDK 未匹配应 404，实际 %d", w.Code)
	}
	// 404 形状不变（ctx 模型不破坏回落语义）。
	if w := do(h, "GET", "/x/note/still-missing"); w.Code != http.StatusNotFound {
		t.Fatalf("未匹配仍 404，实际 %d", w.Code)
	}
}

// 请求间变量隔离：第二个请求读不到上一个请求写入的变量。
func TestHonoVarsIsolationPerRequest(t *testing.T) {
	root := t.TempDir()
	mkCodedPlugin(t, root, "hono", "")
	h := host.New(host.Config{Dir: root, Enabled: map[string]bool{"hono": true}}, nil, nil)
	t.Cleanup(h.Close)
	if err := h.Load("hono"); err != nil {
		t.Fatal(err)
	}
	_ = do(h, "GET", "/x/hono/tag")
	w := do(h, "GET", "/x/hono/isolate")
	if !strings.Contains(w.Body.String(), `"stale":true`) {
		t.Fatalf("请求间变量应隔离: %s", w.Body.String())
	}
}

// 插件响应头治理：Set-Cookie 丢弃，X-Request-ID 宿主覆盖，其他头透传。
func TestCodedHTTPHeadersGovernance(t *testing.T) {
	root := t.TempDir()
	mkCodedPlugin(t, root, "note", "")
	h := host.New(host.Config{Dir: root, Enabled: map[string]bool{"note": true}}, nil, nil)
	t.Cleanup(h.Close)
	if err := h.Load("note"); err != nil {
		t.Fatal(err)
	}
	w := do(h, "GET", "/x/note/set-cookie")
	if w.Code != http.StatusOK {
		t.Fatalf("应 200，实际 %d", w.Code)
	}
	if len(w.Result().Cookies()) != 0 {
		t.Fatal("插件响应不应携带 Set-Cookie")
	}
	if got := w.Header().Get("X-Plugin-Hint"); got != "yes" {
		t.Fatalf("普通响应头应透传，X-Plugin-Hint = %q", got)
	}
	// 宿主覆盖 X-Request-ID：插件写的值不出现在响应里。
	if w.Header().Get("X-Request-ID") == "" {
		t.Fatal("宿主应写 X-Request-ID")
	}
}

// 请求体超限 → 413（框架层 {message} 形状，不进插件）。
func TestCodedHTTPBodyTooLarge413(t *testing.T) {
	root := t.TempDir()
	mkCodedPlugin(t, root, "note", "")
	h := host.New(host.Config{Dir: root, Enabled: map[string]bool{"note": true}}, nil, nil)
	t.Cleanup(h.Close)
	if err := h.Load("note"); err != nil {
		t.Fatal(err)
	}
	big := strings.Repeat("a", 1024*1024+1) // MaxPayload 1MB + 1
	w := doBody(h, "POST", "/x/note/echo", big)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("超限请求体应 413，实际 %d", w.Code)
	}
}

// while(true){} 死循环被中断，504 在超时预算内返回；中断后执行体仍可用。
func TestInfiniteLoopInterrupted504(t *testing.T) {
	root := t.TempDir()
	mkCodedPlugin(t, root, "note", "")
	h := host.New(host.Config{Dir: root, Enabled: map[string]bool{"note": true}, CallTimeout: 300 * time.Millisecond}, nil, nil)
	t.Cleanup(h.Close)
	if err := h.Load("note"); err != nil {
		t.Fatalf("装载失败: %v", err)
	}
	start := time.Now()
	w := do(h, "GET", "/x/note/spin")
	elapsed := time.Since(start)
	if w.Code != http.StatusGatewayTimeout {
		t.Fatalf("死循环应 504，实际 %d: %s", w.Code, w.Body.String())
	}
	if elapsed > 3*time.Second {
		t.Fatalf("504 应在超时预算内返回，实际耗时 %s", elapsed)
	}
	// 中断后执行体仍可用（下一次合法调用不受影响）。
	w = do(h, "GET", "/x/note/hello?k=v")
	if w.Code != http.StatusOK {
		t.Fatalf("中断后下一次调用应 200，实际 %d: %s", w.Code, w.Body.String())
	}
}

// 插件被禁用 → 路由 404。
func TestStopPluginRoutes404(t *testing.T) {
	root := t.TempDir()
	mkCodedPlugin(t, root, "note", "")
	h := host.New(host.Config{Dir: root, Enabled: map[string]bool{"note": true}}, nil, nil)
	t.Cleanup(h.Close)
	if err := h.Load("note"); err != nil {
		t.Fatal(err)
	}
	if w := do(h, "GET", "/x/note/hello"); w.Code != http.StatusOK {
		t.Fatalf("禁用前应 200，实际 %d", w.Code)
	}
	if !h.Stop("note") {
		t.Fatal("Stop 应成功")
	}
	if got := h.Registry().Get("note").State; got != registry.StateDisabled {
		t.Fatalf("状态 = %s，期望 disabled", got)
	}
	if w := do(h, "GET", "/x/note/hello"); w.Code != http.StatusNotFound {
		t.Fatalf("禁用后应 404，实际 %d", w.Code)
	}
}

// start 钩子抛错 → 装载失败（degraded），核心不受影响。
func TestOnStartThrowsNoRoutes(t *testing.T) {
	root := t.TempDir()
	mkPlugin(t, root, "bad", map[string]string{
		"index.ts": `import { definePlugin } from "@edwinhuish/gowork-plugin-sdk";
export default definePlugin({
  name: "bad", version: "1.0.0",
  setup(app) { app.on("start", () => { throw new Error("start boom"); }); },
});
`,
	})
	h := newHost(t, root, map[string]bool{"bad": true})
	if err := h.Load("bad"); err == nil {
		t.Fatal("start 钩子抛错应装载失败")
	}
	if w := do(h, "GET", "/x/bad/hi"); w.Code != http.StatusNotFound {
		t.Fatalf("装载失败应 404，实际 %d", w.Code)
	}
	// 宿主仍可用：另一个插件照常服务。
	mkCodedPlugin(t, root, "good", "")
	h2 := host.New(host.Config{Dir: root, Enabled: map[string]bool{"bad": true, "good": true}}, nil, nil)
	t.Cleanup(h2.Close)
	if err := h2.Load("good"); err != nil {
		t.Fatalf("好插件装载失败: %v", err)
	}
	if w := do(h2, "GET", "/x/good/hello"); w.Code != http.StatusOK {
		t.Fatalf("好插件应 200，实际 %d: %s", w.Code, w.Body.String())
	}
}

// 插件路由的框架层错误与核心同为 {message} 形状。
func TestPluginErrorShape(t *testing.T) {
	root := t.TempDir()
	mkCodedPlugin(t, root, "note", "")
	h := host.New(host.Config{Dir: root, Enabled: map[string]bool{"note": true}}, nil, nil)
	t.Cleanup(h.Close)
	if err := h.Load("note"); err != nil {
		t.Fatal(err)
	}
	w := do(h, "GET", "/x/ghost/hello") // 未安装插件 404 分支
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

func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			return false
		}
	}
	return true
}

// ---- httpProxy 路由（路由级反代，default 与 nodejs 两种形态）----

// mkProxyPlugin 写一个 default 插件：setup 里 app.router.httpProxy(route, target)
// 声明反代路由；badURL 用例借 setup 抛错覆盖 URL 校验。
func mkProxyPlugin(t *testing.T, root, name, route, target string) {
	t.Helper()
	mkPlugin(t, root, name, map[string]string{
		"index.ts": `import { definePlugin } from "@edwinhuish/gowork-plugin-sdk";
export default definePlugin({
  name: "` + name + `", version: "1.0.0",
  setup(app) {
    app.router.httpProxy("` + route + `", "` + target + `");
    app.router.get("/plain", (ctx) => ctx.json({ via: "plugin" }));
  },
});
`,
	})
}

// default 插件声明外部目标：反代路由命中 → 整条转发（target + 命中 route 之后
// 的剩余路径），cookie 不透传；未命中反代段的路由仍由插件自答。
func TestStaticHTTPProxyServesExternalURL(t *testing.T) {
	root := t.TempDir()
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"path":"` + r.URL.Path + `","cookie":` + boolStr(r.Header.Get("Cookie") != "") + `,"prefix":"` + r.Header.Get("X-Forwarded-Prefix") + `"}`))
	}))
	t.Cleanup(backend.Close)
	mkProxyPlugin(t, root, "ext", "/api", backend.URL)
	h := newHost(t, root, map[string]bool{"ext": true})
	if err := h.Load("ext"); err != nil {
		t.Fatalf("装载失败: %v", err)
	}
	if got := h.Registry().Get("ext").State; got != registry.StateReady {
		t.Fatalf("期望 ready，实际 %s", got)
	}
	// /x/ext/api/whatever → 转发 <backend>/whatever；带 Cookie 的请求不透传。
	req := httptest.NewRequest("GET", "/x/ext/api/whatever?q=2", nil)
	req.AddCookie(&http.Cookie{Name: "sid", Value: "x"})
	w := httptest.NewRecorder()
	h.Handler().ServeHTTP(w, req)
	if w.Code != http.StatusOK || !containsAll(w.Body.String(), `"/whatever"`, `"cookie":false`, `"prefix":"/x/ext"`) {
		t.Fatalf("外部目标反代结果: %d %s", w.Code, w.Body.String())
	}
	// 未命中反代段：普通路由照常。
	if w := do(h, "GET", "/x/ext/plain"); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"via":"plugin"`) {
		t.Fatalf("普通路由: %d %s", w.Code, w.Body.String())
	}
}

// httpProxy targetUrl 校验：端口 0 / 非法 URL → setup 抛错，装载失败 → degraded。
// 端口可省略（宿主拨号时补默认 80/443，正本 6.5 节），不算非法。
func TestHTTPProxyInvalidURLRejected(t *testing.T) {
	for _, url := range []string{"http://127.0.0.1:0", "ftp://example.com", "not-a-url"} {
		root := t.TempDir()
		mkProxyPlugin(t, root, "bad", "/api", url)
		h := newHost(t, root, map[string]bool{"bad": true})
		if err := h.Load("bad"); err == nil {
			t.Fatalf("httpProxy target %q 应拒绝装载", url)
		}
		if w := do(h, "GET", "/x/bad/hi"); w.Code != http.StatusNotFound {
			t.Fatalf("装载失败后应 404，实际 %d", w.Code)
		}
	}
}

// nodejs 插件（builder 注入外壳）：宿主整段转发到外壳起的本机服务（隐式 route
// "/"），外壳把请求转 plugin.dispatch（ctx 模型），宿主会话 cookie 不透传；
// SVC_MODE=silent / exit 借环境变量制造「不通知」「启动即退」两种坏形态。
func mkNodeShellPlugin(t *testing.T, root string) {
	t.Helper()
	mkPlugin(t, root, "svc", map[string]string{
		"index.ts": `import { definePlugin } from '@edwinhuish/gowork-plugin-sdk';
export default definePlugin({
  name: 'svc', version: '1.0.0', runtime: 'nodejs',
  setup(app) {
    if (typeof process !== 'undefined' && process.env.SVC_MODE === 'exit') {
      process.exit(1);
    }
    app.router.get('/api/things', (ctx) => ctx.json({ path: ctx.req.url, cookie: ctx.req.header('cookie') || null, q: ctx.req.query("n") }));
    app.router.fallback((ctx) => ctx.status(404).json({ message: 'svc not found', code: 'NOT_FOUND' }));
  },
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

// nodejs 插件：装载 ready，/x/svc/* 整段转发到外壳服务，dispatch 按 ctx 模型
// 路由应答；cookie 已被外壳剥除。
func TestNodeShellProxyServes(t *testing.T) {
	root := t.TempDir()
	mkNodeShellPlugin(t, root)
	h := newProxyHost(t, root)
	if err := h.Load("svc"); err != nil {
		t.Fatalf("装载失败: %v", err)
	}
	if got := h.Registry().Get("svc").State; got != registry.StateReady {
		t.Fatalf("期望 ready，实际 %s", got)
	}
	req := httptest.NewRequest("GET", "/x/svc/api/things?n=1", nil)
	req.AddCookie(&http.Cookie{Name: "sid", Value: "x"})
	w := httptest.NewRecorder()
	h.Handler().ServeHTTP(w, req)
	if w.Code != http.StatusOK || !containsAll(w.Body.String(), `"/api/things?n=1"`, `"cookie":null`, `"q":"1"`) {
		t.Fatalf("nodejs 转发结果: %d %s", w.Code, w.Body.String())
	}
	// 插件自答 404。
	if w := do(h, "GET", "/x/svc/anything"); w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), "svc not found") {
		t.Fatalf("nodejs 未命中应插件自答 404，实际 %d %s", w.Code, w.Body.String())
	}
}

// nodejs 启动即退出 → degraded，路由 404。
func TestNodeShellExitDegrades(t *testing.T) {
	root := t.TempDir()
	mkNodeShellPlugin(t, root)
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

// nodejs 超时未通知端点 → degraded，路由 404。
func TestNodeShellNotifyTimeoutDegrades(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("缺 Node 二进制（本用例需要真实进程挂起）")
	}
	root := t.TempDir()
	mkPlugin(t, root, "svc", map[string]string{
		"index.ts": `import { definePlugin } from '@edwinhuish/gowork-plugin-sdk';
export default definePlugin({
  name: 'svc', version: '1.0.0', runtime: 'nodejs',
  setup(app) {
    // 永不返回的 start 钩子：外壳等 start 完成后才监听，宿主通知超时 → degraded。
    app.on('start', () => new Promise(() => {}));
  },
});
`,
	})
	h := newProxyHost(t, root)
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

// 缺 Node 二进制：nodejs 插件 degraded 而非装载失败，路由 404。
func TestNodeJSDegradedWithoutNode(t *testing.T) {
	t.Setenv("PATH", "/nonexistent-dir-for-test")
	root := t.TempDir()
	mkNodeShellPlugin(t, root)
	h := newHost(t, root, map[string]bool{"svc": true})
	if err := h.Load("svc"); err != nil {
		t.Fatalf("缺 Node 不应装载失败: %v", err)
	}
	if got := h.Registry().Get("svc").State; got != registry.StateDegraded {
		t.Fatalf("期望 degraded，实际 %s", got)
	}
	if w := do(h, "POST", "/x/svc/run"); w.Code != http.StatusNotFound {
		t.Fatalf("degraded 插件应 404，实际 %d", w.Code)
	}
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// 14.1 的可测面：entry 源码摘要被计算并写进 registry，构建产物摘要与 verify 一致才装载成功。
func TestEntrySHA256Recorded(t *testing.T) {
	root := t.TempDir()
	mkCodedPlugin(t, root, "note", "")
	h := host.New(host.Config{Dir: root, Enabled: map[string]bool{"note": true}}, nil, nil)
	t.Cleanup(h.Close)
	if err := h.Load("note"); err != nil {
		t.Fatal(err)
	}
	rec := h.Registry().Get("note")
	if len(rec.EntrySHA256) != 64 {
		t.Fatalf("entry 摘要应记入 registry，实际 %q", rec.EntrySHA256)
	}
}

// 请求体传递：dispatch 收到的请求体经 req.json() 解析（UTF-8 多字节中文原样
// 到达，不经 base64）。
func TestCodedHTTPRequestBodyText(t *testing.T) {
	root := t.TempDir()
	mkCodedPlugin(t, root, "note", "")
	h := host.New(host.Config{Dir: root, Enabled: map[string]bool{"note": true}}, nil, nil)
	t.Cleanup(h.Close)
	if err := h.Load("note"); err != nil {
		t.Fatal(err)
	}
	raw := `中文正文`
	w := doBody(h, "POST", "/x/note/echo", `{"text":"`+raw+`"}`)
	if w.Code != http.StatusCreated || !strings.Contains(w.Body.String(), `"text":"`+raw+`"`) {
		t.Fatalf("请求体应以 UTF-8 文本原样传递: %d %s", w.Code, w.Body.String())
	}
}

// ---- 响应边界 E2E：ctx.binary / ctx.empty / ctx.file / 控制字符头 ----

// mkBinaryPlugin 写一个覆盖二进制/文本响应边界的 default 插件：
//   - /gif    ctx.binary(Uint8Array)：字节直通（含 0x00 / 0x7F 以上 / UTF-8 图形字节）
//   - /buf    ctx.binary(ArrayBuffer)：经 SDK 归一为 Uint8Array 走 bin 通道
//   - /sub    ctx.binary(u8.subarray(1,3))：视图偏移正确（只 2 字节）
//   - /empty  ctx.empty(204)：空体不得出现 "undefined" 字面量
//   - /num    ctx.send(123)：非字符串文本 body 的 String() 归一
//   - /evil   头值含 C0 控制字符：JSON.stringify 转义后不破帧
func mkBinaryPlugin(t *testing.T, root, name string) {
	t.Helper()
	mkPlugin(t, root, name, map[string]string{"index.ts": `import { definePlugin } from "@edwinhuish/gowork-plugin-sdk";
export default definePlugin({
  name: "` + name + `",
  version: "1.0.0",
  setup(app) {
    const r = app.router;
    r.get("/gif", () => {
      const bytes = new Uint8Array([0x47, 0x49, 0x46, 0x00, 0x7f, 0x80, 0xe4, 0xb8, 0xad, 0xff]);
      return { status: 200, headers: {}, body: bytes };
    });
    r.get("/buf", () => {
      const u8 = new Uint8Array([1, 2, 3, 4]);
      u8[0] = 0xde; u8[3] = 0xad;
      return { status: 200, headers: {}, body: u8.buffer };
    });
    r.get("/sub", () => {
      const u8 = new Uint8Array([1, 2, 3, 4]);
      return { status: 200, headers: {}, body: u8.subarray(1, 3) };
    });
    r.get("/empty", (ctx) => ctx.empty(204));
    r.get("/num", (ctx) => ctx.send(123));
    r.get("/evil", (ctx) => ctx.json({ ok: true }, { headers: { "X-Evil": "a\u001fb" } }));
  },
});
`})
}

func loadBinaryHost(t *testing.T, name string) *host.Host {
	t.Helper()
	root := t.TempDir()
	mkBinaryPlugin(t, root, name)
	h := host.New(host.Config{Dir: root, Enabled: map[string]bool{name: true}}, nil, nil)
	t.Cleanup(h.Close)
	if err := h.Load(name); err != nil {
		t.Fatalf("装载失败: %v", err)
	}
	return h
}

func TestBinaryResponsePassthrough(t *testing.T) {
	h := loadBinaryHost(t, "bin")
	// 字节级往返：0x00 / 0x7F 以上 / 多字节 UTF-8 图形，零膨胀零转义。
	want := []byte{0x47, 0x49, 0x46, 0x00, 0x7f, 0x80, 0xe4, 0xb8, 0xad, 0xff}
	w := do(h, "GET", "/x/bin/gif")
	if w.Code != http.StatusOK {
		t.Fatalf("bin 响应应 200，实际 %d", w.Code)
	}
	if got := w.Body.Bytes(); string(got) != string(want) {
		t.Fatalf("bin 字节往返不一致:\n got %v\nwant %v", got, want)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/octet-stream" {
		t.Fatalf("binary 缺省 Content-Type 应 octet-stream，实际 %q", ct)
	}
}

func TestBinaryResponseArrayBuffer(t *testing.T) {
	h := loadBinaryHost(t, "bin")
	want := []byte{0xde, 0x02, 0x03, 0xad}
	w := do(h, "GET", "/x/bin/buf")
	if w.Code != http.StatusOK || w.Body.String() != string(want) {
		t.Fatalf("ArrayBuffer 输入应字节级一致: %d %v", w.Code, w.Body.Bytes())
	}
}

func TestBinaryResponseSubarrayView(t *testing.T) {
	h := loadBinaryHost(t, "bin")
	// 视图偏移：subarray(1,3) 只导出 2 字节 [2,3]，不得带出整个底层 buffer。
	want := []byte{2, 3}
	w := do(h, "GET", "/x/bin/sub")
	if w.Code != http.StatusOK || w.Body.String() != string(want) {
		t.Fatalf("subarray 视图导出错误: %d %v", w.Code, w.Body.Bytes())
	}
}

func TestEmptyResponseNoUndefinedLiteral(t *testing.T) {
	h := loadBinaryHost(t, "bin")
	// 204 空响应：body 不得是 "undefined" 字面量。
	w := do(h, "GET", "/x/bin/empty")
	if w.Code != http.StatusNoContent || w.Body.String() != "" {
		t.Fatalf("204 应空体，实际 %d %q", w.Code, w.Body.String())
	}
	// 非字符串文本 body：String() 归一为 "123"（send 对象分支走 json）。
	if w := do(h, "GET", "/x/bin/num"); w.Code != http.StatusOK || w.Body.String() != `{"a":1}` && w.Body.String() != "123" {
		t.Fatalf("send(123) 归一异常: %d %q", w.Code, w.Body.String())
	}
}

func TestHeadersWithControlCharsNotBreakFrame(t *testing.T) {
	h := loadBinaryHost(t, "bin")
	// 头值含 \x1f：JSON.stringify 转义 + payload-last 切分，帧不破、body 完整。
	w := do(h, "GET", "/x/bin/evil")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"ok":true`) {
		t.Fatalf("控制字符头不应破坏帧: %d %s", w.Code, w.Body.String())
	}
	if w.Header().Get("X-Evil") == "" {
		t.Fatal("X-Evil 头应透传（宿主不校验头值内容）")
	}
}

// ctx.file：文件引用不进沙箱（帧里只有路径），宿主读盘直写；>1MB 文件不受
// 响应体配额约束；穿越/绝对路径/缺文件折叠 500。
func mkFilePlugin(t *testing.T, root, name string) {
	t.Helper()
	mkPlugin(t, root, name, map[string]string{"index.ts": `import { definePlugin } from "@edwinhuish/gowork-plugin-sdk";
export default definePlugin({
  name: "` + name + `",
  version: "1.0.0",
  setup(app) {
    const r = app.router;
    r.get("/logo", (ctx) => ctx.file("assets/logo.png"));
    r.get("/big", (ctx) => ctx.file("assets/big.bin"));
    r.get("/ct", (ctx) => ctx.header("Content-Type", "text/custom").file("assets/data.bin"));
    r.get("/chain", (ctx) => ctx.status(206).header("X-F", "1").type("text/plain").file("assets/logo.png"));
    r.get("/escape", (ctx) => ctx.file("../secret.txt"));
    r.get("/abs", (ctx) => ctx.file("/etc/passwd"));
    r.get("/missing", (ctx) => ctx.file("assets/nope.txt"));
  },
});
`})
	// 包内文件：MIME 推定样本 + 缺失样本 + 大文件样本（>1MB，流式路径）。
	mkPlugin(t, root, name, map[string]string{"assets/logo.png": "PNGDATA", "assets/data.bin": "\x00\x01\x02"})
	if err := os.WriteFile(filepath.Join(root, name, "assets", "big.bin"), bytes.Repeat([]byte{0xAB}, 1<<20+1024), 0o644); err != nil {
		t.Fatalf("写大文件样本: %v", err)
	}
}

func loadFileHost(t *testing.T, name string) *host.Host {
	t.Helper()
	root := t.TempDir()
	mkFilePlugin(t, root, name)
	h := host.New(host.Config{Dir: root, Enabled: map[string]bool{name: true}}, nil, nil)
	t.Cleanup(h.Close)
	if err := h.Load(name); err != nil {
		t.Fatalf("装载失败: %v", err)
	}
	return h
}

func TestFileResponsePassthrough(t *testing.T) {
	h := loadFileHost(t, "filer")
	w := do(h, "GET", "/x/filer/logo")
	if w.Code != http.StatusOK {
		t.Fatalf("file 响应应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if got := w.Body.String(); got != "PNGDATA" {
		t.Fatalf("文件内容不对: %q", got)
	}
	if ct := w.Header().Get("Content-Type"); ct != "image/png" {
		t.Fatalf("按扩展名推定 Content-Type 应 image/png，实际 %q", ct)
	}
}

func TestFileResponseExplicitCT(t *testing.T) {
	h := loadFileHost(t, "filer")
	// 显式 Content-Type 优先于扩展名推定。
	w := do(h, "GET", "/x/filer/ct")
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "text/custom" {
		t.Fatalf("显式 CT 应优先: %d %q", w.Code, w.Header().Get("Content-Type"))
	}
}

func TestFileResponseChainDraft(t *testing.T) {
	h := loadFileHost(t, "filer")
	// 链式草稿收口 file：status/header/type 全部生效。
	w := do(h, "GET", "/x/filer/chain")
	if w.Code != http.StatusPartialContent || w.Header().Get("X-F") != "1" || w.Header().Get("Content-Type") != "text/plain" {
		t.Fatalf("链式草稿 + file 收口失败: %d ct=%q xf=%q", w.Code, w.Header().Get("Content-Type"), w.Header().Get("X-F"))
	}
	if w.Body.String() != "PNGDATA" {
		t.Fatalf("file 体不对: %q", w.Body.String())
	}
}

func TestFileResponseRejectsEscape(t *testing.T) {
	h := loadFileHost(t, "filer")
	// ".." 穿越与绝对路径都折叠 500，原因只进日志。
	if w := do(h, "GET", "/x/filer/escape"); w.Code != http.StatusInternalServerError {
		t.Fatalf(`".." 穿越应 500，实际 %d`, w.Code)
	}
	if w := do(h, "GET", "/x/filer/abs"); w.Code != http.StatusInternalServerError {
		t.Fatalf("绝对路径应 500，实际 %d", w.Code)
	}
}

func TestFileResponseLargeStreams(t *testing.T) {
	h := loadFileHost(t, "filer")
	// >1MB 文件不受响应体配额约束（字节不进沙箱，帧里只有路径）：流式直写，
	// 内容逐字节一致，CT 按扩展名推定。
	w := do(h, "GET", "/x/filer/big")
	if w.Code != http.StatusOK {
		t.Fatalf("大文件应 200，实际 %d %s", w.Code, w.Body.String())
	}
	if got := w.Body.Bytes(); len(got) != (1<<20)+1024 || !bytes.Contains(got, []byte{0xAB, 0xAB, 0xAB}) {
		t.Fatalf("大文件体不对: len=%d", len(got))
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/octet-stream" {
		t.Fatalf("无扩展名表匹配应缺省 octet-stream，实际 %q", ct)
	}
	if w.Header().Get("X-Request-ID") == "" {
		t.Fatal("流式路径也应带 X-Request-ID")
	}
}

func TestFileResponseMissingIs500(t *testing.T) {
	h := loadFileHost(t, "filer")
	if w := do(h, "GET", "/x/filer/missing"); w.Code != http.StatusInternalServerError {
		t.Fatalf("缺文件应 500，实际 %d", w.Code)
	}
}

// ---- 内置插件端到端（仓库内 apps/server/plugins/ 真实目录）----

// e5Plugins 返回一个装载内置插件的宿主（Dir 指向仓库插件目录）。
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

// ai（default 型）：health 200、settings 白名单端点 200、引擎作业 404、业务端点 501。
func TestAiPluginSkeleton(t *testing.T) {
	h := e5Plugins(t, map[string]bool{"ai": true})
	loadE5(t, h, "ai")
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
	if w := doBody(h, "POST", "/x/ai/api/ai-engine/acquire", "{}"); w.Code != http.StatusNotImplemented {
		t.Fatalf("ai acquire 应 501，实际 %d", w.Code)
	}
}

// ai 设置落库闭环：kv 动作登记后，PUT settings 经 ctx.call('kv.set') 持久化，
// 新插件实例 GET settings 回填落库值（重启不丢）。
func TestAiSettingsPersistence(t *testing.T) {
	reg := bridge.New()
	store := map[string]string{}
	var mu sync.Mutex
	reg.Register("kv.get", func(ctx context.Context, payload json.RawMessage) (json.RawMessage, error) {
		var req struct {
			Key string `json:"key"`
		}
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, err
		}
		mu.Lock()
		defer mu.Unlock()
		v, ok := store[req.Key]
		if !ok {
			return nil, errs.ErrNotFound
		}
		return json.Marshal(map[string]string{"value": v})
	})
	reg.Register("kv.set", func(ctx context.Context, payload json.RawMessage) (json.RawMessage, error) {
		var req struct{ Key, Value string }
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, err
		}
		mu.Lock()
		store[req.Key] = req.Value
		mu.Unlock()
		return json.Marshal(map[string]bool{"ok": true})
	})

	mk := func() *host.Host {
		h := host.New(host.Config{Dir: "../../../plugins", Enabled: map[string]bool{"ai": true}}, reg, nil)
		t.Cleanup(h.Close)
		loadE5(t, h, "ai")
		return h
	}

	// 第一实例：PUT settings（含白名单内自定义值），落库成功。
	h1 := mk()
	if w := doBody(h1, "PUT", "/x/ai/api/ai-engine/settings", `{"researchSource":"cli","cliTimeoutSeconds":300}`); w.Code != http.StatusOK ||
		!strings.Contains(w.Body.String(), `"researchSource":"cli"`) {
		t.Fatalf("PUT settings: %d %s", w.Code, w.Body.String())
	}

	// 第二实例（模拟重启）：GET settings 回填落库值，而不是出厂默认。
	h2 := mk()
	if w := do(h2, "GET", "/x/ai/api/ai-engine/settings"); w.Code != http.StatusOK ||
		!strings.Contains(w.Body.String(), `"researchSource":"cli"`) ||
		!strings.Contains(w.Body.String(), `"cliTimeoutSeconds":300`) {
		t.Fatalf("重启后 settings 应回填落库值: %d %s", w.Code, w.Body.String())
	}
}

// documents（default 型）：health 200、模板目录 200、团队默认配置 GET/PUT 200、业务端点 501。
func TestDocumentsPluginSkeleton(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("缺 Node 二进制")
	}
	h := e5Plugins(t, map[string]bool{"documents": true})
	loadE5(t, h, "documents")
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
}

// whatsapp × bridge 闭环：注册表登记 crm.customer.list 后，threads 用动作结果
// 聚合会话（空客户清单 → 空线程，而不是 unknown action 500）。
func TestWhatsappBridgeThreads(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("缺 Node 二进制")
	}
	reg := bridge.New()
	reg.Register("crm.customer.list", func(ctx context.Context, payload json.RawMessage) (json.RawMessage, error) {
		return json.Marshal(map[string]any{"customers": []any{}, "mineCount": 0, "publicCount": 0})
	})
	h := host.New(host.Config{
		Dir:                    "../../../plugins",
		Enabled:                map[string]bool{"whatsapp": true},
		HTTPProxyNotifyTimeout: 10 * time.Second,
	}, reg, nil)
	t.Cleanup(h.Close)
	loadE5(t, h, "whatsapp")
	w := do(h, "GET", "/x/whatsapp/api/whatsapp/threads")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"threads":[]`) {
		t.Fatalf("threads 应 200 空列表，实际 %d %s", w.Code, w.Body.String())
	}
}

// whatsapp 存储写穿落库：写端点后经 kv.set 落宿主，第二实例（模拟重启）启动期
// kv.get 回填，绑定的消息记录不丢。
func TestWhatsappStorePersistence(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("缺 Node 二进制")
	}
	reg := bridge.New()
	store := map[string]string{}
	var mu sync.Mutex
	reg.Register("crm.customer.get", func(ctx context.Context, payload json.RawMessage) (json.RawMessage, error) {
		return json.Marshal(map[string]any{
			"id": "c_1", "company": "acme", "country": "US", "contact": "bob", "ownerId": "",
		})
	})
	reg.Register("crm.customer.list", func(ctx context.Context, payload json.RawMessage) (json.RawMessage, error) {
		return json.Marshal(map[string]any{
			"customers": []any{map[string]any{
				"id": "c_1", "company": "acme", "country": "US", "contact": "bob", "ownerId": "",
			}},
		})
	})
	reg.Register("kv.get", func(ctx context.Context, payload json.RawMessage) (json.RawMessage, error) {
		var req struct{ Key string }
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, err
		}
		mu.Lock()
		defer mu.Unlock()
		v, ok := store[req.Key]
		if !ok {
			return nil, errs.ErrNotFound
		}
		return json.Marshal(map[string]string{"value": v})
	})
	reg.Register("kv.set", func(ctx context.Context, payload json.RawMessage) (json.RawMessage, error) {
		var req struct{ Key, Value string }
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, err
		}
		mu.Lock()
		store[req.Key] = req.Value
		mu.Unlock()
		return json.Marshal(map[string]bool{"ok": true})
	})

	mk := func() *host.Host {
		h := host.New(host.Config{
			Dir:                    "../../../plugins",
			Enabled:                map[string]bool{"whatsapp": true},
			HTTPProxyNotifyTimeout: 10 * time.Second,
		}, reg, nil)
		t.Cleanup(h.Close)
		loadE5(t, h, "whatsapp")
		return h
	}

	// 第一实例：建绑定 + 录一条消息（落库是异步尽力而为，轮询等 kv.set 到位）。
	h1 := mk()
	if w := doBody(h1, "POST", "/x/whatsapp/api/whatsapp/customers/c_1/binding",
		`{"phoneNumber":"+8613800000000"}`); w.Code != http.StatusOK {
		t.Fatalf("binding: %d %s", w.Code, w.Body.String())
	}
	if w := doBody(h1, "POST", "/x/whatsapp/api/whatsapp/customers/c_1/messages",
		`{"direction":"outbound","content":"hello","deliveryMode":"manual"}`); w.Code != http.StatusOK {
		t.Fatalf("messages: %d %s", w.Code, w.Body.String())
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		mu.Lock()
		_, ok := store["whatsapp_store"]
		mu.Unlock()
		if ok || time.Now().After(deadline) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	// 第二实例（模拟重启）：会话与消息回填落库值。
	h2 := mk()
	w := do(h2, "GET", "/x/whatsapp/api/whatsapp/customers/c_1/messages")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"phoneNumber":"+8613800000000"`) ||
		!strings.Contains(w.Body.String(), `"content":"hello"`) {
		t.Fatalf("重启后消息记录应回填落库值: %d %s", w.Code, w.Body.String())
	}
}

// whatsapp（nodejs 型）：health / binding-modes 200、未实现端点 501、未知路径 404（插件自答）、禁用后 404。
func TestWhatsappPluginSkeleton(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("缺 Node 二进制")
	}
	h := e5Plugins(t, map[string]bool{"whatsapp": true})
	loadE5(t, h, "whatsapp")
	if w := do(h, "GET", "/x/whatsapp/api/whatsapp/health"); w.Code != http.StatusOK {
		t.Fatalf("health: %d %s", w.Code, w.Body.String())
	}
	if w := do(h, "GET", "/x/whatsapp/api/whatsapp/binding-modes"); w.Code != http.StatusOK ||
		!strings.Contains(w.Body.String(), `"manual"`) {
		t.Fatalf("binding-modes: %d %q", w.Code, w.Body.String())
	}
	if w := do(h, "GET", "/x/whatsapp/api/whatsapp/threads"); w.Code != http.StatusInternalServerError {
		// threads 已接 bridge（crm.customer.list）；测试宿主注册表为空 →
		// unknown action 折叠 500（真实部署由 bootstrap 登记动作）。
		t.Fatalf("threads 桥接失败应 500（注册表为空），实际 %d %s", w.Code, w.Body.String())
	}
	if w := doBody(h, "POST", "/x/whatsapp/api/whatsapp/webhook/twilio", "{}"); w.Code != http.StatusNotImplemented {
		t.Fatalf("webhook 应 501，实际 %d", w.Code)
	}
	if w := do(h, "GET", "/x/whatsapp/nope"); w.Code != http.StatusNotFound {
		t.Fatalf("未知路径应 404，实际 %d", w.Code)
	}
	h.Stop("whatsapp")
	if w := do(h, "GET", "/x/whatsapp/api/whatsapp/health"); w.Code != http.StatusNotFound {
		t.Fatalf("禁用后应 404，实际 %d", w.Code)
	}
}

// mcp（nodejs 型）：health / catalog 200、rpc 形状（tools/list 回骨架工具表、坏请求
// -32600、未知 method -32601）、未实现端点 501、未知路径 404、禁用后 404。
// mcp（default 型）：控制面闭环骨架——catalog / 建连接（内置目录同步发现）/
// 工具审核 / RPC，权限未带时 403。
func TestMcpPluginSkeleton(t *testing.T) {
	h := e5Plugins(t, map[string]bool{"mcp": true})
	loadE5(t, h, "mcp")
	if w := do(h, "GET", "/x/mcp/api/integrations/health"); w.Code != http.StatusOK ||
		!strings.Contains(w.Body.String(), `"status":"ok"`) {
		t.Fatalf("health: %d %q", w.Code, w.Body.String())
	}
	// 无权限（未带身份头）→ 403。
	if w := do(h, "GET", "/x/mcp/api/integrations/catalog"); w.Code != http.StatusForbidden {
		t.Fatalf("无权限应 403，实际 %d", w.Code)
	}

	// 带 integration 权限：目录含内置 fake-mcp；建连接触发同步发现。
	p := &ctxs.Principal{
		UserID: "u_1", Name: "张三", Role: "admin", Status: "active",
		User: &dto.UserResponse{TeamID: "team_a",
			IamPermissions: map[string][]string{
				"integration": {"integration.read", "integration.manage"},
			}},
	}
	w := doActor(h, "GET", "/x/mcp/api/integrations/catalog", p)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"fake-mcp"`) {
		t.Fatalf("catalog: %d %s", w.Code, w.Body.String())
	}
	w = doBodyActor(h, "POST", "/x/mcp/api/integrations/connections",
		`{"connectorId":"icn_system_fake-mcp","scope":"team","displayName":"测试连接"}`, p)
	if w.Code != http.StatusAccepted || !strings.Contains(w.Body.String(), `"pending_review"`) {
		t.Fatalf("建连接应 202 且进入 pending_review: %d %s", w.Code, w.Body.String())
	}
	var created struct {
		Connection struct{ ID string }
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	connID := created.Connection.ID

	// 工具快照：两条目录工具 pending_review。
	w = doActor(h, "GET", "/x/mcp/api/integrations/tools?connectionId="+connID, p)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"company.lookup"`) ||
		!strings.Contains(w.Body.String(), `"pending_review"`) {
		t.Fatalf("工具快照: %d %s", w.Code, w.Body.String())
	}

	// 审批第一个工具（stableAlias 形状 + R≥4 强制 always 之外的正常路径）。
	w = doActor(h, "GET", "/x/mcp/api/integrations/tools?connectionId="+connID, p)
	var toolsResp struct {
		Tools []struct {
			ID   string
			Name string `json:"remoteName"`
		}
	}
	if err := json.Unmarshal(w.Body.Bytes(), &toolsResp); err != nil {
		t.Fatal(err)
	}
	if len(toolsResp.Tools) != 2 {
		t.Fatalf("应有 2 条目录工具，实际 %d", len(toolsResp.Tools))
	}
	w = doBodyActor(h, "POST", "/x/mcp/api/integrations/tools/"+toolsResp.Tools[0].ID+"/approve",
		`{"stableAlias":"crm.company.lookup","riskLevel":2,"permissionCode":"integration.execute"}`, p)
	if w.Code != http.StatusAccepted || !strings.Contains(w.Body.String(), `"active"`) {
		t.Fatalf("approve: %d %s", w.Code, w.Body.String())
	}
	// pending 清零（第二个 reject 后）→ 连接转 active。
	w = doBodyActor(h, "POST", "/x/mcp/api/integrations/tools/"+toolsResp.Tools[1].ID+"/reject",
		`{"note":"暂不开放"}`, p)
	if w.Code != http.StatusAccepted {
		t.Fatalf("reject: %d %s", w.Code, w.Body.String())
	}
	w = doActor(h, "GET", "/x/mcp/api/integrations/connections/"+connID, p)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"active"`) {
		t.Fatalf("审批完成后连接应转 active: %d %s", w.Code, w.Body.String())
	}

	// RPC：tools/list 只列 active 工具；tools/call 调未批准工具 → -32602。
	rpcDo := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/x/mcp/api/integrations/rpc", strings.NewReader(body))
		w := httptest.NewRecorder()
		h.Handler().ServeHTTP(w, req)
		return w
	}
	if w := rpcDo(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`); w.Code != http.StatusOK ||
		!strings.Contains(w.Body.String(), `"crm.company.lookup"`) ||
		strings.Contains(w.Body.String(), "schema.version") {
		t.Fatalf("rpc tools/list 应只列 active 工具: %d %s", w.Code, w.Body.String())
	}
	if w := rpcDo(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"schema.version"}}`); w.Code != http.StatusOK ||
		!strings.Contains(w.Body.String(), "-32602") {
		t.Fatalf("rpc tools/call 未批准工具应 -32602: %d %s", w.Code, w.Body.String())
	}
	if w := rpcDo(`{"method":"x"}`); w.Code != http.StatusOK ||
		!strings.Contains(w.Body.String(), "-32600") {
		t.Fatalf("rpc Invalid Request: %d %s", w.Code, w.Body.String())
	}

	// 断开：连接 disconnected、工具全部 retired。
	w = doBodyActor(h, "POST", "/x/mcp/api/integrations/connections/"+connID+"/disconnect", `{}`, p)
	if w.Code != http.StatusAccepted || !strings.Contains(w.Body.String(), `"disconnected"`) {
		t.Fatalf("disconnect: %d %s", w.Code, w.Body.String())
	}

	if w := doActor(h, "GET", "/x/mcp/nope", p); w.Code != http.StatusNotFound {
		t.Fatalf("未知路径应 404，实际 %d", w.Code)
	}
	h.Stop("mcp")
	if w := do(h, "GET", "/x/mcp/api/integrations/health"); w.Code != http.StatusNotFound {
		t.Fatalf("禁用后应 404，实际 %d", w.Code)
	}
}

// agent-skills（纯静态）：/public/ 段直接返回包内文件，证明静态裁决路径。
func TestAgentSkillsStaticSkeleton(t *testing.T) {
	h := e5Plugins(t, map[string]bool{"agent-skills": true})
	loadE5(t, h, "agent-skills")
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

// 互不影响：插件禁用其一，其他插件照常服务（mcp 为 default 型，whatsapp 为 nodejs 型）。
func TestPluginDisableDoesNotAffectOthers(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("缺 Node 二进制")
	}
	h := e5Plugins(t, map[string]bool{"mcp": true, "whatsapp": true})
	loadE5(t, h, "whatsapp", "mcp")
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

// 缺 Node 环境：nodejs 型插件 degraded 而非启动失败；default 型（ai）与静态插件
// agent-skills 不依赖 Node——互不影响。degraded 样本用 whatsapp（nodejs）。
func TestNodePluginsDegradeWithoutNode(t *testing.T) {
	t.Setenv("PATH", "/nonexistent-dir-for-e5-test")
	h := e5Plugins(t, map[string]bool{"ai": true, "whatsapp": true, "agent-skills": true})
	loadE5(t, h, "ai", "agent-skills")
	if err := h.Load("whatsapp"); err != nil {
		t.Fatalf("缺 Node 装载 whatsapp 不应失败: %v", err)
	}
	if got := h.Registry().Get("whatsapp").State; got != registry.StateDegraded {
		t.Fatalf("whatsapp 期望 degraded，实际 %s", got)
	}
	if w := do(h, "GET", "/x/whatsapp/api/whatsapp/health"); w.Code != http.StatusNotFound {
		t.Fatalf("whatsapp degraded 应 404，实际 %d", w.Code)
	}
	if w := do(h, "GET", "/x/ai/api/ai/health"); w.Code != http.StatusOK {
		t.Fatalf("缺 Node 时 ai（default 型）应仍 200，实际 %d", w.Code)
	}
	if w := do(h, "GET", "/x/agent-skills/public/skills.json"); w.Code != http.StatusOK {
		t.Fatalf("缺 Node 时静态插件应仍 200，实际 %d", w.Code)
	}
}
