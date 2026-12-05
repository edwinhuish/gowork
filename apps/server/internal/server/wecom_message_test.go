package server_test

import (
	"net/http"
	"testing"
	"time"

	"example.com/app/internal/model"
)

// TestWecomMessagesEndpoint 走真实 HTTP 链路验证企微消息列表：
// {messages} 形状、只透出 id/summary/status、canSeeOwner 可见性、空表为 []、未登录 401。
func TestWecomMessagesEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-wecom"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}

	// 空表：必须是 []，不是 null。
	status, _, doc := call(t, srv, http.MethodGet, "/api/wecom/messages", "", token)
	if status != http.StatusOK {
		t.Fatalf("空表状态码 = %d，响应 %v", status, doc)
	}
	empty, ok := doc["messages"].([]any)
	if !ok {
		t.Fatalf("messages 应为数组，实际 %T", doc["messages"])
	}
	if len(empty) != 0 {
		t.Fatalf("空表 messages 应为空数组，实际 %v", empty)
	}

	if err := app.DB.Create(&model.User{
		ID: "sales-w", Name: "赵六", Email: "salesw@example.com", PasswordHash: "x",
		Role: "sales", TeamID: teamID, Status: "active",
	}).Error; err != nil {
		t.Fatalf("写入同事: %v", err)
	}

	base := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	items := []model.WecomMessage{
		// 本人名下，summary/status 为空：兜底为 ""。
		{ID: "w-own", Summary: nil, Status: nil, OwnerID: userID, TeamID: teamID, CreatedAt: base},
		// 同团队同事名下：admin 可见。
		{ID: "w-colleague", Summary: strPtr("同事消息"), Status: strPtr("pending"),
			OwnerID: "sales-w", TeamID: teamID, CreatedAt: base.Add(time.Hour)},
		// 外部团队：不可见。
		{ID: "w-other", Summary: strPtr("外部团队"), Status: strPtr("pending"),
			OwnerID: userID, TeamID: "team-other", CreatedAt: base.Add(2 * time.Hour)},
	}
	for i := range items {
		if err := app.DB.Create(&items[i]).Error; err != nil {
			t.Fatalf("写入企微消息: %v", err)
		}
	}

	status, _, doc = call(t, srv, http.MethodGet, "/api/wecom/messages", "", token)
	if status != http.StatusOK {
		t.Fatalf("状态码 = %d，响应 %v", status, doc)
	}
	list, _ := doc["messages"].([]any)
	if len(list) != 2 {
		t.Fatalf("messages 应只含本团队 2 条（外部团队不可见），实际 %v", list)
	}

	first, _ := list[0].(map[string]any)
	if first["id"] != "w-own" {
		t.Errorf("messages[0].id = %v，期望保持库返回顺序的首条", first["id"])
	}
	// 可空列兜底为 ""，且只透出三个字段。
	if first["summary"] != "" || first["status"] != "" {
		t.Errorf("空值应兜底为 \"\"，实际 %v/%v", first["summary"], first["status"])
	}
	for _, key := range []string{"customerId", "ownerId", "teamId", "createdAt"} {
		if _, ok := first[key]; ok {
			t.Errorf("不应透出字段 %s，实际 %v", key, first[key])
		}
	}

	second, _ := list[1].(map[string]any)
	if second["id"] != "w-colleague" || second["summary"] != "同事消息" || second["status"] != "pending" {
		t.Errorf("同团队同事行不符: %v", second)
	}

	// 未登录 401。
	status, _, _ = call(t, srv, http.MethodGet, "/api/wecom/messages", "", "")
	if status != http.StatusUnauthorized {
		t.Errorf("未登录状态码 = %d，期望 401", status)
	}
}
