package server_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"example.com/app/internal/model"
)

// intPtr 仅本文件使用：置信度是 *int。
func intPtr(i int) *int { return &i }

// TestWebsiteOpportunitiesEndpoint 走真实 HTTP 链路验证网站商机列表：
// {opportunities} 形状、canSeeOwner 可见性、默认值、JSON 块透传、派生 searchReport 与发信资格灯。
func TestWebsiteOpportunitiesEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-site"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}

	// 空表必须是 []，不是 null。
	status, _, doc := call(t, srv, http.MethodGet, "/api/tools/website-opportunities", "", token)
	if status != http.StatusOK {
		t.Fatalf("空表状态码 = %d，响应 %v", status, doc)
	}
	if list, ok := doc["opportunities"].([]any); !ok || len(list) != 0 {
		t.Fatalf("空表 opportunities 应为 []，实际 %v", doc["opportunities"])
	}

	if err := app.DB.Create(&model.User{
		ID: "sales-s", Name: "孙七", Email: "saless@example.com", PasswordHash: "x",
		Role: "sales", TeamID: teamID, Status: "active",
	}).Error; err != nil {
		t.Fatalf("写入同事: %v", err)
	}

	base := time.Date(2026, 5, 1, 8, 0, 0, 0, time.UTC)
	evidence := `[{"providerId":"customs","officialWebsite":"https://acme.example","sourceUrl":"https://acme.example/about","evidenceSummary":"官网自述","matchedFields":["company","website"],"sourceLevel":"official"}]`
	contacts := `[{"kind":"company","name":"ACME","emails":["buyer@acme.example"]}]`

	rows := []model.WebsiteOpportunity{
		// 本人名下、字段齐全：默认值不生效，JSON 块原样透传。
		{
			ID: "w-full", Company: "ACME", OwnerID: userID, TeamID: teamID,
			Status: strPtr("contactable"), ContactInfo: strPtr("buyer@acme.example"),
			ParseMode: strPtr("ai"), OutreachState: strPtr("awaiting_reply"),
			SourceEvidenceJSON: &evidence, ExtractedContactsJSON: &contacts,
			Confidence: intPtr(88), CreatedAt: base,
		},
		// 同团队同事名下：admin 可见；可空列全空，验证默认值。
		{ID: "w-defaults", Company: "Beta", OwnerID: "sales-s", TeamID: teamID, CreatedAt: base.Add(time.Hour)},
		// 外部团队：不可见。
		{ID: "w-other", Company: "Gamma", OwnerID: userID, TeamID: "team-other", CreatedAt: base.Add(2 * time.Hour)},
		// 已转线索：发信灯为 blocked。
		{ID: "w-synced", Company: "Delta", OwnerID: userID, TeamID: teamID,
			Status: strPtr("synced"), ContactInfo: strPtr("sales@delta.example"), CreatedAt: base.Add(3 * time.Hour)},
	}
	for i := range rows {
		if err := app.DB.Create(&rows[i]).Error; err != nil {
			t.Fatalf("写入网站商机: %v", err)
		}
	}

	status, _, doc = call(t, srv, http.MethodGet, "/api/tools/website-opportunities", "", token)
	if status != http.StatusOK {
		t.Fatalf("状态码 = %d，响应 %v", status, doc)
	}
	list, _ := doc["opportunities"].([]any)
	if len(list) != 3 {
		t.Fatalf("应返回本团队 3 条（外部团队不可见），实际 %d 条: %v", len(list), list)
	}
	// created_at DESC：w-synced → w-defaults → w-full。
	order := []string{}
	for _, raw := range list {
		item, _ := raw.(map[string]any)
		order = append(order, item["id"].(string))
	}
	want := []string{"w-synced", "w-defaults", "w-full"}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("顺序应为 created_at DESC %v，实际 %v", want, order)
		}
	}

	byID := map[string]map[string]any{}
	for _, raw := range list {
		item, _ := raw.(map[string]any)
		byID[item["id"].(string)] = item
	}

	full := byID["w-full"]
	if full["parseMode"] != "ai" || full["outreachState"] != "awaiting_reply" {
		t.Errorf("显式值应保留: %v", full)
	}
	if full["confidence"] != float64(88) {
		t.Errorf("confidence = %v，期望 88", full["confidence"])
	}
	// JSON 块原样透传：内容不被 Go 重建。
	if ev, _ := full["sourceEvidence"].([]any); len(ev) != 1 {
		t.Errorf("sourceEvidence 应原样透传 1 条，实际 %v", full["sourceEvidence"])
	}
	if c, _ := full["extractedContacts"].([]any); len(c) != 1 {
		t.Errorf("extractedContacts 应原样透传 1 条，实际 %v", full["extractedContacts"])
	}
	// 库里没有 search_report_json：按证据块派生，不能缺键。
	if _, ok := full["searchReport"]; !ok {
		t.Errorf("searchReport 应派生而不是缺键: %v", full)
	}
	if full["researchRunning"] != false {
		t.Errorf("researchRunning 应恒为 false（降级），实际 %v", full["researchRunning"])
	}
	if e, ok := full["emailEligibility"].(map[string]any); !ok || e["state"] != "ready" {
		t.Errorf("有邮箱且未同步应可发信，实际 %v", full["emailEligibility"])
	}

	dflt := byID["w-defaults"]
	if dflt["ownerId"] != "sales-s" || dflt["teamId"] != teamID {
		t.Errorf("ownerId/teamId 应原样输出（前端据此判断本人），实际 %v/%v", dflt["ownerId"], dflt["teamId"])
	}
	if dflt["lastDevelopmentEmailAt"] != "" || dflt["verifiedAt"] != "" {
		t.Errorf("空时间应兜底为 \"\"，实际 %v/%v", dflt["lastDevelopmentEmailAt"], dflt["verifiedAt"])
	}
	if dflt["parseMode"] != "rule" || dflt["outreachState"] != "uncontacted" {
		t.Errorf("默认值应为 rule/uncontacted，实际 %v/%v", dflt["parseMode"], dflt["outreachState"])
	}
	if dflt["coverageReasonCode"] != "" || dflt["excludedReason"] != "" || dflt["nextFollowAt"] != "" {
		t.Errorf("字符串空列应兜底为 \"\"，实际 %v", dflt)
	}
	if dflt["openCount"] != float64(0) || dflt["clickCount"] != float64(0) {
		t.Errorf("计数空列应兜底 0，实际 %v/%v", dflt["openCount"], dflt["clickCount"])
	}
	if dflt["createdAt"] != "2026-05-01T09:00:00.000Z" {
		t.Errorf("createdAt 形状不符（期望 ISO 毫秒 UTC），实际 %v", dflt["createdAt"])
	}
	for _, key := range []string{"sourceEvidence", "extractedContacts", "contactEnrichmentAttempts",
		"invalidContactChannels", "websiteProbeAttempts", "websiteDiscoveryAttempts", "identityBootstrapAttempts"} {
		arr, ok := dflt[key].([]any)
		if !ok || len(arr) != 0 {
			t.Errorf("%s 空值应为 []，实际 %v", key, dflt[key])
		}
	}
	// 无值可省略的键：verificationReport / scorecard / verification 等由 `|| undefined` 省略。
	// searchReport 例外——它总是派生，所以应当存在。
	for _, key := range []string{"verificationReport", "scorecard", "customerId", "dealId", "leadId", "confidence"} {
		if _, ok := dflt[key]; ok {
			t.Errorf("%s 无值时应缺键，实际 %v", key, dflt[key])
		}
	}
	if _, ok := dflt["searchReport"]; !ok {
		t.Errorf("searchReport 应始终存在（派生），实际 %v", dflt)
	}
	if e, ok := dflt["emailEligibility"].(map[string]any); !ok || e["state"] != "missing_email" {
		t.Errorf("无邮箱应为 missing_email，实际 %v", dflt["emailEligibility"])
	}

	synced := byID["w-synced"]
	if e, ok := synced["emailEligibility"].(map[string]any); !ok || e["state"] != "blocked" {
		t.Errorf("已转线索应为 blocked，实际 %v", synced["emailEligibility"])
	}

	// 未登录 401。
	status, _, _ = call(t, srv, http.MethodGet, "/api/tools/website-opportunities", "", "")
	if status != http.StatusUnauthorized {
		t.Errorf("未登录状态码 = %d，期望 401", status)
	}
}

// TestWebsiteOpportunitySearchReport 校验派生 searchReport 的关键分支（无证据 / 有官方来源）。
func TestWebsiteOpportunitySearchReport(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	evidence := `[{"providerId":"customs","sourceUrl":"https://acme.example","evidenceSummary":"官网自述","matchedFields":["company"],"sourceLevel":"official"}]`
	row := model.WebsiteOpportunity{
		ID: "w-report", Company: "ACME", OwnerID: userID, TeamID: "",
		SourceEvidenceJSON: &evidence, CreatedAt: time.Now().UTC(),
	}
	if err := app.DB.Create(&row).Error; err != nil {
		t.Fatalf("写入网站商机: %v", err)
	}

	status, _, doc := call(t, srv, http.MethodGet, "/api/tools/website-opportunities", "", token)
	if status != http.StatusOK {
		t.Fatalf("状态码 = %d，响应 %v", status, doc)
	}
	list, _ := doc["opportunities"].([]any)
	if len(list) != 1 {
		t.Fatalf("应返回 1 条，实际 %v", list)
	}
	item, _ := list[0].(map[string]any)
	report, ok := item["searchReport"].(map[string]any)
	if !ok {
		t.Fatalf("searchReport 缺失: %v", item)
	}
	if report["sourceAuthenticity"] != "official_confirmed" {
		t.Errorf("有官方来源应为 official_confirmed，实际 %v", report["sourceAuthenticity"])
	}
	checked, _ := report["checkedSources"].([]any)
	if len(checked) != 1 {
		t.Fatalf("checkedSources 应有 1 条，实际 %v", report["checkedSources"])
	}
	first, _ := checked[0].(map[string]any)
	if first["url"] != "https://acme.example" {
		t.Errorf("url 应原样保留，实际 %v", first["url"])
	}
	// 序列化后再解一次，确保 reports 的 summary 是合法 JSON 字符串。
	if _, ok := report["summary"].(string); !ok {
		t.Errorf("summary 应为字符串，实际 %T", report["summary"])
	}
	raw, _ := json.Marshal(report)
	if !json.Valid(raw) {
		t.Errorf("searchReport 不是合法 JSON: %s", raw)
	}
}
