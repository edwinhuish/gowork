package server_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"example.com/app/internal/bootstrap"
	"example.com/app/internal/model"
)

// seedTodoTeam 建一个独立团队并把登录用户挪进去，返回 (srv, app, token, ownerID, teamID)。
func seedTodoTeam(t *testing.T, suffix string) (*httptest.Server, *bootstrap.App, string, string, string) {
	t.Helper()
	srv, app := newTestApp(t, devConfigYAML(t))
	t.Cleanup(func() { srv.Close() })
	token, userID := login(t, srv, "admin@example.com", "admin123")
	teamID := "team-todo-write-" + suffix
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	return srv, app, token, userID, teamID
}

// TestTodoCreateAndTriggerKeyDedup 验证 POST /api/todos：缺省值、sortOrder 负数递减、
// triggerKey 幂等（第二次返回已有那条并标 deduplicated）。
func TestTodoCreateAndTriggerKeyDedup(t *testing.T) {
	srv, _, token, userID, _ := seedTodoTeam(t, "dedup")

	status, _, doc := call(t, srv, http.MethodPost, "/api/todos", `{"title":"跟进客户"}`, token)
	if status != http.StatusOK {
		t.Fatalf("创建状态码 = %d，响应 %v", status, doc)
	}
	todo, _ := doc["todo"].(map[string]any)
	if todo["title"] != "跟进客户" || todo["type"] != "other" || todo["priority"] != "normal" {
		t.Errorf("缺省值有误: %v", todo)
	}
	if todo["status"] != "pending" || todo["done"] != false || todo["ownerId"] != userID {
		t.Errorf("基础字段有误: %v", todo)
	}
	// sortOrder 恒为负数递减（Node Math.min(0,...)-1）。
	if firstSort, _ := todo["sortOrder"].(float64); firstSort != -1 {
		t.Errorf("首个 sortOrder = %v，期望 -1", firstSort)
	}
	if _, ok := doc["deduplicated"]; ok {
		t.Errorf("无 triggerKey 不应出现 deduplicated: %v", doc)
	}

	// 带 triggerKey 新建，再提交同键 → 幂等返回已有那条。
	status, _, doc = call(t, srv, http.MethodPost, "/api/todos",
		`{"title":"幂等待办","triggerKey":"rule-1"}`, token)
	if status != http.StatusOK {
		t.Fatalf("带键创建状态码 = %d，响应 %v", status, doc)
	}
	firstID, _ := doc["todo"].(map[string]any)["id"].(string)

	status, _, doc = call(t, srv, http.MethodPost, "/api/todos",
		`{"title":"幂等待办改","triggerKey":"rule-1"}`, token)
	if status != http.StatusOK {
		t.Fatalf("重复创建状态码 = %d，响应 %v", status, doc)
	}
	if doc["deduplicated"] != true {
		t.Errorf("应标 deduplicated: %v", doc)
	}
	todo, _ = doc["todo"].(map[string]any)
	if todo["id"] != firstID || todo["title"] != "幂等待办" {
		t.Errorf("幂等应返回已有那条: %v", todo)
	}
}

// TestTodoCreateValidation 验证非法 type / priority / 空 title → 400。
func TestTodoCreateValidation(t *testing.T) {
	srv, _, token, _, _ := seedTodoTeam(t, "valid")

	status, _, doc := call(t, srv, http.MethodPost, "/api/todos", `{"title":"x","type":"bogus"}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("非法 type 状态码 = %d，响应 %v", status, doc)
	}
	status, _, doc = call(t, srv, http.MethodPost, "/api/todos", `{"title":"x","priority":"urgent"}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("非法 priority 状态码 = %d，响应 %v", status, doc)
	}
	status, _, _ = call(t, srv, http.MethodPost, "/api/todos", `{"title":""}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("空 title 状态码 = %d", status)
	}
}

// TestTodoUpdateFlow 验证 PATCH：404、done 分支（completedAt/completedBy）、
// 挂提醒的完成校验、pinState / status 更新。
func TestTodoUpdateFlow(t *testing.T) {
	srv, app, token, owner, teamID := seedTodoTeam(t, "update")
	seedTodo := func(id string, mutate func(*model.Todo)) {
		t.Helper()
		todo := &model.Todo{
			ID: id, Title: "待办" + id, Type: "customer", Priority: "normal",
			Status: "pending", OwnerID: owner, TeamID: teamID, CreatedAt: time.Now().UTC(),
		}
		if mutate != nil {
			mutate(todo)
		}
		if err := app.DB.Create(todo).Error; err != nil {
			t.Fatalf("写入待办: %v", err)
		}
	}

	// 404：不存在。
	status, _, doc := call(t, srv, http.MethodPatch, "/api/todos/nope", `{"title":"x"}`, token)
	if status != http.StatusNotFound || doc["message"] != "待办不存在" {
		t.Errorf("404 状态码 = %d，响应 %v", status, doc)
	}

	seedTodo("todo-a", nil)
	status, _, doc = call(t, srv, http.MethodPatch, "/api/todos/todo-a",
		`{"done":true,"completionResult":"已联系"}`, token)
	if status != http.StatusOK {
		t.Fatalf("完成状态码 = %d，响应 %v", status, doc)
	}
	todo, _ := doc["todo"].(map[string]any)
	if todo["done"] != true || todo["status"] != "pending" || todo["completionResult"] != "已联系" {
		t.Errorf("完成字段有误: %v", todo)
	}
	if todo["completedAt"] == nil || todo["completedBy"] == nil {
		t.Errorf("completedAt/completedBy 应出现: %v", todo)
	}

	// 挂提醒的完成必须填处理结果；PATCH done=true 同样拦；不能直接删除。
	seedTodo("todo-rule", func(x *model.Todo) { x.ReminderRuleID = "rule-1" })
	status, _, doc = call(t, srv, http.MethodPost, "/api/todos/todo-rule/complete", `{}`, token)
	if status != http.StatusBadRequest || doc["message"] != "请填写本次跟进处理结果" {
		t.Errorf("complete 400 状态码 = %d，响应 %v", status, doc)
	}
	status, _, doc = call(t, srv, http.MethodPatch, "/api/todos/todo-rule", `{"done":true}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("PATCH done 400 状态码 = %d，响应 %v", status, doc)
	}
	status, _, doc = call(t, srv, http.MethodDelete, "/api/todos/todo-rule", "", token)
	if status != http.StatusBadRequest || doc["message"] != "跟进提醒需完成或标记无需处理，不能直接删除" {
		t.Errorf("delete 400 状态码 = %d，响应 %v", status, doc)
	}

	// pinState 置顶 + status 更新。注意：done=true 的待办 status 恒为 pending
	//（Node：`todo.status = todo.done ? "pending" : body.status`），与 Node 一致。
	status, _, doc = call(t, srv, http.MethodPatch, "/api/todos/todo-a",
		`{"pinState":"top","status":"in_progress"}`, token)
	if status != http.StatusOK {
		t.Fatalf("置顶状态码 = %d，响应 %v", status, doc)
	}
	todo, _ = doc["todo"].(map[string]any)
	if todo["pinState"] != "top" || todo["status"] != "pending" {
		t.Errorf("置顶字段有误（done 时 status 恒 pending）: %v", todo)
	}
}

// TestTodoUpdateCancelledGuard 验证已取消待办的 409 守卫。
func TestTodoUpdateCancelledGuard(t *testing.T) {
	srv, app, token, owner, teamID := seedTodoTeam(t, "cancel")
	cancelledAt := time.Now().UTC().Add(-time.Hour)
	if err := app.DB.Create(&model.Todo{
		ID: "todo-cancelled", Title: "已取消", Type: "other", Priority: "normal",
		Status: "pending", OwnerID: owner, TeamID: teamID,
		CreatedAt: time.Now().UTC(), CancelledAt: &cancelledAt, CancellationReason: "客户流失",
	}).Error; err != nil {
		t.Fatalf("写入待办: %v", err)
	}

	status, _, doc := call(t, srv, http.MethodPatch, "/api/todos/todo-cancelled", `{"done":false}`, token)
	if status != http.StatusConflict || doc["message"] != "该待办已取消：客户流失" {
		t.Errorf("PATCH 409 状态码 = %d，响应 %v", status, doc)
	}
	status, _, doc = call(t, srv, http.MethodPost, "/api/todos/todo-cancelled/restore", "", token)
	if status != http.StatusConflict || doc["message"] != "该待办已取消：客户流失" {
		t.Errorf("restore 409 状态码 = %d，响应 %v", status, doc)
	}
}

// TestTodoArchiveAndRestore 验证过期自动归档（创建即归档、archive-due、GET 内联归档）
// 与 restore（dueAt 回当前分钟、historyAt 清空）。
func TestTodoArchiveAndRestore(t *testing.T) {
	srv, app, token, owner, teamID := seedTodoTeam(t, "archive")

	// dueAt 是昨天的自然语言 → 创建后应直接进历史。
	status, _, doc := call(t, srv, http.MethodPost, "/api/todos", `{"title":"过期待办","dueAt":"昨天"}`, token)
	if status != http.StatusOK {
		t.Fatalf("创建状态码 = %d，响应 %v", status, doc)
	}
	todo, _ := doc["todo"].(map[string]any)
	if todo["historyAt"] == nil {
		t.Errorf("过期待办应带 historyAt: %v", todo)
	}

	// 未归档的过期待办，archive-due 归档之。
	if err := app.DB.Create(&model.Todo{
		ID: "todo-due", Title: "昨天的待办", Type: "other", Priority: "normal",
		Status: "pending", OwnerID: owner, TeamID: teamID,
		CreatedAt: time.Now().UTC(), DueAt: "昨天",
	}).Error; err != nil {
		t.Fatalf("写入待办: %v", err)
	}
	status, _, doc = call(t, srv, http.MethodPost, "/api/todos/archive-due", "", token)
	if status != http.StatusOK {
		t.Fatalf("archive-due 状态码 = %d，响应 %v", status, doc)
	}
	archived, _ := doc["archived"].([]any)
	if len(archived) != 1 {
		t.Fatalf("应归档 1 条，实际 %v", archived)
	}

	// GET 内联归档：过期待办 GET 后 historyAt 应落库。
	if err := app.DB.Create(&model.Todo{
		ID: "todo-due2", Title: "再一条过期", Type: "other", Priority: "normal",
		Status: "pending", OwnerID: owner, TeamID: teamID,
		CreatedAt: time.Now().UTC(), DueAt: "前天",
	}).Error; err != nil {
		t.Fatalf("写入待办: %v", err)
	}
	status, _, _ = call(t, srv, http.MethodGet, "/api/todos", "", token)
	if status != http.StatusOK {
		t.Fatalf("GET 状态码 = %d", status)
	}
	var row model.Todo
	if err := app.DB.Where("id = ?", "todo-due2").First(&row).Error; err != nil {
		t.Fatalf("查询待办: %v", err)
	}
	if row.HistoryAt == nil {
		t.Errorf("GET 内联归档未落库: %+v", row)
	}

	// restore：dueAt 回到当前分钟、historyAt 清空。
	status, _, doc = call(t, srv, http.MethodPost, "/api/todos/todo-due/restore", "", token)
	if status != http.StatusOK {
		t.Fatalf("restore 状态码 = %d，响应 %v", status, doc)
	}
	todo, _ = doc["todo"].(map[string]any)
	if todo["historyAt"] != nil {
		t.Errorf("restore 后 historyAt 应清空: %v", todo)
	}
	dueAt, _ := todo["dueAt"].(string)
	if len(dueAt) != len("2006-01-02 15:04") {
		t.Errorf("restore 后 dueAt 应为当前分钟文本: %q", dueAt)
	}
}

// TestTodoReorderAndDelete 验证 reorder（sortOrder=index+1、manual 清置顶、404）
// 与 DELETE（物理删除、返回 {ok,id}）。
func TestTodoReorderAndDelete(t *testing.T) {
	srv, app, token, owner, teamID := seedTodoTeam(t, "reorder")
	for _, id := range []string{"r1", "r2", "r3"} {
		if err := app.DB.Create(&model.Todo{
			ID: id, Title: "排序" + id, Type: "other", Priority: "normal",
			Status: "pending", OwnerID: owner, TeamID: teamID, PinState: "top",
			CreatedAt: time.Now().UTC(),
		}).Error; err != nil {
			t.Fatalf("写入待办: %v", err)
		}
	}

	status, _, doc := call(t, srv, http.MethodPost, "/api/todos/reorder", `{"ids":["r2","r1"]}`, token)
	if status != http.StatusOK {
		t.Fatalf("reorder 状态码 = %d，响应 %v", status, doc)
	}
	todos, _ := doc["todos"].([]any)
	if len(todos) != 2 {
		t.Fatalf("reorder 响应 = %v", doc)
	}
	first, _ := todos[0].(map[string]any)
	second, _ := todos[1].(map[string]any)
	if first["id"] != "r2" || second["id"] != "r1" {
		t.Errorf("reorder 顺序有误: %v / %v", first, second)
	}
	if first["sortOrder"] != float64(1) || second["sortOrder"] != float64(2) {
		t.Errorf("sortOrder 有误: %v / %v", first["sortOrder"], second["sortOrder"])
	}
	if first["pinState"] != "" || second["pinState"] != "" {
		t.Errorf("manual 模式应清 pinState: %v / %v", first["pinState"], second["pinState"])
	}

	// 任一 id 缺失 → 404。
	status, _, doc = call(t, srv, http.MethodPost, "/api/todos/reorder", `{"ids":["r1","gone"]}`, token)
	if status != http.StatusNotFound || doc["message"] != "待办不存在" {
		t.Errorf("reorder 404 状态码 = %d，响应 %v", status, doc)
	}

	// DELETE：物理删除，重复删 404。
	status, _, doc = call(t, srv, http.MethodDelete, "/api/todos/r3", "", token)
	if status != http.StatusOK || doc["ok"] != true || doc["id"] != "r3" {
		t.Errorf("delete 响应 = %v", doc)
	}
	status, _, _ = call(t, srv, http.MethodDelete, "/api/todos/r3", "", token)
	if status != http.StatusNotFound {
		t.Errorf("重复 delete 状态码 = %d", status)
	}
}

// TestTodoPersonalScopeOnWrite 验证写端点的个人数据边界：同团队他人待办一律 404。
func TestTodoPersonalScopeOnWrite(t *testing.T) {
	srv, app, token, _, teamID := seedTodoTeam(t, "scope")
	if err := app.DB.Create(&model.Todo{
		ID: "todo-other", Title: "别人的", Type: "other", Priority: "normal",
		Status: "pending", OwnerID: "someone-else", TeamID: teamID, CreatedAt: time.Now().UTC(),
	}).Error; err != nil {
		t.Fatalf("写入待办: %v", err)
	}
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPatch, "/api/todos/todo-other", `{"title":"x"}`},
		{http.MethodPost, "/api/todos/todo-other/complete", `{}`},
		{http.MethodPost, "/api/todos/todo-other/restore", ""},
		{http.MethodDelete, "/api/todos/todo-other", ""},
	} {
		status, _, doc := call(t, srv, tc.method, tc.path, tc.body, token)
		if status != http.StatusNotFound || doc["message"] != "待办不存在" {
			t.Errorf("%s %s 状态码 = %d，响应 %v", tc.method, tc.path, status, doc)
		}
	}
}
