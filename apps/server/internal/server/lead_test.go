package server_test

import (
	"net/http"
	"testing"
	"time"

	"example.com/app/internal/model"
)

// TestLeadsEndpoint 走真实 HTTP 链路验证线索列表：鉴权、回收站开关、响应形状。
//
// 与客户列表用同一条鉴权链路；区别是线索没有派生字段，响应就是库行原样映射。
func TestLeadsEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-leads"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	deletedAt := time.Date(2026, 5, 1, 8, 0, 0, 0, time.UTC)
	if err := app.DB.Create(&model.Lead{
		ID: "lead-active", Company: "活跃线索", OwnerID: userID, TeamID: teamID,
		Intent: "高", Stage: "已联系", Status: "following", EstimatedAmount: 500,
		CreatedAt: time.Now().UTC(),
	}).Error; err != nil {
		t.Fatalf("写入活跃线索: %v", err)
	}
	if err := app.DB.Create(&model.Lead{
		ID: "lead-trashed", Company: "回收线索", OwnerID: userID, TeamID: teamID,
		Status: "new", DeletedAt: &deletedAt, DeletedReason: "重复",
		CreatedAt: time.Now().UTC(),
	}).Error; err != nil {
		t.Fatalf("写入回收线索: %v", err)
	}

	// 缺省不带 trash：只返回未回收的。
	status, _, doc := call(t, srv, http.MethodGet, "/api/leads", "", token)
	if status != http.StatusOK {
		t.Fatalf("状态码 = %d，响应 %v", status, doc)
	}
	leads, _ := doc["leads"].([]any)
	if len(leads) != 1 {
		t.Fatalf("默认列表 = %v", leads)
	}
	first, _ := leads[0].(map[string]any)
	if first["id"] != "lead-active" {
		t.Errorf("默认列表第一条 = %v", first["id"])
	}
	if first["intent"] != "高" || first["status"] != "following" {
		t.Errorf("字段映射有误: %v", first)
	}
	if first["deletedAt"] != nil {
		t.Errorf("未回收线索 deletedAt 应为 null，实际 %v", first["deletedAt"])
	}

	// trash=true：只返回回收站里的。
	status, _, doc = call(t, srv, http.MethodGet, "/api/leads?trash=true", "", token)
	if status != http.StatusOK {
		t.Fatalf("trash 状态码 = %d", status)
	}
	leads, _ = doc["leads"].([]any)
	if len(leads) != 1 {
		t.Fatalf("回收站列表 = %v", leads)
	}
	first, _ = leads[0].(map[string]any)
	if first["id"] != "lead-trashed" || first["deletedAt"] == nil {
		t.Errorf("回收站第一条 = %v", first)
	}
	if first["deletedReason"] != "重复" {
		t.Errorf("回收原因 = %v", first["deletedReason"])
	}

	// 未登录 401。
	status, _, _ = call(t, srv, http.MethodGet, "/api/leads", "", "")
	if status != http.StatusUnauthorized {
		t.Errorf("未登录状态码 = %d", status)
	}
}

// TestLeadsEndpointDefaults 验证空字段按 Node 的读库兜底补默认值
// （intent=中、stage=新线索、status=new、sourceType=outbound、sourceChannel=manual）。
func TestLeadsEndpointDefaults(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-lead-default"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	// 只填必填列，其余留空串，模拟旧库/手工插入缺默认值的行。
	if err := app.DB.Create(&model.Lead{
		ID: "lead-bare", Company: "裸线索", OwnerID: userID, TeamID: teamID,
		CreatedAt: time.Now().UTC(),
	}).Error; err != nil {
		t.Fatalf("写入线索: %v", err)
	}

	status, _, doc := call(t, srv, http.MethodGet, "/api/leads", "", token)
	if status != http.StatusOK {
		t.Fatalf("状态码 = %d，响应 %v", status, doc)
	}
	leads, _ := doc["leads"].([]any)
	if len(leads) != 1 {
		t.Fatalf("列表 = %v", leads)
	}
	first, _ := leads[0].(map[string]any)
	want := map[string]string{
		"intent":        "中",
		"stage":         "新线索",
		"status":        "new",
		"sourceType":    "outbound",
		"sourceChannel": "manual",
	}
	for k, v := range want {
		if first[k] != v {
			t.Errorf("%s = %v，期望 %q", k, first[k], v)
		}
	}
}
