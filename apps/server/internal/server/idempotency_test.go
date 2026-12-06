package server_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/app/internal/bootstrap"
	"example.com/app/internal/model"
)

// seedIdemTeam 建一个独立团队并把登录用户挪进去，返回 (srv, app, token, userID)。
func seedIdemTeam(t *testing.T, suffix string) (*httptest.Server, *bootstrap.App, string, string) {
	t.Helper()
	srv, app := newTestApp(t, devConfigYAML(t))
	t.Cleanup(func() { srv.Close() })
	token, userID := login(t, srv, "admin@example.com", "admin123")
	teamID := "team-idem-" + suffix
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	return srv, app, token, userID
}

// TestIdempotencyReplayCreatesOnce 是 B6 的验收用例：带 Idempotency-Key 的
// POST 在 TTL 内重放，拿到第一次的响应且数据库里只有一条记录。
//
// 幂等是中间件层的通用能力，键按用户隔离；这里挑一个普通写端点验证
// 「重放不重复插入」这件事本身，端点自己的业务幂等（triggerKey）另有所测。
func TestIdempotencyReplayCreatesOnce(t *testing.T) {
	srv, app, token, _ := seedIdemTeam(t, "replay")

	const key = "client-op-1"
	status, _, doc := callWithIdemKey(t, srv, http.MethodPost, "/api/todos",
		`{"title":"幂等重放验真"}`, token, key)
	if status != http.StatusOK {
		t.Fatalf("首次创建状态码 = %d，响应 %v", status, doc)
	}
	firstID, _ := doc["todo"].(map[string]any)["id"].(string)

	status, _, doc2 := callWithIdemKey(t, srv, http.MethodPost, "/api/todos",
		`{"title":"幂等重放验真-改过的请求体"}`, token, key)
	if status != http.StatusOK {
		t.Fatalf("重放状态码 = %d，响应 %v", status, doc2)
	}
	if doc2["todo"].(map[string]any)["id"] != firstID {
		t.Fatalf("重放应回放首次响应: %v vs %v", doc2["todo"], doc["todo"])
	}

	var n int64
	if err := app.DB.Model(&model.Todo{}).Where("title = ?", "幂等重放验真").Count(&n).Error; err != nil {
		t.Fatalf("计数: %v", err)
	}
	if n != 1 {
		t.Fatalf("重放后应只有一条记录，实际 %d", n)
	}

	// 同键发到另一个端点是另一种请求，不应回放待办端点的响应。
	status, _, doc3 := callWithIdemKey(t, srv, http.MethodPost, "/api/memos",
		`{"title":"另一端点同键"}`, token, key)
	if status != http.StatusOK || doc3["memo"] == nil {
		t.Fatalf("同键不同端点应独立执行: code=%d doc=%v", status, doc3)
	}
}

// callWithIdemKey 与 call 相同，但多带一个 Idempotency-Key 头。
func callWithIdemKey(t *testing.T, srv *httptest.Server, method, path, body, token, key string) (int, http.Header, map[string]any) {
	t.Helper()
	req, err := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatalf("构造请求 %s %s: %v", method, path, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Idempotency-Key", key)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("请求 %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("读响应: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("%s %s 的响应不是 JSON 对象: %v\n原文: %s", method, path, err, raw)
	}
	return resp.StatusCode, resp.Header, doc
}
