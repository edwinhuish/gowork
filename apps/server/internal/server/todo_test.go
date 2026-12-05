package server_test

import (
	"net/http"
	"testing"
	"time"

	"example.com/app/internal/model"
)

// TestTodosEndpoint 走真实 HTTP 链路验证待办列表：鉴权、只有本人可见、响应形状。
//
// 待办是个人数据（canSeePersonalData = user.id === ownerId），与他人角色、团队无关。
func TestTodosEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-todos"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	if err := app.DB.Create(&model.Todo{
		ID: "todo-mine", Title: "我的待办", Type: "customer", Priority: "high",
		Status: "pending", OwnerID: userID, TeamID: teamID, CreatedAt: time.Now().UTC(),
	}).Error; err != nil {
		t.Fatalf("写入本人待办: %v", err)
	}
	// 同团队他人的待办：不应出现（管理员也不例外）。
	if err := app.DB.Create(&model.Todo{
		ID: "todo-other", Title: "别人的待办", Type: "customer", Priority: "normal",
		Status: "pending", OwnerID: "someone-else", TeamID: teamID, CreatedAt: time.Now().UTC(),
	}).Error; err != nil {
		t.Fatalf("写入他人待办: %v", err)
	}

	status, _, doc := call(t, srv, http.MethodGet, "/api/todos", "", token)
	if status != http.StatusOK {
		t.Fatalf("状态码 = %d，响应 %v", status, doc)
	}
	todos, _ := doc["todos"].([]any)
	if len(todos) != 1 {
		t.Fatalf("只应返回本人 1 条待办，实际 %v", todos)
	}
	first, _ := todos[0].(map[string]any)
	if first["id"] != "todo-mine" || first["title"] != "我的待办" {
		t.Errorf("字段映射有误: %v", first)
	}
	if first["status"] != "pending" || first["ownerId"] != userID {
		t.Errorf("基础字段有误: %v", first)
	}
	// 空外键在 Node 里是 undefined（该键不出现）。
	if _, ok := first["customerId"]; ok {
		t.Errorf("空 customerId 不应出现: %v", first)
	}

	// 未登录 401。
	status, _, _ = call(t, srv, http.MethodGet, "/api/todos", "", "")
	if status != http.StatusUnauthorized {
		t.Errorf("未登录状态码 = %d", status)
	}
}

// TestTodosEndpointDefaults 验证空 status 按 Node loadTodos 兜底为 "pending"。
func TestTodosEndpointDefaults(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-todo-default"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	if err := app.DB.Create(&model.Todo{
		ID: "todo-bare", Title: "裸待办", OwnerID: userID, TeamID: teamID,
		CreatedAt: time.Now().UTC(),
	}).Error; err != nil {
		t.Fatalf("写入待办: %v", err)
	}

	status, _, doc := call(t, srv, http.MethodGet, "/api/todos", "", token)
	if status != http.StatusOK {
		t.Fatalf("状态码 = %d，响应 %v", status, doc)
	}
	todos, _ := doc["todos"].([]any)
	if len(todos) != 1 {
		t.Fatalf("列表 = %v", todos)
	}
	first, _ := todos[0].(map[string]any)
	if first["status"] != "pending" {
		t.Errorf("status = %v，期望 pending", first["status"])
	}
	if first["pinState"] != "" {
		t.Errorf("pinState = %v，期望空串", first["pinState"])
	}
}
