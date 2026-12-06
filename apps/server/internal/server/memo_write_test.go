package server_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"example.com/app/internal/bootstrap"
	"example.com/app/internal/model"
)

// seedMemoTeam 建一个独立团队并把登录用户挪进去，返回 (srv, app, token, ownerID, teamID)。
func seedMemoTeam(t *testing.T, suffix string) (*httptest.Server, *bootstrap.App, string, string, string) {
	t.Helper()
	srv, app := newTestApp(t, devConfigYAML(t))
	t.Cleanup(func() { srv.Close() })
	token, userID := login(t, srv, "admin@example.com", "admin123")
	teamID := "team-memo-write-" + suffix
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	return srv, app, token, userID, teamID
}

// TestMemoCRUDAndTrash 验证备忘创建/编辑/软删/恢复/彻底删除全流程。
func TestMemoCRUDAndTrash(t *testing.T) {
	srv, _, token, userID, _ := seedMemoTeam(t, "crud")

	// 创建：title 必填，category 缺省「客户备忘」，pinned 缺省 false。
	status, _, doc := call(t, srv, http.MethodPost, "/api/memos", `{"title":"客户偏好记录"}`, token)
	if status != http.StatusOK {
		t.Fatalf("创建状态码 = %d，响应 %v", status, doc)
	}
	m, _ := doc["memo"].(map[string]any)
	if m["title"] != "客户偏好记录" || m["category"] != "客户备忘" || m["pinned"] != false {
		t.Errorf("缺省值有误: %v", m)
	}
	if m["ownerId"] != userID || m["deletedAt"] != "" || m["content"] != "" {
		t.Errorf("基础字段有误: %v", m)
	}
	id, _ := m["id"].(string)

	// 引用校验：不存在的客户/商机 → 400。
	status, _, _ = call(t, srv, http.MethodPost, "/api/memos", `{"title":"x","customerId":"nope"}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("不存在客户应 400，实际 %d", status)
	}
	status, _, _ = call(t, srv, http.MethodPost, "/api/memos", `{"title":"x","dealId":"nope"}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("不存在商机应 400，实际 %d", status)
	}

	// PATCH：置顶 + 归档。
	status, _, doc = call(t, srv, http.MethodPatch, "/api/memos/"+id,
		`{"pinned":true,"archived":true,"content":"更新内容"}`, token)
	if status != http.StatusOK {
		t.Fatalf("PATCH 状态码 = %d，响应 %v", status, doc)
	}
	m, _ = doc["memo"].(map[string]any)
	if m["pinned"] != true || m["archived"] != true || m["content"] != "更新内容" {
		t.Errorf("编辑字段有误: %v", m)
	}

	// 软删除 → {ok, id}、deletedAt 有值；主列表消失、回收站出现。
	status, _, doc = call(t, srv, http.MethodDelete, "/api/memos/"+id, "", token)
	if status != http.StatusOK || doc["ok"] != true || doc["id"] != id {
		t.Errorf("软删响应有误: %v", doc)
	}
	status, _, doc = call(t, srv, http.MethodGet, "/api/memos", "", token)
	if list, _ := doc["memos"].([]any); len(list) != 0 {
		t.Errorf("主列表应为空: %v", doc)
	}
	status, _, doc = call(t, srv, http.MethodGet, "/api/memos?trash=true", "", token)
	if list, _ := doc["memos"].([]any); len(list) != 1 {
		t.Errorf("回收站应有一条: %v", doc)
	}

	// 已删除的备忘 PATCH → 404「备忘录不存在」；restore → 回主列表。
	status, _, _ = call(t, srv, http.MethodPatch, "/api/memos/"+id, `{"title":"x"}`, token)
	if status != http.StatusNotFound {
		t.Errorf("回收站备忘 PATCH 应 404，实际 %d", status)
	}
	status, _, _ = call(t, srv, http.MethodPost, "/api/memos/"+id+"/restore", "", token)
	if status != http.StatusOK {
		t.Fatalf("restore 状态码 = %d", status)
	}
	status, _, doc = call(t, srv, http.MethodGet, "/api/memos", "", token)
	if list, _ := doc["memos"].([]any); len(list) != 1 {
		t.Errorf("恢复后主列表应有一条: %v", doc)
	}

	// 再删 → permanent 物理删除 → 404。
	call(t, srv, http.MethodDelete, "/api/memos/"+id, "", token)
	status, _, _ = call(t, srv, http.MethodDelete, "/api/memos/"+id+"/permanent", "", token)
	if status != http.StatusOK {
		t.Fatalf("permanent 状态码 = %d", status)
	}
	status, _, _ = call(t, srv, http.MethodPost, "/api/memos/"+id+"/restore", "", token)
	if status != http.StatusNotFound {
		t.Errorf("彻底删除后 restore 应 404，实际 %d", status)
	}
}

// TestMemoOwnership 验证非本人的备忘一律 404（个人数据）。
func TestMemoOwnership(t *testing.T) {
	srv, app, token, _, _ := seedMemoTeam(t, "own")

	now := time.Now()
	seed := &model.Memo{
		ID: "m-other", Title: "别人的", OwnerID: "u-other", TeamID: "team-other-x",
		UpdatedAt: &now,
	}
	if err := app.DB.Create(seed).Error; err != nil {
		t.Fatalf("造数: %v", err)
	}
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPatch, "/api/memos/m-other", `{"title":"x"}`},
		{http.MethodDelete, "/api/memos/m-other", ""},
		{http.MethodPost, "/api/memos/m-other/restore", ""},
		{http.MethodDelete, "/api/memos/m-other/permanent", ""},
	} {
		status, _, _ := call(t, srv, tc.method, tc.path, tc.body, token)
		if status != http.StatusNotFound {
			t.Errorf("%s %s 非本人应 404，实际 %d", tc.method, tc.path, status)
		}
	}
}
