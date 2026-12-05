package server_test

import (
	"net/http"
	"testing"
	"time"

	"example.com/app/internal/model"
)

// TestProblemsEndpoint 走真实 HTTP 链路验证问题列表：
// {problems} 形状、canSeeOwner 可见性、resolved 后排的排序口径、可空列与时间列序列化。
func TestProblemsEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-problems"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	if err := app.DB.Create(&model.User{
		ID: "sales-p", Name: "王五", Email: "salesp@example.com", PasswordHash: "x", Role: "sales", TeamID: teamID, Status: "active",
	}).Error; err != nil {
		t.Fatalf("写入同事: %v", err)
	}

	base := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	resolvedAt := base.Add(72 * time.Hour)
	items := []model.Problem{
		// 未解决的新问题：排最前（status != resolved 优先，created_at 倒序）。
		{ID: "p-open-new", Title: "未解决新", Category: strPtr("交付"), Severity: strPtr("high"),
			Status: strPtr("open"), RelatedCustomer: strPtr("cust-1"), RootCause: strPtr("排期"),
			Solution: strPtr("加资源"), NextAction: strPtr("本周复盘"), DueAt: strPtr("下周一"),
			OwnerID: userID, TeamID: teamID, CreatedAt: timePtr(base.Add(2 * time.Hour))},
		// 已解决：即使创建更晚也排后面。
		{ID: "p-resolved", Title: "已解决", Category: strPtr(""), Severity: strPtr(""),
			Status: strPtr("resolved"), OwnerID: userID, TeamID: teamID,
			ResolvedAt: &resolvedAt, CreatedAt: timePtr(base.Add(5 * time.Hour))},
		// 同团队同事名下：admin 可见。
		{ID: "p-colleague", Title: "同事的", Status: strPtr("open"), OwnerID: "sales-p", TeamID: teamID,
			CreatedAt: timePtr(base)},
		// 外部团队：不可见。
		{ID: "p-other", Title: "外部团队", Status: strPtr("open"), OwnerID: userID, TeamID: "team-other",
			CreatedAt: timePtr(base.Add(9 * time.Hour))},
	}
	for i := range items {
		if err := app.DB.Create(&items[i]).Error; err != nil {
			t.Fatalf("写入问题: %v", err)
		}
	}

	status, _, doc := call(t, srv, http.MethodGet, "/api/problems", "", token)
	if status != http.StatusOK {
		t.Fatalf("状态码 = %d，响应 %v", status, doc)
	}
	list, _ := doc["problems"].([]any)
	if len(list) != 3 {
		t.Fatalf("problems 应只含本团队 3 条（外部团队不可见），实际 %v", list)
	}
	first, _ := list[0].(map[string]any)
	if first["id"] != "p-open-new" {
		t.Errorf("problems[0].id = %v，期望未解决优先", first["id"])
	}
	// 可空列原样（给空串就是 ""）；dueAt 是 varchar 原样透出。
	if first["category"] != "交付" || first["dueAt"] != "下周一" {
		t.Errorf("category/dueAt = %v/%v", first["category"], first["dueAt"])
	}
	if _, ok := first["createdAt"].(string); !ok {
		t.Errorf("createdAt 应为 ISO 字符串，实际 %v", first["createdAt"])
	}
	// 未解决时 resolvedAt 是空串。
	if first["resolvedAt"] != "" {
		t.Errorf("未解决 resolvedAt = %v，期望空串", first["resolvedAt"])
	}

	// 已解决的一条应排在最后，且 resolvedAt 被输出成 ISO。
	last, _ := list[2].(map[string]any)
	if last["id"] != "p-resolved" {
		t.Errorf("problems[2].id = %v，期望已解决排最后", last["id"])
	}
	if last["resolvedAt"] != resolvedAt.Format("2006-01-02T15:04:05.000Z") {
		t.Errorf("resolvedAt = %v，期望 %s", last["resolvedAt"], resolvedAt.Format("2006-01-02T15:04:05.000Z"))
	}

	// 未登录 401。
	status, _, _ = call(t, srv, http.MethodGet, "/api/problems", "", "")
	if status != http.StatusUnauthorized {
		t.Errorf("未登录状态码 = %d", status)
	}
}
