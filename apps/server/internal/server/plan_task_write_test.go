package server_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"example.com/app/internal/bootstrap"
	"example.com/app/internal/model"
)

// seedPlanTeam 建一个独立团队并把登录用户挪进去，返回 (srv, app, token, ownerID, teamID)。
func seedPlanTeam(t *testing.T, suffix string) (*httptest.Server, *bootstrap.App, string, string, string) {
	t.Helper()
	srv, app := newTestApp(t, devConfigYAML(t))
	t.Cleanup(func() { srv.Close() })
	token, userID := login(t, srv, "admin@example.com", "admin123")
	teamID := "team-plan-write-" + suffix
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	return srv, app, token, userID, teamID
}

// TestPlanTaskCreateDefaults 验证 POST /api/plan-tasks 缺省值。
func TestPlanTaskCreateDefaults(t *testing.T) {
	srv, _, token, userID, _ := seedPlanTeam(t, "create")

	status, _, doc := call(t, srv, http.MethodPost, "/api/plan-tasks", `{"title":"跟进客户"}`, token)
	if status != http.StatusOK {
		t.Fatalf("创建状态码 = %d，响应 %v", status, doc)
	}
	task, _ := doc["task"].(map[string]any)
	if task["title"] != "跟进客户" || task["phase"] != "计划任务" || task["category"] != "客户开发" {
		t.Errorf("缺省值有误: %v", task)
	}
	if task["priority"] != "normal" || task["status"] != "planned" || task["ownerId"] != userID {
		t.Errorf("基础字段有误: %v", task)
	}
	if task["dueAt"] != "" || task["customerId"] != "" || task["leadId"] != "" || task["dealId"] != "" {
		t.Errorf("空引用字段应为空串: %v", task)
	}
}

// TestPlanTaskCreateValidation 验证枚举/格式/引用校验的 400。
func TestPlanTaskCreateValidation(t *testing.T) {
	srv, _, token, _, _ := seedPlanTeam(t, "valid")
	status, _, _ := call(t, srv, http.MethodPost, "/api/plan-tasks", `{"title":"x","priority":"urgent"}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("非法 priority 应 400，实际 %d", status)
	}
	status, _, _ = call(t, srv, http.MethodPost, "/api/plan-tasks", `{"title":"x","status":"done"}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("创建时 status=done 应 400，实际 %d", status)
	}
	status, _, _ = call(t, srv, http.MethodPost, "/api/plan-tasks", `{"title":"x","dueAt":"2026/01/01 10:00"}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("dueAt 格式非法应 400，实际 %d", status)
	}
	status, _, _ = call(t, srv, http.MethodPost, "/api/plan-tasks",
		`{"title":"x","leadId":"lead-1","customerId":"cust-1"}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("线索与客户同挂应 400，实际 %d", status)
	}
}

// TestPlanTaskRefsAndLifecycle 验证引用校验（公池客户/不存在的引用）与
// complete/cancel 互斥、reschedule、delete。
func TestPlanTaskRefsAndLifecycle(t *testing.T) {
	srv, _, token, _, _ := seedPlanTeam(t, "lifecycle")

	// 不存在的客户/商机/线索引用 → 400（不是 404）。
	status, _, _ := call(t, srv, http.MethodPost, "/api/plan-tasks", `{"title":"x","customerId":"nope"}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("不存在客户应 400，实际 %d", status)
	}
	status, _, _ = call(t, srv, http.MethodPost, "/api/plan-tasks", `{"title":"x","dealId":"nope"}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("不存在商机应 400，实际 %d", status)
	}
	status, _, _ = call(t, srv, http.MethodPost, "/api/plan-tasks", `{"title":"x","leadId":"nope"}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("不存在线索应 400，实际 %d", status)
	}

	// 造一个可访问客户 → 创建成功。
	status, _, doc := call(t, srv, http.MethodPost, "/api/plan-tasks",
		`{"title":"要完成的","dueAt":"2026-01-10T09:00"}`, token)
	if status != http.StatusOK {
		t.Fatalf("创建状态码 = %d，响应 %v", status, doc)
	}
	id, _ := doc["task"].(map[string]any)["id"].(string)

	// reschedule：dueAt 必填、空串 400。
	status, _, _ = call(t, srv, http.MethodPost, "/api/plan-tasks/"+id+"/reschedule", `{"reason":"改"}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("reschedule 缺 dueAt 应 400，实际 %d", status)
	}
	status, _, doc = call(t, srv, http.MethodPost, "/api/plan-tasks/"+id+"/reschedule",
		`{"dueAt":"2026-01-20T14:00","reason":"客户改期"}`, token)
	if status != http.StatusOK {
		t.Fatalf("reschedule 状态码 = %d，响应 %v", status, doc)
	}
	task, _ := doc["task"].(map[string]any)
	if task["dueAt"] != "2026-01-20T14:00" || task["rescheduledFrom"] != "2026-01-10T09:00" || task["rescheduleReason"] != "客户改期" {
		t.Errorf("改期字段有误: %v", task)
	}

	// complete：置 done、清取消字段。
	status, _, doc = call(t, srv, http.MethodPost, "/api/plan-tasks/"+id+"/complete", `{"result":"已签约"}`, token)
	if status != http.StatusOK {
		t.Fatalf("complete 状态码 = %d，响应 %v", status, doc)
	}
	task, _ = doc["task"].(map[string]any)
	if task["status"] != "done" || task["completionResult"] != "已签约" {
		t.Errorf("完成字段有误: %v", task)
	}
	if task["completedAt"] == "" {
		t.Errorf("completedAt 应非空: %v", task)
	}

	// done 后不能取消（409）、不能改期（409）。
	status, _, _ = call(t, srv, http.MethodPost, "/api/plan-tasks/"+id+"/cancel", `{"reason":"x"}`, token)
	if status != http.StatusConflict {
		t.Errorf("done 后取消应 409，实际 %d", status)
	}
	status, _, _ = call(t, srv, http.MethodPost, "/api/plan-tasks/"+id+"/reschedule", `{"dueAt":"2026-02-01T10:00"}`, token)
	if status != http.StatusConflict {
		t.Errorf("done 后改期应 409，实际 %d", status)
	}

	// 取消分支：再建一条 → cancel → complete 应 409。
	status, _, doc = call(t, srv, http.MethodPost, "/api/plan-tasks", `{"title":"要取消的"}`, token)
	id2, _ := doc["task"].(map[string]any)["id"].(string)
	status, _, doc = call(t, srv, http.MethodPost, "/api/plan-tasks/"+id2+"/cancel", `{"reason":"不再跟进"}`, token)
	if status != http.StatusOK {
		t.Fatalf("cancel 状态码 = %d，响应 %v", status, doc)
	}
	task, _ = doc["task"].(map[string]any)
	if task["status"] != "cancelled" || task["cancellationReason"] != "不再跟进" {
		t.Errorf("取消字段有误: %v", task)
	}
	status, _, _ = call(t, srv, http.MethodPost, "/api/plan-tasks/"+id2+"/complete", `{"result":"x"}`, token)
	if status != http.StatusConflict {
		t.Errorf("cancelled 后完成应 409，实际 %d", status)
	}

	// DELETE：返回 {ok,id}，再次操作 404。
	status, _, doc = call(t, srv, http.MethodDelete, "/api/plan-tasks/"+id2, "", token)
	if status != http.StatusOK {
		t.Fatalf("delete 状态码 = %d", status)
	}
	if doc["ok"] != true || doc["id"] != id2 {
		t.Errorf("删除响应有误: %v", doc)
	}
	status, _, _ = call(t, srv, http.MethodPatch, "/api/plan-tasks/"+id2, `{"title":"x"}`, token)
	if status != http.StatusNotFound {
		t.Errorf("删除后 PATCH 应 404，实际 %d", status)
	}
}

// TestPlanTaskPersonalBoundary 验证非本人的计划任务一律 404（个人数据）。
func TestPlanTaskPersonalBoundary(t *testing.T) {
	srv, app, token, _, _ := seedPlanTeam(t, "boundary")

	now := time.Now()
	seed := &model.PlanTask{
		ID: "pt-other", Title: "别人的", Priority: "normal", Status: "planned",
		OwnerID: "user-plan-other", TeamID: "team-x",
		CreatedAt: &now, UpdatedAt: &now,
	}
	if err := app.DB.Create(seed).Error; err != nil {
		t.Fatalf("造数: %v", err)
	}
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPatch, "/api/plan-tasks/pt-other", `{"title":"x"}`},
		{http.MethodPost, "/api/plan-tasks/pt-other/complete", `{"result":"x"}`},
		{http.MethodPost, "/api/plan-tasks/pt-other/cancel", `{"reason":"x"}`},
		{http.MethodDelete, "/api/plan-tasks/pt-other", ""},
	} {
		status, _, _ := call(t, srv, tc.method, tc.path, tc.body, token)
		if status != http.StatusNotFound {
			t.Errorf("%s %s 非本人应 404，实际 %d", tc.method, tc.path, status)
		}
	}
}

// TestPlanTemplateCRUD 验证模板创建/编辑/删除与缺省值。
func TestPlanTemplateCRUD(t *testing.T) {
	srv, _, token, userID, _ := seedPlanTeam(t, "tpl")

	status, _, doc := call(t, srv, http.MethodPost, "/api/plan-templates", `{"title":"开场白模板"}`, token)
	if status != http.StatusOK {
		t.Fatalf("创建状态码 = %d，响应 %v", status, doc)
	}
	tpl, _ := doc["template"].(map[string]any)
	if tpl["section"] != "knowledge" || tpl["phase"] != "计划任务" || tpl["category"] != "客户开发" || tpl["priority"] != "normal" {
		t.Errorf("缺省值有误: %v", tpl)
	}
	if tpl["ownerId"] != userID || tpl["sortOrder"] != float64(0) {
		t.Errorf("基础字段有误: %v", tpl)
	}
	id, _ := tpl["id"].(string)

	status, _, _ = call(t, srv, http.MethodPost, "/api/plan-templates", `{"title":"x","section":"bogus"}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("非法 section 应 400，实际 %d", status)
	}

	status, _, doc = call(t, srv, http.MethodPatch, "/api/plan-templates/"+id,
		`{"summary":"更新后的摘要","sortOrder":3}`, token)
	if status != http.StatusOK {
		t.Fatalf("PATCH 状态码 = %d，响应 %v", status, doc)
	}
	tpl, _ = doc["template"].(map[string]any)
	if tpl["summary"] != "更新后的摘要" || tpl["sortOrder"] != float64(3) || tpl["title"] != "开场白模板" {
		t.Errorf("编辑字段有误: %v", tpl)
	}

	status, _, _ = call(t, srv, http.MethodPatch, "/api/plan-templates/nope", `{"title":"x"}`, token)
	if status != http.StatusNotFound {
		t.Errorf("不存在的模板应 404，实际 %d", status)
	}
	status, _, doc = call(t, srv, http.MethodDelete, "/api/plan-templates/"+id, "", token)
	if status != http.StatusOK || doc["ok"] != true || doc["id"] != id {
		t.Errorf("删除响应有误: %v", doc)
	}
}
