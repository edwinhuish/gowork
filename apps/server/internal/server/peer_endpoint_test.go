package server_test

import (
	"net/http"
	"testing"
	"time"

	"example.com/app/internal/model"
)

// TestPeersEndpoint 走真实 HTTP 链路验证同行池：
// scope 选择、canSeeOwner 可见性、三个计数的来源、共享池跨团队、非法 scope 回 400。
func TestPeersEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-peer"
	otherTeamID := "team-peer-other"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	str := func(s string) *string { return &s }

	rows := []*model.Peer{
		{ID: "peer-own", Company: "本人", Relations: str("互补,竞争"), PoolStatus: str("shared"), SharedBy: str(userID), OwnerID: userID, TeamID: teamID, UpdatedAt: &now},
		{ID: "peer-mate", Company: "同事", PoolStatus: str("private"), OwnerID: "someone-else", TeamID: teamID, UpdatedAt: &now},
		{ID: "peer-out", Company: "别队共享", Relations: str(""), PoolStatus: str("shared"), SharedBy: str("outsider"), OwnerID: "outsider", TeamID: otherTeamID, UpdatedAt: &now},
	}
	for _, row := range rows {
		if err := app.DB.Create(row).Error; err != nil {
			t.Fatalf("写入同行 %s: %v", row.ID, err)
		}
	}

	// 管理员看同团队；mine 两条，shared 是全公司共享池两条。
	status, _, doc := call(t, srv, http.MethodGet, "/api/peers?scope=mine", "", token)
	if status != http.StatusOK {
		t.Fatalf("mine 状态码 = %d，响应 %v", status, doc)
	}
	peers, _ := doc["peers"].([]any)
	if len(peers) != 2 {
		t.Fatalf("mine 应返回同团队 2 条，实际 %v", peers)
	}
	if doc["scope"] != "mine" || doc["mineCount"] != float64(2) || doc["sharedCount"] != float64(2) || doc["sharedByMeCount"] != float64(1) {
		t.Fatalf("计数/scope 不正确: %v", doc)
	}
	// relations 恒为数组；共享列恒为字符串。
	first, _ := peers[0].(map[string]any)
	relations, ok := first["relations"].([]any)
	if !ok || len(relations) != 2 || relations[0] != "互补" {
		t.Fatalf("relations 应拆成数组: %v", first)
	}
	if first["sharedAt"] != "" {
		t.Errorf("sharedAt 无值应为空串: %v", first)
	}
	if _, ok := first["country"]; !ok || first["country"] != nil {
		t.Errorf("country 为 NULL 应输出 null 且键存在: %v", first)
	}

	status, _, doc = call(t, srv, http.MethodGet, "/api/peers?scope=shared", "", token)
	if status != http.StatusOK {
		t.Fatalf("shared 状态码 = %d，响应 %v", status, doc)
	}
	peers, _ = doc["peers"].([]any)
	if len(peers) != 2 {
		t.Fatalf("shared 应是跨团队 2 条，实际 %v", peers)
	}
	if doc["scope"] != "shared" {
		t.Errorf("scope = %v，期望 shared", doc["scope"])
	}

	// 缺省 scope 等同 mine。
	status, _, doc = call(t, srv, http.MethodGet, "/api/peers", "", token)
	if status != http.StatusOK || doc["scope"] != "mine" {
		t.Fatalf("缺省 scope 应为 mine: %d %v", status, doc)
	}

	// 非法 scope → 400。
	status, _, doc = call(t, srv, http.MethodGet, "/api/peers?scope=team", "", token)
	if status != http.StatusBadRequest {
		t.Fatalf("非法 scope 状态码 = %d，响应 %v", status, doc)
	}

	// 未登录 401。
	status, _, _ = call(t, srv, http.MethodGet, "/api/peers", "", "")
	if status != http.StatusUnauthorized {
		t.Errorf("未登录状态码 = %d", status)
	}
}

// TestCompetitorsEndpoint 验证团队隔离、high 威胁优先，以及可空列输出 null。
func TestCompetitorsEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-cp"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	older := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	newer := older.Add(time.Hour)
	str := func(s string) *string { return &s }

	rows := []*model.Competitor{
		{ID: "cp-med", Company: "中威胁", ThreatLevel: str("medium"), OwnerID: userID, TeamID: teamID, UpdatedAt: &newer},
		{ID: "cp-high", Company: "高威胁", ThreatLevel: str("high"), OwnerID: userID, TeamID: teamID, UpdatedAt: &older},
		{ID: "cp-other", Company: "别队", ThreatLevel: str("high"), OwnerID: userID, TeamID: "team-cp-other", UpdatedAt: &newer},
	}
	for _, row := range rows {
		if err := app.DB.Create(row).Error; err != nil {
			t.Fatalf("写入竞争对手 %s: %v", row.ID, err)
		}
	}

	status, _, doc := call(t, srv, http.MethodGet, "/api/competitors", "", token)
	if status != http.StatusOK {
		t.Fatalf("状态码 = %d，响应 %v", status, doc)
	}
	list, _ := doc["competitors"].([]any)
	if len(list) != 2 {
		t.Fatalf("应返回同团队 2 条，实际 %v", list)
	}
	first, _ := list[0].(map[string]any)
	if first["id"] != "cp-high" {
		t.Fatalf("排序应 high 优先，实际首条 %v", first["id"])
	}
	if first["threatLevel"] != "high" {
		t.Errorf("threatLevel 映射不正确: %v", first)
	}
	// Node 不做兜底，NULL 输出 null。
	if v, ok := first["country"]; !ok || v != nil {
		t.Errorf("country 应为 null 且键存在: %v", first)
	}
}

// TestCaseStudiesEndpoint 验证团队隔离、published 优先，以及列改名 result_text→result。
func TestCaseStudiesEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-cs"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	older := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	newer := older.Add(time.Hour)
	str := func(s string) *string { return &s }

	rows := []*model.CaseStudy{
		{ID: "cs-draft", Title: "草稿", Status: str("draft"), OwnerID: userID, TeamID: teamID, UpdatedAt: &newer},
		{ID: "cs-pub", Title: "已发布", Status: str("published"), Result: str("翻倍"), OwnerID: userID, TeamID: teamID, UpdatedAt: &older},
		{ID: "cs-other", Title: "别队", Status: str("published"), OwnerID: userID, TeamID: "team-cs-other", UpdatedAt: &newer},
	}
	for _, row := range rows {
		if err := app.DB.Create(row).Error; err != nil {
			t.Fatalf("写入案例 %s: %v", row.ID, err)
		}
	}

	status, _, doc := call(t, srv, http.MethodGet, "/api/case-studies", "", token)
	if status != http.StatusOK {
		t.Fatalf("状态码 = %d，响应 %v", status, doc)
	}
	list, _ := doc["caseStudies"].([]any)
	if len(list) != 2 {
		t.Fatalf("应返回同团队 2 条，实际 %v", list)
	}
	first, _ := list[0].(map[string]any)
	if first["id"] != "cs-pub" {
		t.Fatalf("排序应 published 优先，实际首条 %v", first["id"])
	}
	if first["result"] != "翻倍" {
		t.Errorf("result_text 应映射为 result: %v", first)
	}
	if _, ok := first["result_text"]; ok {
		t.Errorf("不应出现库列名 result_text: %v", first)
	}
	if v, ok := first["customer"]; !ok || v != nil {
		t.Errorf("customer 应为 null 且键存在: %v", first)
	}
}
