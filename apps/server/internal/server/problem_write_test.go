package server_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"example.com/app/internal/bootstrap"
	"example.com/app/internal/model"
)

// seedProblemTeam 建一个独立团队并把登录用户挪进去，返回 (srv, app, token, ownerID, teamID)。
func seedProblemTeam(t *testing.T, suffix string) (*httptest.Server, *bootstrap.App, string, string, string) {
	t.Helper()
	srv, app := newTestApp(t, devConfigYAML(t))
	t.Cleanup(func() { srv.Close() })
	token, userID := login(t, srv, "admin@example.com", "admin123")
	teamID := "team-problem-write-" + suffix
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	return srv, app, token, userID, teamID
}

// TestProblemCRUD 验证问题创建/编辑/状态/删除全流程。
func TestProblemCRUD(t *testing.T) {
	srv, _, token, userID, _ := seedProblemTeam(t, "crud")

	status, _, doc := call(t, srv, http.MethodPost, "/api/problems", `{"title":"交期延误"}`, token)
	if status != http.StatusOK {
		t.Fatalf("创建状态码 = %d，响应 %v", status, doc)
	}
	p, _ := doc["problem"].(map[string]any)
	if p["title"] != "交期延误" || p["category"] != "其它" || p["severity"] != "medium" || p["status"] != "open" {
		t.Errorf("缺省值有误: %v", p)
	}
	if p["ownerId"] != userID || p["resolvedAt"] != "" {
		t.Errorf("基础字段有误: %v", p)
	}
	// Node 缺省 "" 的文本列，Go 按 NULL → null 序列化（同 loadProblems 不兜底口径；
	// dueAt 在响应里恒为字符串，缺省空串）。
	for _, k := range []string{"relatedCustomer", "rootCause", "solution", "nextAction"} {
		if v, ok := p[k]; !ok || v != nil {
			t.Errorf("%s 缺省应为 null，实际 %v", k, v)
		}
	}
	if p["dueAt"] != "" {
		t.Errorf("dueAt 缺省应为空串，实际 %v", p["dueAt"])
	}
	id, _ := p["id"].(string)

	// 非法枚举 400。
	status, _, _ = call(t, srv, http.MethodPost, "/api/problems", `{"title":"x","severity":"urgent"}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("非法 severity 应 400，实际 %d", status)
	}

	// PATCH：改成 resolved → resolvedAt 有值；空 body 400。
	status, _, _ = call(t, srv, http.MethodPatch, "/api/problems/"+id, `{}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("空 body PATCH 应 400，实际 %d", status)
	}
	status, _, doc = call(t, srv, http.MethodPatch, "/api/problems/"+id,
		`{"status":"resolved","rootCause":"供应商产能不足"}`, token)
	if status != http.StatusOK {
		t.Fatalf("PATCH 状态码 = %d，响应 %v", status, doc)
	}
	p, _ = doc["problem"].(map[string]any)
	if p["status"] != "resolved" || p["rootCause"] != "供应商产能不足" {
		t.Errorf("编辑字段有误: %v", p)
	}
	if p["resolvedAt"] == "" {
		t.Errorf("resolved 后 resolvedAt 应非空: %v", p)
	}

	// 专用 status 端点：离开 resolved → resolvedAt 清空。
	status, _, doc = call(t, srv, http.MethodPatch, "/api/problems/"+id+"/status", `{"status":"open"}`, token)
	if status != http.StatusOK {
		t.Fatalf("status 端点状态码 = %d，响应 %v", status, doc)
	}
	p, _ = doc["problem"].(map[string]any)
	if p["status"] != "open" || p["resolvedAt"] != "" {
		t.Errorf("离开 resolved 应清 resolvedAt: %v", p)
	}

	// DELETE → {ok,id}；再次操作 404。
	status, _, doc = call(t, srv, http.MethodDelete, "/api/problems/"+id, "", token)
	if status != http.StatusOK || doc["ok"] != true || doc["id"] != id {
		t.Errorf("删除响应有误: %v", doc)
	}
	status, _, _ = call(t, srv, http.MethodDelete, "/api/problems/"+id, "", token)
	if status != http.StatusNotFound {
		t.Errorf("重复删除应 404，实际 %d", status)
	}
}

// TestProblemOwnership 验证 canSeeOwner：别的团队的问题一律 404。
func TestProblemOwnership(t *testing.T) {
	srv, app, token, _, _ := seedProblemTeam(t, "own")

	now := time.Now()
	seed := &model.Problem{
		ID: "p-other", Title: "别人的", OwnerID: "u-other", TeamID: "team-other-x",
		CreatedAt: &now,
	}
	if err := app.DB.Create(seed).Error; err != nil {
		t.Fatalf("造数: %v", err)
	}
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPatch, "/api/problems/p-other", `{"title":"x"}`},
		{http.MethodPatch, "/api/problems/p-other/status", `{"status":"open"}`},
		{http.MethodDelete, "/api/problems/p-other", ""},
	} {
		status, _, _ := call(t, srv, tc.method, tc.path, tc.body, token)
		if status != http.StatusNotFound {
			t.Errorf("%s %s 非本人应 404，实际 %d", tc.method, tc.path, status)
		}
	}
}

// TestCaseStudyCreateAndPublish 验证案例创建与发布。
func TestCaseStudyCreateAndPublish(t *testing.T) {
	srv, _, token, userID, _ := seedProblemTeam(t, "case")

	status, _, doc := call(t, srv, http.MethodPost, "/api/case-studies", `{"title":"德国客户翻倍"}`, token)
	if status != http.StatusOK {
		t.Fatalf("创建状态码 = %d，响应 %v", status, doc)
	}
	c, _ := doc["caseStudy"].(map[string]any)
	if c["title"] != "德国客户翻倍" || c["status"] != "draft" || c["customer"] != nil {
		t.Errorf("缺省值有误: %v", c)
	}
	if c["ownerId"] != userID {
		t.Errorf("ownerId 有误: %v", c)
	}
	id, _ := c["id"].(string)

	// 非法 status 400。
	status, _, _ = call(t, srv, http.MethodPost, "/api/case-studies", `{"title":"x","status":"live"}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("非法 status 应 400，实际 %d", status)
	}

	// 发布 → status=published、updatedAt 刷新；可重复调用。
	for i := 0; i < 2; i++ {
		status, _, doc = call(t, srv, http.MethodPatch, "/api/case-studies/"+id+"/publish", "", token)
		if status != http.StatusOK {
			t.Fatalf("publish 状态码 = %d，响应 %v", status, doc)
		}
		c, _ = doc["caseStudy"].(map[string]any)
		if c["status"] != "published" {
			t.Errorf("发布后 status 有误: %v", c)
		}
	}

	// 不存在/非本人的案例发布 404。
	status, _, _ = call(t, srv, http.MethodPatch, "/api/case-studies/nope/publish", "", token)
	if status != http.StatusNotFound {
		t.Errorf("不存在的案例应 404，实际 %d", status)
	}
}
