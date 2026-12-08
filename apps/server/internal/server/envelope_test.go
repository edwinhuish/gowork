// 本文件是「裸 JSON」契约的线格式守卫。
//
// 为什么必须有它：响应体的组装在序列化器里（见 envelope.go 的 serialize），
// 于是「改了响应形状」或「某个接口漏进了钩子」都不会有编译错误，
// handler 单测也测不到——它们断言的是业务结构体本身。
// 唯一能抓住这两类回归的地方就是真实响应体的形状，所以在这里把它钉住。
//
// 契约：成功响应直接是业务数据（没有 {code,data} 信封），失败响应是 {message, code?}。
package server_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// call 发一次请求并解析响应体；body 为空表示不带请求体，token 非空时带 Bearer 头。
func call(t *testing.T, srv *httptest.Server, method, path, body, token string) (int, http.Header, map[string]any) {
	t.Helper()

	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, srv.URL+path, reader)
	if err != nil {
		t.Fatalf("构造请求 %s %s: %v", method, path, err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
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

	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("%s %s 的响应不是 JSON 对象: %v\n原文: %s", method, path, err, raw)
	}
	return resp.StatusCode, resp.Header, doc
}

// TestBareJSONShape 锁定成功、登录、错误、鉴权四类响应的线格式。
func TestBareJSONShape(t *testing.T) {
	srv := newTestServer(t)

	// ---- 登录失败：{message} 之外可选 code ----
	status, _, doc := call(t, srv, http.MethodPost, "/api/auth/login",
		`{"email":"admin@example.com","password":"wrong-password"}`, "")
	if status != http.StatusUnauthorized {
		t.Fatalf("登录失败的状态码 = %d，期望 401", status)
	}
	if _, ok := doc["message"].(string); !ok {
		t.Errorf("失败响应缺 message: %v", doc)
	}
	if doc["code"] != "INVALID_CREDENTIALS" {
		t.Errorf("code = %v，期望 INVALID_CREDENTIALS", doc["code"])
	}
	if _, ok := doc["data"]; ok {
		t.Error("失败响应不该带 data 字段（裸 JSON 没有信封）")
	}

	// ---- 登录成功：裸对象 {token, csrfToken, user} ----
	var hdr http.Header
	status, hdr, doc = call(t, srv, http.MethodPost, "/api/auth/login",
		`{"email":"admin@example.com","password":"admin123"}`, "")
	if status != http.StatusOK {
		t.Fatalf("登录成功的状态码 = %d，期望 200", status)
	}
	if _, ok := doc["code"]; ok {
		t.Error("成功响应出现了 code 字段（应该直接是业务数据）")
	}
	token, _ := doc["token"].(string)
	if token == "" {
		t.Fatal("登录响应里没有 token")
	}
	if _, ok := doc["csrfToken"].(string); !ok {
		t.Error("登录响应里没有 csrfToken")
	}
	user, _ := doc["user"].(map[string]any)
	if user == nil || user["email"] != "admin@example.com" {
		t.Errorf("登录响应的 user = %v，期望 email=admin@example.com", doc["user"])
	}
	// 两枚 cookie 必须都下发：gj_session 是 HttpOnly，gj_csrf 要给 JS 读。
	assertCookie(t, hdr, "gj_session", true)
	assertCookie(t, hdr, "gj_csrf", false)

	// ---- 缺令牌 ----
	status, _, doc = call(t, srv, http.MethodGet, "/api/accounts", "", "")
	if status != http.StatusUnauthorized {
		t.Fatalf("无令牌的状态码 = %d，期望 401", status)
	}
	if _, ok := doc["message"].(string); !ok {
		t.Errorf("401 响应缺 message: %v", doc)
	}

	// ---- 账号目录：裸对象 {accounts:[...]}（不是 {data:{accounts:[...]}}） ----
	status, _, doc = call(t, srv, http.MethodGet, "/api/accounts", "", token)
	if status != http.StatusOK {
		t.Fatalf("账号目录的状态码 = %d，期望 200", status)
	}
	if _, ok := doc["data"]; ok {
		t.Error("成功响应不该带 data 字段（裸 JSON 没有信封）")
	}
	accounts, _ := doc["accounts"].([]any)
	if accounts == nil {
		t.Errorf("账号目录缺 accounts 数组: %v", doc)
	}
}

// assertCookie 断言指定名字的 Set-Cookie 存在，且 HttpOnly 属性符合预期。
func assertCookie(t *testing.T, hdr http.Header, name string, wantHTTPOnly bool) {
	t.Helper()

	for _, c := range hdr.Values("Set-Cookie") {
		if !strings.HasPrefix(c, name+"=") {
			continue
		}
		if got := strings.Contains(c, "HttpOnly"); got != wantHTTPOnly {
			t.Errorf("cookie %s 的 HttpOnly = %v，期望 %v（%q）", name, got, wantHTTPOnly, c)
		}
		if !strings.Contains(c, "Path=/") {
			t.Errorf("cookie %s 缺 Path=/（%q）", name, c)
		}
		return
	}
	t.Errorf("响应里没有下发 cookie %s", name)
}

// TestUnknownRouteIsPlainText 守住兜底 404 的形状：
// 它不走序列化器（不是业务接口），改动响应逻辑时不应被连带改掉。
func TestUnknownRouteIsPlainText(t *testing.T) {
	srv := newTestServer(t)

	resp, err := srv.Client().Get(srv.URL + "/api/nope")
	if err != nil {
		t.Fatalf("请求未知路由: %v", err)
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("状态码 = %d，期望 404", resp.StatusCode)
	}
	if !bytes.Equal(raw, []byte("404 page not found")) {
		t.Errorf("404 正文 = %q，期望 %q", raw, "404 page not found")
	}
	if ct := resp.Header.Get("Content-Type"); ct != "text/plain" {
		t.Errorf("Content-Type = %q，期望 text/plain", ct)
	}
}
