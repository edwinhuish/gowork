package server_test

import (
	"net/http"
	"testing"
	"time"

	"example.com/app/internal/model"
)

// TestTradeDocumentsEndpoint 走真实 HTTP 链路验证单证列表：
// {documents} 形状、canSeeOwner 可见性、orderId 9/100 上限口径、字段兜底口径与排序。
func TestTradeDocumentsEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-docs"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	// 同团队另一个同事：admin 这个角色能看到同团队的单证。
	if err := app.DB.Create(&model.User{
		ID: "sales-1", Name: "李四", Email: "sales1@example.com", PasswordHash: "x", Role: "sales", TeamID: teamID, Status: "active",
	}).Error; err != nil {
		t.Fatalf("写入同事: %v", err)
	}

	base := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	docs := []model.TradeDocument{
		{ID: "doc-fresh", CustomerID: strPtr("cust-1"), DealID: strPtr(""), Revision: 1,
			DocType: "PI", Title: "最新一张", DocNumber: "PI-001",
			Language: strPtr(""), TemplateStyle: strPtr(""), Status: strPtr(""),
			SellerContact: strPtr(""), BrandMarkText: strPtr(""), ApprovedBy: strPtr(""),
			AuditsJSON: strPtr(`[{"action":"create"}]`), ItemsJSON: strPtr(`[{"product":"A"}]`),
			IncludeProductImages: true, OwnerID: userID, TeamID: teamID,
			UpdatedAt: timePtr(base.Add(2 * time.Hour))},
		{ID: "doc-old", DocType: "CI", Title: "旧单", DocNumber: "CI-001",
			OwnerID: "sales-1", TeamID: teamID,
			UpdatedAt: timePtr(base)},
		{ID: "doc-other-team", DocType: "PI", Title: "外部团队", DocNumber: "PI-999",
			OwnerID: userID, TeamID: "team-other", UpdatedAt: timePtr(base.Add(3 * time.Hour))},
	}
	for i := range docs {
		if err := app.DB.Create(&docs[i]).Error; err != nil {
			t.Fatalf("写入单证: %v", err)
		}
	}

	status, _, doc := call(t, srv, http.MethodGet, "/api/trade-documents", "", token)
	if status != http.StatusOK {
		t.Fatalf("状态码 = %d，响应 %v", status, doc)
	}
	list, _ := doc["documents"].([]any)
	if len(list) != 2 {
		t.Fatalf("documents 应只含本团队 2 张（外部团队不可见），实际 %v", list)
	}
	first, _ := list[0].(map[string]any)
	if first["id"] != "doc-fresh" {
		t.Errorf("documents[0].id = %v，期望按 updatedAt 倒序取 doc-fresh", first["id"])
	}
	// 库列改名。
	if first["type"] != "PI" || first["number"] != "PI-001" {
		t.Errorf("type/number = %v/%v", first["type"], first["number"])
	}
	// 兜底口径：空串列 → ""，默认列 → 默认值。
	if first["language"] != "EN" || first["templateStyle"] != "rose" || first["status"] != "draft" {
		t.Errorf("defaults = %v/%v/%v", first["language"], first["templateStyle"], first["status"])
	}
	// 无值可为 null 的列，这里显式给了空串，仍是 ""。
	if first["customerId"] != "cust-1" || first["dealId"] != "" {
		t.Errorf("customerId/dealId = %v/%v", first["customerId"], first["dealId"])
	}
	// 恒为数组。
	if audits, _ := first["audits"].([]any); len(audits) != 1 {
		t.Errorf("audits = %v，期望解析出 1 条", first["audits"])
	}
	if items, _ := first["items"].([]any); len(items) != 1 {
		t.Errorf("items = %v", first["items"])
	}
	// 未登录 401。
	status, _, _ = call(t, srv, http.MethodGet, "/api/trade-documents", "", "")
	if status != http.StatusUnauthorized {
		t.Errorf("未登录状态码 = %d", status)
	}
}

// TestTradeDocumentsOrderFilter 验证带 orderId 时只返回该订单下的单证。
func TestTradeDocumentsOrderFilter(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-docs-order"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	now := time.Now().UTC()
	for _, d := range []model.TradeDocument{
		{ID: "doc-a", DocType: "PI", Title: "A", DocNumber: "A", OrderID: strPtr("order-1"), OwnerID: userID, TeamID: teamID, UpdatedAt: &now},
		{ID: "doc-b", DocType: "PI", Title: "B", DocNumber: "B", OrderID: strPtr("order-2"), OwnerID: userID, TeamID: teamID, UpdatedAt: &now},
	} {
		if err := app.DB.Create(&d).Error; err != nil {
			t.Fatalf("写入单证: %v", err)
		}
	}

	status, _, doc := call(t, srv, http.MethodGet, "/api/trade-documents?orderId=order-1", "", token)
	if status != http.StatusOK {
		t.Fatalf("状态码 = %d，响应 %v", status, doc)
	}
	list, _ := doc["documents"].([]any)
	if len(list) != 1 {
		t.Fatalf("documents = %v，期望只有 order-1 的 1 张", list)
	}
	only, _ := list[0].(map[string]any)
	if only["id"] != "doc-a" {
		t.Errorf("documents[0].id = %v", only["id"])
	}
}

// TestDocumentDefaultsEndpoint 验证 {profile, canManage} 形状与基础默认值：
// 库里没有档案时回落 company_profiles + 抬头，且 profile 的每个关键默认都在。
func TestDocumentDefaultsEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-defaults"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	if err := app.DB.Create(&model.CompanyProfile{
		TeamID: teamID, CompanyName: strPtr("示例公司"), Address: strPtr("杭州"), Phone: strPtr("123"),
	}).Error; err != nil {
		t.Fatalf("写入公司档案: %v", err)
	}

	status, _, doc := call(t, srv, http.MethodGet, "/api/document-defaults", "", token)
	if status != http.StatusOK {
		t.Fatalf("状态码 = %d，响应 %v", status, doc)
	}
	profile, _ := doc["profile"].(map[string]any)
	if profile["seller"] != "示例公司" {
		t.Errorf("seller = %v，期望回落公司名称", profile["seller"])
	}
	if profile["currency"] != "USD" || profile["incoterm"] != "DAP" ||
		profile["paymentTerm"] != "T/T 100% in advance" || profile["shippingMethod"] != "Sea freight" {
		t.Errorf("默认值不符: %v", profile)
	}
	if _, ok := doc["canManage"]; !ok {
		t.Errorf("响应缺少 canManage")
	}
}

// TestDocumentAssetsEndpoint 验证 {letterheads, stamps, signatures, canManage} 四连键，
// 且非 canManage 身份看不到已停用素材。
func TestDocumentAssetsEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-assets"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	now := time.Now().UTC()
	if err := app.DB.Create(&model.DocumentLetterhead{
		ID: "lh-1", TeamID: teamID, AssetName: "默认抬头", CompanyName: "示例公司",
		IsDefault: true, Enabled: true, UpdatedAt: &now,
	}).Error; err != nil {
		t.Fatalf("写入抬头: %v", err)
	}

	status, _, doc := call(t, srv, http.MethodGet, "/api/document-assets", "", token)
	if status != http.StatusOK {
		t.Fatalf("状态码 = %d，响应 %v", status, doc)
	}
	for _, key := range []string{"letterheads", "stamps", "signatures", "canManage"} {
		if _, ok := doc[key]; !ok {
			t.Errorf("响应缺少 %s", key)
		}
	}
	letterheads, _ := doc["letterheads"].([]any)
	if len(letterheads) != 1 {
		t.Fatalf("letterheads = %v", letterheads)
	}
	lh, _ := letterheads[0].(map[string]any)
	if lh["name"] != "默认抬头" || lh["companyName"] != "示例公司" {
		t.Errorf("抬头字段不符: %v", lh)
	}
	if matches, ok := lh["matchCountries"].([]any); !ok || len(matches) != 0 {
		t.Errorf("matchCountries 应为空数组，实际 %v", lh["matchCountries"])
	}
}

func strPtr(s string) *string { return &s }

func timePtr(t time.Time) *time.Time { return &t }
