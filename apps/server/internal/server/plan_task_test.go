package server_test

import (
	"net/http"
	"testing"
	"time"

	"example.com/app/internal/model"
)

// TestPlanTasksEndpoint 走真实 HTTP 链路验证计划任务列表：鉴权、只看本人、排序、响应形状。
//
// 计划任务与待办/备忘一样是个人数据（canSeePersonalData = user.id === ownerId），
// 排序由 service 给出：status → priority → updatedAt 倒序。
func TestPlanTasksEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-plan"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	older := base
	newer := base.Add(time.Hour)
	dueAt := "2026-02-01"

	// 三条排序场景 + 一条他人任务（不应出现）。
	mk := func(id, status, priority string, updated *time.Time) *model.PlanTask {
		return &model.PlanTask{
			ID: id, Title: id, Status: status, Priority: priority,
			OwnerID: userID, TeamID: teamID, CreatedAt: updated, UpdatedAt: updated,
		}
	}
	planned := mk("task-planned", "planned", "normal", &older)
	planned.DueAt = &dueAt
	done := mk("task-done", "done", "high", &newer)
	active := mk("task-active", "active", "normal", &older)
	other := mk("task-other", "planned", "normal", &newer)
	other.OwnerID = "someone-else"
	for _, task := range []*model.PlanTask{planned, done, active, other} {
		if err := app.DB.Create(task).Error; err != nil {
			t.Fatalf("写入计划任务 %s: %v", task.ID, err)
		}
	}

	status, _, doc := call(t, srv, http.MethodGet, "/api/plan-tasks", "", token)
	if status != http.StatusOK {
		t.Fatalf("状态码 = %d，响应 %v", status, doc)
	}
	tasks, _ := doc["tasks"].([]any)
	if len(tasks) != 3 {
		t.Fatalf("只应返回本人 3 条，实际 %v", tasks)
	}
	order := make([]string, 0, len(tasks))
	for _, item := range tasks {
		row, _ := item.(map[string]any)
		order = append(order, row["id"].(string))
	}
	want := []string{"task-active", "task-planned", "task-done"}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("排序 = %v，期望 %v", order, want)
		}
	}

	first, _ := tasks[0].(map[string]any)
	// 字符串列恒有键，空值为 ""；未完成任务的 completedAt 空值为 ""。
	if v, ok := first["completedAt"]; !ok || v != "" {
		t.Errorf("completedAt 应为空串且键存在: %v", first)
	}
	if v, ok := first["cancellationReason"]; !ok || v != "" {
		t.Errorf("cancellationReason 应为空串且键存在: %v", first)
	}
	// dueAt 是 varchar 字符串，原样透出。
	plannedRow, _ := tasks[1].(map[string]any)
	if plannedRow["dueAt"] != "2026-02-01" {
		t.Errorf("dueAt 应为原字符串: %v", plannedRow)
	}

	// 未登录 401。
	status, _, _ = call(t, srv, http.MethodGet, "/api/plan-tasks", "", "")
	if status != http.StatusUnauthorized {
		t.Errorf("未登录状态码 = %d", status)
	}
}
