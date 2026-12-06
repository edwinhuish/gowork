package server_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"example.com/app/internal/bootstrap"
	"example.com/app/internal/model"
)

// seedReminderTeam 建一个 admin + 团队，用于提醒写端点测试。
func seedReminderTeam(t *testing.T, suffix string) (*httptest.Server, *bootstrap.App, string, string, string) {
	t.Helper()
	srv, app := newTestApp(t, devConfigYAML(t))
	t.Cleanup(func() { srv.Close() })
	token, userID := login(t, srv, "admin@example.com", "admin123")
	teamID := "team-reminder-write-" + suffix
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	return srv, app, token, userID, teamID
}

// seedReminderCustomer 建一个挂在 userID 名下的客户，返回客户 ID。
func seedReminderCustomer(t *testing.T, app *bootstrap.App, teamID, ownerID, company string, amount float64, health int) string {
	t.Helper()
	c := model.Customer{
		ID:      "c_rem_" + company,
		TeamID:  teamID,
		OwnerID: ownerID,
		Company: company,
		Amount:  amount,
		Health:  health,
	}
	if err := app.DB.Create(&c).Error; err != nil {
		t.Fatalf("建客户: %v", err)
	}
	return c.ID
}

// TestReminderWriteCRUDAndRun 验证创建/编辑/toggle/run 全流程与去重跳过。
func TestReminderWriteCRUDAndRun(t *testing.T) {
	srv, app, token, userID, teamID := seedReminderTeam(t, "crud")
	custID := seedReminderCustomer(t, app, teamID, userID, "测试电器厂", 100000, 50)

	// 创建：缺省 title/rule 按 ruleType 推导，targetOwnerId 缺省本人。
	// 创建：缺省 title/rule 按 ruleType 推导，targetOwnerId 缺省本人（响应顶层即 reminder 对象）。
	status, _, doc := call(t, srv, http.MethodPost, "/api/reminders",
		`{"ruleType":"inactive_customer","days":3,"timeUnit":"day","generateTodo":true}`, token)
	if status != http.StatusOK {
		t.Fatalf("创建状态码 = %d，响应 %v", status, doc)
	}
	r := doc
	if r["title"] != "长期未联系提醒" || r["targetOwnerId"] != userID {
		t.Errorf("缺省推导有误: %v", r)
	}
	if r["status"] != "enabled" || r["generatedCount"] != float64(1) {
		t.Errorf("status/generatedCount 有误: %v", r)
	}
	rid, _ := r["id"].(string)

	// 编辑：改 days 后 generatedCount 重算，timeUnit 非法 → 400。
	status, _, doc = call(t, srv, http.MethodPatch, "/api/reminders/"+rid,
		`{"timeUnit":"year"}`, token)
	if status != http.StatusBadRequest {
		t.Fatalf("非法 timeUnit 状态码 = %d", status)
	}
	status, _, doc = call(t, srv, http.MethodPatch, "/api/reminders/"+rid,
		`{"days":30}`, token)
	if status != http.StatusOK {
		t.Fatalf("编辑状态码 = %d，响应 %v", status, doc)
	}
	r = doc
	if r["days"] != float64(30) {
		t.Errorf("days 未更新: %v", r)
	}

	// run：客户无活动 → 立即匹配并生成 1 条待办；title 带「：公司」。
	status, _, doc = call(t, srv, http.MethodPost, "/api/reminders/"+rid+"/run", `{}`, token)
	if status != http.StatusOK {
		t.Fatalf("run 状态码 = %d，响应 %v", status, doc)
	}
	if doc["createdCount"] != float64(1) || doc["matchedCount"] != float64(1) {
		t.Errorf("run 计数有误: %v", doc)
	}
	todos, _ := doc["todos"].([]any)
	if len(todos) != 1 {
		t.Fatalf("应生成 1 条待办: %v", doc)
	}
	td, _ := todos[0].(map[string]any)
	if td["title"] != "长期未联系提醒：测试电器厂" || td["customerId"] != custID {
		t.Errorf("待办内容有误: %v", td)
	}

	// 再 run 一次：active-todo 跳过（同键活待办存在）。
	status, _, doc = call(t, srv, http.MethodPost, "/api/reminders/"+rid+"/run", `{}`, token)
	if status != http.StatusOK || doc["createdCount"] != float64(0) || doc["skippedCount"] != float64(1) {
		t.Errorf("二次 run 应跳过: status=%d doc=%v", status, doc)
	}
	if rs, _ := doc["reminder"].(map[string]any); rs["lastSkipReasons"] == nil {
		t.Errorf("lastSkipReasons 应有值")
	}

	// preview：与 run 共用匹配，但不落库——preview 不改 lastRunAt，createdCount 不变。
	status, _, doc = call(t, srv, http.MethodGet, "/api/reminders/"+rid+"/preview", ``, token)
	if status != http.StatusOK || doc["matchedCount"] != float64(1) || doc["creatableCount"] != float64(0) {
		t.Errorf("preview 计数有误: status=%d doc=%v", status, doc)
	}

	// toggle：停用后再 run → 400「提醒规则已停用」。
	status, _, doc = call(t, srv, http.MethodPost, "/api/reminders/"+rid+"/toggle", `{}`, token)
	if status != http.StatusOK {
		t.Fatalf("toggle 状态码 = %d", status)
	}
	if doc["status"] != "disabled" {
		t.Errorf("toggle 后应 disabled: %v", doc)
	}
	status, _, doc = call(t, srv, http.MethodPost, "/api/reminders/"+rid+"/run", `{}`, token)
	if status != http.StatusBadRequest {
		t.Fatalf("停用后 run 状态码 = %d", status)
	}

	// 404：不存在的规则（各端点 method/请求体不同；错误文案统一「提醒规则不存在」或「提醒不存在」）。
	type probe struct {
		method, path, body string
	}
	for _, p := range []probe{
		{http.MethodPatch, "/api/reminders/r_missing", `{"title":"x"}`},
		{http.MethodGet, "/api/reminders/r_missing/preview", ``},
		{http.MethodPost, "/api/reminders/r_missing/run", `{}`},
		{http.MethodPost, "/api/reminders/r_missing/toggle", `{}`},
	} {
		status, _, doc = call(t, srv, p.method, p.path, p.body, token)
		if status != http.StatusNotFound {
			t.Errorf("%s %s 状态码 = %d，应 404", p.method, p.path, status)
		}
	}
}
