package server_test

import (
	"net/http"
	"testing"
	"time"

	"example.com/app/internal/model"
)

// TestMemosEndpoint 走真实 HTTP 链路验证备忘列表：鉴权、只看本人、回收站分支、响应形状。
//
// 备忘与待办一样是个人数据（canSeePersonalData = user.id === ownerId）。
func TestMemosEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-memos"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	now := time.Now().UTC()
	content := "正文"
	category := "客户备忘"
	if err := app.DB.Create(&model.Memo{
		ID: "memo-mine", Title: "我的备忘", Content: &content, Category: &category,
		OwnerID: userID, TeamID: teamID, UpdatedAt: &now,
	}).Error; err != nil {
		t.Fatalf("写入本人备忘: %v", err)
	}
	if err := app.DB.Create(&model.Memo{
		ID: "memo-trash", Title: "回收站备忘", OwnerID: userID, TeamID: teamID, DeletedAt: &now, UpdatedAt: &now,
	}).Error; err != nil {
		t.Fatalf("写入回收站备忘: %v", err)
	}
	if err := app.DB.Create(&model.Memo{
		ID: "memo-other", Title: "别人备忘", OwnerID: "someone-else", TeamID: teamID, UpdatedAt: &now,
	}).Error; err != nil {
		t.Fatalf("写入他人备忘: %v", err)
	}

	// 未回收：只应看到 memo-mine。
	status, _, doc := call(t, srv, http.MethodGet, "/api/memos", "", token)
	if status != http.StatusOK {
		t.Fatalf("状态码 = %d，响应 %v", status, doc)
	}
	memos, _ := doc["memos"].([]any)
	if len(memos) != 1 {
		t.Fatalf("只应返回本人未回收 1 条，实际 %v", memos)
	}
	first, _ := memos[0].(map[string]any)
	if first["id"] != "memo-mine" || first["content"] != "正文" || first["category"] != "客户备忘" {
		t.Errorf("字段映射有误: %v", first)
	}
	if first["pinned"] != false || first["archived"] != false {
		t.Errorf("布尔兜底有误: %v", first)
	}
	// deletedAt 空值是空串（Node 口径），键必须在。
	if v, ok := first["deletedAt"]; !ok || v != "" {
		t.Errorf("deletedAt 应为空串且键存在: %v", first)
	}

	// 回收站：只应看到 memo-trash。
	status, _, doc = call(t, srv, http.MethodGet, "/api/memos?trash=true", "", token)
	if status != http.StatusOK {
		t.Fatalf("回收站状态码 = %d，响应 %v", status, doc)
	}
	trash, _ := doc["memos"].([]any)
	if len(trash) != 1 {
		t.Fatalf("回收站应只返回 1 条，实际 %v", trash)
	}
	if trashFirst, _ := trash[0].(map[string]any); trashFirst["id"] != "memo-trash" {
		t.Errorf("回收站返回了错误的记录: %v", trash)
	}

	// 未登录 401。
	status, _, _ = call(t, srv, http.MethodGet, "/api/memos", "", "")
	if status != http.StatusUnauthorized {
		t.Errorf("未登录状态码 = %d", status)
	}
}
