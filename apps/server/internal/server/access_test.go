// 本文件守住「登录态什么时候失效」与「请求在进入业务前怎么被处理」两类对外契约。
//
// 它们都不是编译期错误：停用校验写漏了只表现为停用的账号还能用到令牌过期，
// 序列化器漏挂只表现为个别响应头凭空多出来。只有真实请求能抓住。
package server_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"example.com/app/internal/model"
)

// TestProfileAndLogout 覆盖登录态的两条边界：profile 读自己、登出后令牌作废。
//
// 这两条此前没有任何用例：登出依赖服务端会话存储，删漏了的表现是「令牌在有效期内
// 一直能用」——安全上最有感知、测试上最容易漏的那类错误。
func TestProfileAndLogout(t *testing.T) {
	srv := newTestServer(t)
	token, id := login(t, srv, "admin@example.com", "admin123")

	status, _, doc := call(t, srv, http.MethodGet, "/api/v1/auth/profile", "", token)
	if status != http.StatusOK {
		t.Fatalf("profile 状态码 = %d，期望 200（响应 %v）", status, doc)
	}
	me, _ := doc["data"].(map[string]any)
	if me["id"] != id || me["email"] != "admin@example.com" {
		t.Errorf("profile = %v，期望 id=%v / email=admin@example.com", me, id)
	}
	if _, ok := me["password_hash"]; ok {
		t.Error("profile 的响应里出现了 password_hash 字段")
	}

	// 不带令牌一律 401，而不是回落到匿名身份。
	status, _, doc = call(t, srv, http.MethodGet, "/api/v1/auth/profile", "", "")
	if status != http.StatusUnauthorized || doc["code"] != float64(40101) {
		t.Errorf("无令牌 profile = %d / code %v，期望 401 / 40101", status, doc["code"])
	}

	status, _, doc = call(t, srv, http.MethodPost, "/api/v1/auth/logout", "", token)
	if status != http.StatusOK {
		t.Fatalf("登出状态码 = %d，期望 200（响应 %v）", status, doc)
	}
	if res, _ := doc["data"].(map[string]any); res["logged_out"] != true {
		t.Errorf("登出响应 = %v，期望 logged_out=true", doc["data"])
	}

	// 登出之后同一个令牌必须立刻失效（服务端会话已删，不是等它自然过期）。
	status, _, doc = call(t, srv, http.MethodGet, "/api/v1/auth/profile", "", token)
	if status != http.StatusUnauthorized || doc["code"] != float64(40101) {
		t.Errorf("登出后再用同一令牌 = %d / code %v，期望 401 / 40101", status, doc["code"])
	}
}

// TestLoginLockout 验证失败计数是真的拦住了继续尝试，而不是只换一句文案。
func TestLoginLockout(t *testing.T) {
	srv := newTestServer(t)

	for i := 1; i <= 4; i++ {
		status, _, doc := call(t, srv, http.MethodPost, "/api/v1/auth/login",
			`{"email":"admin@example.com","password":"wrong-password"}`, "")
		if status != http.StatusUnauthorized {
			t.Fatalf("第 %d 次失败登录的状态码 = %d，期望 401（响应 %v）", i, status, doc)
		}
	}

	status, _, doc := call(t, srv, http.MethodPost, "/api/v1/auth/login",
		`{"email":"admin@example.com","password":"wrong-password"}`, "")
	if status != http.StatusForbidden || doc["code"] != float64(40301) {
		t.Errorf("达到上限的那次 = %d / code %v，期望 403 / 40301", status, doc["code"])
	}

	// 锁定期间即使密码正确也拒绝：否则锁定只是文案，爆破速率一点没降。
	status, _, doc = call(t, srv, http.MethodPost, "/api/v1/auth/login",
		`{"email":"admin@example.com","password":"admin123"}`, "")
	if status != http.StatusForbidden {
		t.Errorf("锁定期间用正确密码登录 = %d，期望 403（响应 %v）", status, doc)
	}
}

// TestLoginRateLimitedByIP 验证登录接口按 IP 限流，且锁的是调用方而不是账号。
//
// 每次换一个邮箱：按邮箱锁定不会触发（每个只错一次），只有 IP 维度的计数
// 能拦住它——这正是「换着账号刷」的场景，也是 scrypt 被打满的入口。
func TestLoginRateLimitedByIP(t *testing.T) {
	srv := newTestServer(t)

	for i := 1; i <= 20; i++ {
		status, _, doc := call(t, srv, http.MethodPost, "/api/v1/auth/login",
			fmt.Sprintf(`{"email":"ghost-%d@example.com","password":"whatever123"}`, i), "")
		if status != http.StatusUnauthorized {
			t.Fatalf("第 %d 次登录 = %d，期望 401（响应 %v）", i, status, doc)
		}
	}

	status, _, doc := call(t, srv, http.MethodPost, "/api/v1/auth/login",
		`{"email":"ghost-21@example.com","password":"whatever123"}`, "")
	if status != http.StatusTooManyRequests || doc["code"] != float64(42901) {
		t.Errorf("超过 IP 阈值后 = %d / code %v，期望 429 / 42901", status, doc["code"])
	}
}

// TestDisabledAccountTokenRejected 验证停用账号后，已签发的令牌立刻失效。
func TestDisabledAccountTokenRejected(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, _ := login(t, srv, "admin@example.com", "admin123")

	if err := app.DB.Model(&model.User{}).Where("email = ?", "admin@example.com").
		Update("status", model.UserStatusDisabled).Error; err != nil {
		t.Fatalf("停用账号: %v", err)
	}

	status, _, doc := call(t, srv, http.MethodGet, "/api/v1/users", "", token)
	if status != http.StatusForbidden || doc["code"] != float64(40301) {
		t.Errorf("停用账号的令牌 = %d / code %v，期望 403 / 40301", status, doc["code"])
	}
}

// TestDocsRoutesFollowEnv 验证文档路由只在非生产暴露。
//
// Fuego 的 OpenAPIConfig.Disabled 由 RegisterOpenAPIRoutes 内部短路，但这条
// 「生产不注册」的承诺只写在文档里，没有任何东西会在误配时报警。
func TestDocsRoutesFollowEnv(t *testing.T) {
	dev := newTestServer(t)
	for _, path := range []string{"/openapi.json", "/docs"} {
		if status, _ := rawGet(t, dev, path); status != http.StatusOK {
			t.Errorf("开发环境 GET %s = %d，期望 200", path, status)
		}
	}

	prod, _ := newTestApp(t, prodConfigYAML(t))
	for _, path := range []string{"/openapi.json", "/docs"} {
		if status, _ := rawGet(t, prod, path); status != http.StatusNotFound {
			t.Errorf("生产环境 GET %s = %d，期望 404", path, status)
		}
	}
}

// TestBindingTagIsEnforced 验证 dto 上的 binding 约束真的在执行。
//
// 这是双轨设计里唯一会「静默失效」的地方：文档 schema 由 bindingSchemaCustomizer
// 读 binding 标签生成，运行时校验由 validator 读同一个标签执行——但 validator
// 默认的标签名是 validate，一旦 SetTagName("binding") 丢了，所有约束都会被跳过，
// 接口照常返回 200，没有任何测试会失败。所以这里从 HTTP 入口打真实请求。
func TestBindingTagIsEnforced(t *testing.T) {
	srv := newTestServer(t)

	cases := []struct {
		name string
		body string
	}{
		{name: "邮箱为空", body: `{"password":"x"}`},
		{name: "邮箱过短", body: `{"email":"a","password":"x"}`},
		{name: "邮箱超长", body: fmt.Sprintf(`{"email":%q,"password":"x"}`, strings.Repeat("x", 181))},
		{name: "密码超长", body: fmt.Sprintf(`{"email":"admin@example.com","password":%q}`, strings.Repeat("x", 181))},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			status, _, doc := call(t, srv, http.MethodPost, "/api/v1/auth/login", c.body, "")
			if status != http.StatusBadRequest || doc["code"] != float64(40001) {
				t.Fatalf("状态码/code = %d/%v，期望 400/40001（响应 %v）", status, doc["code"], doc)
			}
			// 文案必须是翻译过的中文：validator 的英文原句对使用者没有信息量。
			msg, _ := doc["message"].(string)
			if msg == "" || strings.Contains(msg, "validation") || strings.Contains(msg, "Key:") {
				t.Errorf("message = %q，期望中文校验提示", msg)
			}
		})
	}

	// 缺密码同样受 binding 约束：是 400，而不是走到「密码错误」的 401。
	status, _, doc := call(t, srv, http.MethodPost, "/api/v1/auth/login",
		`{"email":"admin@example.com"}`, "")
	if status != http.StatusBadRequest || doc["code"] != float64(40001) {
		t.Errorf("登录缺密码 = %d / code %v，期望 400 / 40001", status, doc["code"])
	}
}

// TestBodyHandlingContract 守住请求体处理的三条对外行为。
//
// 换成框架的 c.Body() 之后这三条都可能悄悄变掉：非 JSON 的 Content-Type 会走
// 框架自己的解码分支、超限错误的种类变了、响应头还多了一个 Server-Timing。
func TestBodyHandlingContract(t *testing.T) {
	srv := newTestServer(t)

	// 非 JSON 的 Content-Type 必须是 400，而不是框架解码分支 panic 出来的 500。
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/auth/login",
		strings.NewReader(`{"email":"admin@example.com","password":"admin123"}`))
	if err != nil {
		t.Fatalf("构造请求: %v", err)
	}
	req.Header.Set("Content-Type", "text/plain")
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("请求: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("text/plain 请求体 = %d，期望 400", resp.StatusCode)
	}

	// 响应头里不该出现 Server-Timing：框架的 body() 无条件加它，readBody 负责删。
	// 同时验证未知字段仍然被忽略（DisallowUnknownFields=false 之前只是文档摆设）：
	// 多出来的 extra 字段不影响解码，请求照常走到业务层（401 = 密码错误，不是 400）。
	status, hdr, _ := call(t, srv, http.MethodPost, "/api/v1/auth/login",
		`{"email":"ghost@example.com","password":"wrong","extra":1}`, "")
	if status != http.StatusUnauthorized {
		t.Fatalf("带未知字段的登录状态码 = %d，期望 401", status)
	}
	if v := hdr.Get("Server-Timing"); v != "" {
		t.Errorf("响应头出现了 Server-Timing: %q（会破坏网关白名单）", v)
	}
}

// TestOversizedBodyIs413 验证「超过 BodyLimit」在框架 MaxBytesReader 这条路上
// 仍然是 413 + code 40001，而不是被折成「参数格式不正确」的 400。
//
// 用 chunked 发送（不设 Content-Length），让中间件的提前拒绝失效，逼着走
// handler 里 HandleTooLarge 那一段。客户端可能在服务端返回 413 之后拿到写错误
// （连接已被回收），那同样说明超大请求没有进入业务逻辑。
func TestOversizedBodyIs413(t *testing.T) {
	srv := newTestServer(t)
	token, _ := login(t, srv, "admin@example.com", "admin123")

	body := io.MultiReader(
		strings.NewReader(`{"email":"`),
		bytes.NewReader(bytes.Repeat([]byte("x"), 9<<20)),
		strings.NewReader(`"}`),
	)
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/auth/login", body)
	if err != nil {
		t.Fatalf("构造请求: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Skipf("连接在收到 413 之前被回收（可接受）：%v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("超大请求体的状态码 = %d，期望 413", resp.StatusCode)
	}

	var doc map[string]any
	raw, _ := io.ReadAll(resp.Body)
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("413 的响应体不是 JSON: %v", err)
	}
	if doc["code"] != float64(40001) {
		t.Errorf("413 的 code = %v，期望 40001", doc["code"])
	}
	msg, _ := doc["message"].(string)
	if !strings.Contains(msg, "请求体过大") {
		t.Errorf("413 的 message = %q，期望包含「请求体过大」", msg)
	}
	// 413 与其它失败响应同形：带 request_id。少了它，超限请求在日志里对不上号——
	// 而「查不到这一条」恰好是排查超限时最需要的东西。
	if id, _ := doc["request_id"].(string); id == "" {
		t.Errorf("413 的响应缺少 request_id：%v", doc)
	}
}

// TestMethodNotAllowed 验证「路径存在、方法不对」是 405 而不是 404。
//
// 两者对客户端的意义完全不同：404 说明地址写错了，405 说明请求本身没毛病、
// 换个方法就行。混成一个值，客户端只能去翻文档。
func TestMethodNotAllowed(t *testing.T) {
	srv := newTestServer(t)

	cases := []struct {
		name      string
		method    string
		path      string
		wantAllow string
	}{
		{"profile 不支持新建", http.MethodPost, "/api/v1/auth/profile", "GET"},
		{"登录不支持查询", http.MethodGet, "/api/v1/auth/login", "POST"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			status, hdr, body := rawDo(t, srv, c.method, c.path, "")
			if status != http.StatusMethodNotAllowed {
				t.Fatalf("%s %s = %d，期望 405（响应 %q）", c.method, c.path, status, body)
			}
			if got := hdr.Get("Allow"); got != c.wantAllow {
				t.Errorf("Allow = %q，期望 %q", got, c.wantAllow)
			}
		})
	}

	// 路径本身不存在时必须仍然是 404，不能被 405 吞掉。
	status, _, body := rawDo(t, srv, http.MethodPost, "/api/v1/nope", "")
	if status != http.StatusNotFound {
		t.Errorf("未知路径 = %d，期望 404（响应 %q）", status, body)
	}
}

// TestSerializerIgnoresAcceptHeader 守住自定义序列化器的核心行为。
//
// Fuego 默认按 Accept 做内容协商（Accept: application/xml 就回 XML），而这个项目的
// 契约是「所有接口只返回 JSON」。定制序列化器的意义就在这里：响应形状不取决于
// 请求头，前端与网关的解析逻辑只有一条路径。
func TestSerializerIgnoresAcceptHeader(t *testing.T) {
	srv := newTestServer(t)

	req, err := http.NewRequest(http.MethodGet, srv.URL+"/healthz", nil)
	if err != nil {
		t.Fatalf("构造请求: %v", err)
	}
	req.Header.Set("Accept", "application/xml")

	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("请求: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("状态码 = %d，期望 200", resp.StatusCode)
	}

	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q，期望 application/json（不该按 Accept 协商）", ct)
	}

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("读响应: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("响应体不是 JSON（说明被框架的 XML 分支接走了）: %v\n原文: %s", err, raw)
	}
	if doc["code"] != float64(0) {
		t.Errorf("code = %v，期望 0", doc["code"])
	}
}

// TestOpenAPIErrorSchema 验证文档里所有失败响应都指向统一信封。
//
// 这条是 sanitizeErrorResponses 的事后修补，属于「改了不会报错、只会让文档失真」
// 的那一类：Fuego 默认挂的 {title,status,detail} 一旦漏改，照着文档写的前端
// 就会读错字段，而接口本身完全正常。
func TestOpenAPIErrorSchema(t *testing.T) {
	srv := newTestServer(t)

	status, raw := rawGet(t, srv, "/openapi.json")
	if status != http.StatusOK {
		t.Fatalf("GET /openapi.json = %d，期望 200", status)
	}

	var spec struct {
		Paths map[string]map[string]struct {
			Responses map[string]struct {
				Content map[string]struct {
					Schema struct {
						Ref string `json:"$ref"`
					} `json:"schema"`
				} `json:"content"`
			} `json:"responses"`
		} `json:"paths"`
		Components struct {
			Schemas map[string]json.RawMessage `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal([]byte(raw), &spec); err != nil {
		t.Fatalf("解析 OpenAPI 文档: %v", err)
	}

	if _, ok := spec.Components.Schemas["ErrorBody"]; !ok {
		t.Fatal("文档里没有 ErrorBody 组件：失败响应的形状会退回 Fuego 默认的 {title,status,detail}")
	}

	const wantRef = "#/components/schemas/ErrorBody"
	checked := 0
	for path, ops := range spec.Paths {
		for method, op := range ops {
			for code, resp := range op.Responses {
				n, err := strconv.Atoi(code)
				if err != nil || n < 400 {
					continue
				}
				checked++
				if got := resp.Content["application/json"].Schema.Ref; got != wantRef {
					t.Errorf("%s %s %s 的失败响应 schema = %q，期望 %q", method, path, code, got, wantRef)
				}
			}
		}
	}
	if checked == 0 {
		t.Fatal("文档里一条失败响应声明都没有：说明 errorResponses 的调用漏了")
	}
}

// TestOpenAPISuccessEnvelope 验证文档里的成功响应也套着信封。
//
// 信封是序列化钩子加的（见 envelope.go），Fuego 按 controller 的返回类型生成
// 2xx 的 schema 时看不见它，只能事后补。漏补不会报错：文档里会写成一个裸对象，
// 照着文档写的前端就会把 data 里的字段当顶层字段读。
func TestOpenAPISuccessEnvelope(t *testing.T) {
	srv := newTestServer(t)

	status, raw := rawGet(t, srv, "/openapi.json")
	if status != http.StatusOK {
		t.Fatalf("GET /openapi.json = %d，期望 200", status)
	}

	var spec struct {
		Paths map[string]map[string]struct {
			Responses map[string]struct {
				Content map[string]struct {
					Schema struct {
						Type       string   `json:"type"`
						Required   []string `json:"required"`
						Properties map[string]struct {
							Type string `json:"type"`
						} `json:"properties"`
					} `json:"schema"`
				} `json:"content"`
			} `json:"responses"`
		} `json:"paths"`
	}
	if err := json.Unmarshal([]byte(raw), &spec); err != nil {
		t.Fatalf("解析 OpenAPI 文档: %v", err)
	}

	checked := 0
	for path, ops := range spec.Paths {
		for method, op := range ops {
			for code, resp := range op.Responses {
				n, err := strconv.Atoi(code)
				if err != nil || n < 200 || n > 299 {
					continue
				}
				checked++

				schema := resp.Content["application/json"].Schema
				if schema.Type != "object" {
					t.Errorf("%s %s %s 的成功响应 schema 不是对象（type=%q）",
						method, path, code, schema.Type)
					continue
				}
				for _, field := range []string{"code", "message", "data"} {
					if _, ok := schema.Properties[field]; !ok {
						t.Errorf("%s %s %s 的成功响应 schema 缺字段 %q：信封没补进文档",
							method, path, code, field)
					}
				}
				if !slices.Contains(schema.Required, "data") {
					t.Errorf("%s %s %s 的 data 不是必填：成功响应恒带 data，空列表也是 []",
						method, path, code)
				}
			}
		}
	}
	if checked == 0 {
		t.Fatal("文档里一条成功响应都没有：说明路由注册那一步没跑")
	}
}

// rawGet 不做 JSON 解析：文档、404 与 405 的响应体都不是信封。
func rawGet(t *testing.T, srv *httptest.Server, path string) (int, string) {
	t.Helper()
	status, _, body := rawDo(t, srv, http.MethodGet, path, "")
	return status, body
}

func rawDo(t *testing.T, srv *httptest.Server, method, path, token string) (int, http.Header, string) {
	t.Helper()

	req, err := http.NewRequest(method, srv.URL+path, nil)
	if err != nil {
		t.Fatalf("构造请求 %s %s: %v", method, path, err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("请求 %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("读响应 %s %s: %v", method, path, err)
	}
	return resp.StatusCode, resp.Header, string(raw)
}
