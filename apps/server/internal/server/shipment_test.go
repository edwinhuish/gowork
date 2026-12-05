package server_test

import (
	"net/http"
	"testing"
	"time"

	"example.com/app/internal/model"
)

// TestShipmentsEndpoint 验证发货单列表：{shipments} 形状、管理看本团队 / 销售只看本人、
// updated_at 倒序、lastSyncedAt 空串键缺失、trackingEvents/items 恒数组。
func TestShipmentsEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-shipment"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}

	base := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	items := `[{"id":"it-1","productName":"灯","quantity":3}]`
	events := `[{"id":"ev-1","status":"in_transit","location":"上海"}]`
	emptySynced := ""
	synced := "2026-03-02T00:00:00.000Z"
	shipments := []model.Shipment{
		{ID: "sh-old", ShipmentNo: "S-OLD", CustomerName: "旧客户", OwnerID: userID, TeamID: teamID,
			Status: "", StatusSource: "", UpdatedAt: timePtr(base)},
		{ID: "sh-new", ShipmentNo: "S-NEW", CustomerName: "新客户", OwnerID: userID, TeamID: teamID,
			Status: "shipped", StatusSource: "carrier", LastSyncedAt: &synced,
			TrackingEvents: &events, Items: &items, UpdatedAt: timePtr(base.Add(2 * time.Hour))},
		// 同团队他人名下：admin 可见。
		{ID: "sh-colleague", ShipmentNo: "S-COL", CustomerName: "同事客户", OwnerID: "sales-sh", TeamID: teamID,
			LastSyncedAt: &emptySynced, UpdatedAt: timePtr(base.Add(time.Hour))},
		// 外部团队：不可见。
		{ID: "sh-other", ShipmentNo: "S-OTH", CustomerName: "外部", OwnerID: "someone-else", TeamID: "team-other",
			UpdatedAt: timePtr(base.Add(9 * time.Hour))},
	}
	if err := app.DB.Create(&model.User{
		ID: "sales-sh", Name: "钱七", Email: "salessh@example.com", PasswordHash: "x", Role: "sales", TeamID: teamID, Status: "active",
	}).Error; err != nil {
		t.Fatalf("写入同事: %v", err)
	}
	for i := range shipments {
		if err := app.DB.Create(&shipments[i]).Error; err != nil {
			t.Fatalf("写入发货单: %v", err)
		}
	}

	// admin 视角：本团队全部（3 条）。
	status, _, doc := call(t, srv, http.MethodGet, "/api/tools/shipments", "", token)
	if status != http.StatusOK {
		t.Fatalf("状态码 = %d，响应 %v", status, doc)
	}
	list, _ := doc["shipments"].([]any)
	if len(list) != 3 {
		t.Fatalf("shipments 应含本团队 3 条，实际 %v", list)
	}
	first, _ := list[0].(map[string]any)
	if first["id"] != "sh-new" {
		t.Errorf("shipments[0].id = %v，期望最新排前", first["id"])
	}
	// lastSyncedAt 有值原样；trackingEvents/items 解析成数组。
	if first["lastSyncedAt"] != synced {
		t.Errorf("lastSyncedAt = %v，期望 %s", first["lastSyncedAt"], synced)
	}
	if ev, _ := first["trackingEvents"].([]any); len(ev) != 1 {
		t.Errorf("trackingEvents 解析错误: %v", first["trackingEvents"])
	}
	if it, _ := first["items"].([]any); len(it) != 1 {
		t.Errorf("items 解析错误: %v", first["items"])
	}

	// sh-old：status/statusSource 回落 draft/local，无 trackingEvents 时为空数组。
	old := findShipment(list, "sh-old")
	if old == nil {
		t.Fatal("未找到 sh-old")
	}
	if old["status"] != "draft" || old["statusSource"] != "local" {
		t.Errorf("默认状态错误: %v/%v", old["status"], old["statusSource"])
	}
	if ev, _ := old["trackingEvents"].([]any); len(ev) != 0 {
		t.Errorf("空 trackingEvents 应为 []，实际 %v", old["trackingEvents"])
	}
	// lastSyncedAt 空串 → 键缺失（omitempty）。
	if _, ok := old["lastSyncedAt"]; ok {
		t.Errorf("空 lastSyncedAt 不应出现键，实际 %v", old["lastSyncedAt"])
	}
	// 同事那条 lastSyncedAt 也是空串 → 键缺失。
	col := findShipment(list, "sh-colleague")
	if _, ok := col["lastSyncedAt"]; ok {
		t.Errorf("空 lastSyncedAt 不应出现键（同事），实际 %v", col["lastSyncedAt"])
	}

	// 销售视角：把当前用户降为 sales 后重新登录，只看本人名下（sh-old / sh-new），
	// 同事的 sh-colleague 不可见（即便同团队）。
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("role", "sales").Error; err != nil {
		t.Fatalf("降级为 sales: %v", err)
	}
	salesToken, _ := login(t, srv, "admin@example.com", "admin123")
	status, _, sdoc := call(t, srv, http.MethodGet, "/api/tools/shipments", "", salesToken)
	if status != http.StatusOK {
		t.Fatalf("销售状态码 = %d", status)
	}
	slist, _ := sdoc["shipments"].([]any)
	if len(slist) != 2 {
		t.Fatalf("销售应只看本人 2 条，实际 %v", slist)
	}
	for _, it := range slist {
		if id := it.(map[string]any)["id"]; id != "sh-old" && id != "sh-new" {
			t.Errorf("销售看到了非本人发货单 %v", id)
		}
	}

	status, _, _ = call(t, srv, http.MethodGet, "/api/tools/shipments", "", "")
	if status != http.StatusUnauthorized {
		t.Errorf("未登录状态码 = %d", status)
	}
}

func findShipment(list []any, id string) map[string]any {
	for _, item := range list {
		m, _ := item.(map[string]any)
		if m["id"] == id {
			return m
		}
	}
	return nil
}
