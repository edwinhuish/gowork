package server_test

import (
	"net/http"
	"testing"
	"time"

	"example.com/app/internal/model"
)

// TestDealsEndpoint 走真实 HTTP 链路验证商机列表：{deals, events} 形状、
// 事件只涵盖可见商机、operatorName 补齐与缺省、金额类型推导、未登录 401。
func TestDealsEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-deals"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	// 另一个操作人（事件里用来验证 operatorName）。
	if err := app.DB.Create(&model.User{
		ID: "op-1", Name: "张三", Email: "op1@example.com", PasswordHash: "x", Role: "sales", TeamID: teamID, Status: "active",
	}).Error; err != nil {
		t.Fatalf("写入操作人: %v", err)
	}

	base := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	if err := app.DB.Create(&model.Deal{
		ID: "deal-t1", CustomerID: "cust-1", Title: "翻新订单", Stage: "已报价",
		Product: "PE 膜", Quantity: 100, UnitPrice: 12.5,
		ItemsJSON: `[{"product":"PE 膜","quantity":100,"unitPrice":12.5},{"product":""}]`,
		Amount:    1250, OwnerID: userID, TeamID: teamID,
		UpdatedAt: base,
	}).Error; err != nil {
		t.Fatalf("写入商机: %v", err)
	}
	if err := app.DB.Create(&model.DealEvent{
		ID: "ev-1", DealID: "deal-t1", Type: "note", Content: "首次沟通", OperatorID: "op-1", CreatedAt: base,
	}).Error; err != nil {
		t.Fatalf("写入事件: %v", err)
	}
	// 团队外商机 + 其事件：不应出现。
	if err := app.DB.Create(&model.Deal{
		ID: "deal-other", CustomerID: "cust-9", Title: "外部", Stage: "询盘",
		OwnerID: "someone", TeamID: "team-other", UpdatedAt: base,
	}).Error; err != nil {
		t.Fatalf("写入外部商机: %v", err)
	}
	if err := app.DB.Create(&model.DealEvent{
		ID: "ev-other", DealID: "deal-other", Type: "note", OperatorID: "op-1", CreatedAt: base,
	}).Error; err != nil {
		t.Fatalf("写入外部事件: %v", err)
	}

	status, _, doc := call(t, srv, http.MethodGet, "/api/deals", "", token)
	if status != http.StatusOK {
		t.Fatalf("状态码 = %d，响应 %v", status, doc)
	}

	deals, _ := doc["deals"].([]any)
	if len(deals) != 1 {
		t.Fatalf("deals = %v", deals)
	}
	d, _ := deals[0].(map[string]any)
	if d["id"] != "deal-t1" {
		t.Errorf("deal id = %v", d["id"])
	}
	if d["amountType"] != "quoted" {
		t.Errorf("amountType = %v，期望 quoted（已报价阶段推导）", d["amountType"])
	}
	if d["currency"] != "USD" {
		t.Errorf("currency = %v，期望 USD 兜底", d["currency"])
	}
	items, _ := d["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("items 应过滤空 product 项后为 1，实际 %v", items)
	}
	item, _ := items[0].(map[string]any)
	if item["id"] != "deal_item_1" {
		t.Errorf("items[0].id = %v，期望兜底 deal_item_1", item["id"])
	}

	events, _ := doc["events"].([]any)
	if len(events) != 1 {
		t.Fatalf("events 应只含可见商机的事件，实际 %v", events)
	}
	e, _ := events[0].(map[string]any)
	if e["id"] != "ev-1" || e["operatorName"] != "张三" {
		t.Errorf("event = %v，期望 ev-1 且 operatorName=张三", e)
	}

	// 未登录 401。
	status, _, _ = call(t, srv, http.MethodGet, "/api/deals", "", "")
	if status != http.StatusUnauthorized {
		t.Errorf("未登录状态码 = %d", status)
	}
}

// TestDealsEndpointOperatorFallback 验证无对应用户时 operatorName 回退「未知操作人」。
func TestDealsEndpointOperatorFallback(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-deal-fallback"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	now := time.Now().UTC()
	if err := app.DB.Create(&model.Deal{
		ID: "deal-x", CustomerID: "cust-x", Title: "X", Stage: "询盘",
		OwnerID: userID, TeamID: teamID, UpdatedAt: now,
	}).Error; err != nil {
		t.Fatalf("写入商机: %v", err)
	}
	if err := app.DB.Create(&model.DealEvent{
		ID: "ev-ghost", DealID: "deal-x", Type: "note", OperatorID: "missing-user", CreatedAt: now,
	}).Error; err != nil {
		t.Fatalf("写入事件: %v", err)
	}

	status, _, doc := call(t, srv, http.MethodGet, "/api/deals", "", token)
	if status != http.StatusOK {
		t.Fatalf("状态码 = %d，响应 %v", status, doc)
	}
	events, _ := doc["events"].([]any)
	if len(events) != 1 {
		t.Fatalf("events = %v", events)
	}
	e, _ := events[0].(map[string]any)
	if e["operatorName"] != "未知操作人" {
		t.Errorf("operatorName = %v，期望「未知操作人」", e["operatorName"])
	}
	if e["operatorId"] != "missing-user" {
		t.Errorf("operatorId = %v", e["operatorId"])
	}
}
