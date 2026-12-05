package server_test

import (
	"net/http"
	"testing"
	"time"

	"example.com/app/internal/model"
)

// TestPlanTemplatesEndpoint 走真实 HTTP 链路验证计划模板列表：
// 鉴权、只看本人（canSeePersonalData）、排序按 sort_order ASC，形状键恒存在。
func TestPlanTemplatesEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-tpl"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	section := "knowledge"
	phase := "启发"

	mk := func(id string, order int) *model.PlanTemplate {
		return &model.PlanTemplate{
			ID: id, Section: section, Title: id, Priority: "normal", SortOrder: order,
			Phase: &phase, OwnerID: userID, TeamID: teamID, UpdatedAt: &now,
		}
	}
	late := mk("tpl-late", 9)
	early := mk("tpl-early", 1)
	other := mk("tpl-other", 0)
	other.OwnerID = "someone-else"
	for _, tpl := range []*model.PlanTemplate{late, early, other} {
		if err := app.DB.Create(tpl).Error; err != nil {
			t.Fatalf("写入计划模板 %s: %v", tpl.ID, err)
		}
	}

	status, _, doc := call(t, srv, http.MethodGet, "/api/plan-templates", "", token)
	if status != http.StatusOK {
		t.Fatalf("状态码 = %d，响应 %v", status, doc)
	}
	templates, _ := doc["templates"].([]any)
	if len(templates) != 2 {
		t.Fatalf("只应返回本人 2 条，实际 %v", templates)
	}
	first, _ := templates[0].(map[string]any)
	second, _ := templates[1].(map[string]any)
	if first["id"] != "tpl-early" || second["id"] != "tpl-late" {
		t.Fatalf("排序应为 early, late，实际 %v, %v", first["id"], second["id"])
	}
	// 键恒存在且兜底：summary 空值为 ""，section/phase 透出，sortOrder 为数字。
	if v, ok := first["summary"]; !ok || v != "" {
		t.Errorf("summary 应为空串且键存在: %v", first)
	}
	if first["section"] != "knowledge" || first["phase"] != "启发" {
		t.Errorf("section/phase 不正确: %v", first)
	}
	if v, ok := first["sortOrder"]; !ok || v != float64(1) {
		t.Errorf("sortOrder 应为 1: %v", first)
	}

	// 未登录 401。
	status, _, _ = call(t, srv, http.MethodGet, "/api/plan-templates", "", "")
	if status != http.StatusUnauthorized {
		t.Errorf("未登录状态码 = %d", status)
	}
}
