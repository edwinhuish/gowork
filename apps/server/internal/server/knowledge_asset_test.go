package server_test

import (
	"net/http"
	"testing"
	"time"

	"example.com/app/internal/model"
)

// TestKnowledgeAssetsEndpoint 走真实 HTTP 链路验证知识库素材列表：
// {assets} 形状、canSeeKnowledgeAsset 可见性（含 team_id 为空时反查归属人团队）、
// 关联订单按订单可见性过滤、空表为 []、未登录 401。
func TestKnowledgeAssetsEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-kb"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}

	// 空表：必须是 []，不是 null。
	status, _, doc := call(t, srv, http.MethodGet, "/api/knowledge/assets", "", token)
	if status != http.StatusOK {
		t.Fatalf("空表状态码 = %d，响应 %v", status, doc)
	}
	empty, ok := doc["assets"].([]any)
	if !ok {
		t.Fatalf("assets 应为数组，实际 %T", doc["assets"])
	}
	if len(empty) != 0 {
		t.Fatalf("空表 assets 应为空数组，实际 %v", empty)
	}

	// 同团队同事：素材 team_id 为空或 "all" 时反查他的 team_id。
	if err := app.DB.Create(&model.User{
		ID: "sales-kb", Name: "孙七", Email: "saleskb@example.com", PasswordHash: "x",
		Role: "sales", TeamID: teamID, Status: "active",
	}).Error; err != nil {
		t.Fatalf("写入同事: %v", err)
	}
	// 外部团队同事：他的素材不该让本团队看到。
	if err := app.DB.Create(&model.User{
		ID: "sales-out", Name: "周八", Email: "salesout@example.com", PasswordHash: "x",
		Role: "sales", TeamID: "team-other", Status: "active",
	}).Error; err != nil {
		t.Fatalf("写入外部团队同事: %v", err)
	}

	base := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	assets := []model.KnowledgeAsset{
		// 1) 已发布 + 显式本团队：可见。默认值字段留空，验证兜底。
		{ID: "k-published", Title: "已发布资料", Status: strPtr("published"),
			OwnerID: "sales-kb", TeamID: strPtr(teamID), CreatedAt: base.Add(time.Hour)},
		// 2) 显式外部团队：不可见（即便已发布）。
		{ID: "k-other-team", Title: "外部团队资料", Status: strPtr("published"),
			OwnerID: "sales-kb", TeamID: strPtr("team-other"), CreatedAt: base.Add(2 * time.Hour)},
		// 3) 未发布 + 本人名下 + 空 team_id：canSeeOwner 本人可见。
		{ID: "k-own", Title: "本人草稿", Status: strPtr("draft"),
			OwnerID: userID, TeamID: strPtr("all"), CreatedAt: base.Add(3 * time.Hour)},
		// 4) 未发布 + 同团队同事 + team_id 为空：反查到同事团队，admin 同团队可见。
		{ID: "k-colleague", Title: "同事草稿", Status: strPtr("draft"),
			OwnerID: "sales-kb", TeamID: nil, CreatedAt: base.Add(4 * time.Hour)},
		// 5) 未发布 + 外部团队同事 + team_id 为空：反查到 team-other，不可见。
		{ID: "k-foreign", Title: "外部草稿", Status: strPtr("draft"),
			OwnerID: "sales-out", TeamID: nil, CreatedAt: base.Add(5 * time.Hour)},
		// 6) 未发布 + 归属人不存在 + team_id 为空：团队记为 "all"，不可见。
		{ID: "k-orphan", Title: "孤儿草稿", Status: strPtr("draft"),
			OwnerID: "nobody", TeamID: nil, CreatedAt: base.Add(6 * time.Hour)},
	}
	for i := range assets {
		if err := app.DB.Create(&assets[i]).Error; err != nil {
			t.Fatalf("写入素材 %s: %v", assets[i].ID, err)
		}
	}

	orders := []model.Order{
		{ID: "o-visible", OrderNo: "SO-001", CompanyOrderNo: "", Status: "pending",
			OwnerID: "sales-kb", TeamID: teamID},
		{ID: "o-foreign", OrderNo: "SO-002", CompanyOrderNo: "C-002", Status: "confirmed",
			OwnerID: "sales-out", TeamID: "team-other"},
	}
	for i := range orders {
		if err := app.DB.Create(&orders[i]).Error; err != nil {
			t.Fatalf("写入订单 %s: %v", orders[i].ID, err)
		}
	}
	files := []model.OrderFile{
		{ID: "f-1", OrderID: "o-visible", AssetID: "k-published", Kind: "contract"},
		{ID: "f-2", OrderID: "o-foreign", AssetID: "k-published", Kind: "invoice"},
		{ID: "f-3", OrderID: "o-visible", AssetID: "k-own", Kind: ""},
	}
	for i := range files {
		if err := app.DB.Create(&files[i]).Error; err != nil {
			t.Fatalf("写入订单附件 %s: %v", files[i].ID, err)
		}
	}

	status, _, doc = call(t, srv, http.MethodGet, "/api/knowledge/assets", "", token)
	if status != http.StatusOK {
		t.Fatalf("状态码 = %d，响应 %v", status, doc)
	}
	list, _ := doc["assets"].([]any)
	if len(list) != 3 {
		t.Fatalf("assets 应只含 3 条可见素材，实际 %d: %v", len(list), list)
	}
	// 顺序 created_at DESC：k-colleague(4h) > k-own(3h) > k-published(1h)。
	wantOrder := []string{"k-colleague", "k-own", "k-published"}
	byID := map[string]map[string]any{}
	for i, raw := range list {
		item, _ := raw.(map[string]any)
		if item["id"] != wantOrder[i] {
			t.Errorf("assets[%d].id = %v，期望 %s", i, item["id"], wantOrder[i])
		}
		id, _ := item["id"].(string)
		byID[id] = item
	}

	// 默认值：sourceType→legacy、fileType→other、tags→[]、accessCount→0、verified→false，
	// 字符串空值→""，无时间→缺键。
	published := byID["k-published"]
	if published["sourceType"] != "legacy" || published["fileType"] != "other" {
		t.Errorf("sourceType/fileType 默认值不符: %v/%v", published["sourceType"], published["fileType"])
	}
	if published["sourceUrl"] != "" || published["shareCode"] != "" ||
		published["description"] != "" || published["archivedReason"] != "" {
		t.Errorf("字符串空值应兜底为 \"\": %v", published)
	}
	if tags, ok := published["tags"].([]any); !ok || len(tags) != 0 {
		t.Errorf("tags 应为空数组，实际 %T %v", published["tags"], published["tags"])
	}
	if published["accessCount"] != float64(0) || published["verified"] != false {
		t.Errorf("accessCount/verified 默认值不符: %v/%v", published["accessCount"], published["verified"])
	}
	if _, ok := published["lastAccessedAt"]; ok {
		t.Errorf("无 lastAccessedAt 时不该出现该键: %v", published["lastAccessedAt"])
	}
	if _, ok := published["createdAt"].(string); !ok {
		t.Errorf("createdAt 应存在且为字符串: %v", published["createdAt"])
	}

	// 输出的 teamId 是库值兜底（Node row.team_id || "all"），不是反查后的团队：
	// 反查只用于可见性判断，k-colleague 的库值为空，因此输出 "all"。
	if byID["k-colleague"]["teamId"] != "all" {
		t.Errorf("k-colleague.teamId = %v，期望库值兜底为 all", byID["k-colleague"]["teamId"])
	}

	// 关联订单：只有本团队可见的 o-visible；外部团队的 o-foreign 被过滤掉。
	linked, _ := published["linkedOrders"].([]any)
	if len(linked) != 1 {
		t.Fatalf("k-published 关联订单应只剩 1 条可见，实际 %v", linked)
	}
	first, _ := linked[0].(map[string]any)
	if first["id"] != "o-visible" || first["orderNo"] != "SO-001" ||
		first["companyOrderNo"] != "" || first["status"] != "pending" || first["kind"] != "contract" {
		t.Errorf("关联订单字段不符: %v", first)
	}
	if published["linkedOrderCount"] != float64(1) {
		t.Errorf("linkedOrderCount = %v，期望 1", published["linkedOrderCount"])
	}
	// kind 为空时兜底为 ""（对齐 Node file.kind 原样透出）。
	if own, _ := byID["k-own"]["linkedOrders"].([]any); len(own) != 1 {
		t.Fatalf("k-own 关联订单应为 1 条，实际 %v", own)
	} else if m, _ := own[0].(map[string]any); m["kind"] != "" {
		t.Errorf("空 file_kind 应为 \"\"，实际 %v", m["kind"])
	}
	// 没有关联订单的素材：linkedOrders 为 []，计数 0。
	if colleague, _ := byID["k-colleague"]["linkedOrders"].([]any); len(colleague) != 0 {
		t.Errorf("k-colleague.linkedOrders 应为空数组，实际 %v", colleague)
	}
	if byID["k-colleague"]["linkedOrderCount"] != float64(0) {
		t.Errorf("k-colleague.linkedOrderCount 应为 0，实际 %v", byID["k-colleague"]["linkedOrderCount"])
	}

	// 未登录 401。
	status, _, _ = call(t, srv, http.MethodGet, "/api/knowledge/assets", "", "")
	if status != http.StatusUnauthorized {
		t.Errorf("未登录状态码 = %d，期望 401", status)
	}
}
