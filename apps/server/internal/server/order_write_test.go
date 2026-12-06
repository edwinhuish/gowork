package server_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"example.com/app/internal/bootstrap"
	"example.com/app/internal/model"
)

// seedOrderTeam 建一个独立团队并把登录用户挪进去，返回 (srv, app, token, ownerID, teamID)。
func seedOrderTeam(t *testing.T, suffix string) (*httptest.Server, *bootstrap.App, string, string, string) {
	t.Helper()
	srv, app := newTestApp(t, devConfigYAML(t))
	t.Cleanup(func() { srv.Close() })
	token, userID := login(t, srv, "admin@example.com", "admin123")
	teamID := "team-order-write-" + suffix
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	return srv, app, token, userID, teamID
}

// seedOrder 直接写一条订单，返回订单 id。
func seedOrder(t *testing.T, app *bootstrap.App, id string, owner, teamID, status string, mutate func(*model.Order)) {
	t.Helper()
	order := &model.Order{
		ID: id, OrderNo: "GJ-SO-TEST-" + id, Status: status,
		Currency: "USD", Amount: 100, Incoterm: "FOB", PaymentTerm: "T/T",
		OwnerID: owner, TeamID: teamID, CreatedAt: time.Now().UTC(),
	}
	if mutate != nil {
		mutate(order)
	}
	if err := app.DB.Create(order).Error; err != nil {
		t.Fatalf("写入订单: %v", err)
	}
}

// seedOrderItem 直接写一条订单明细。
func seedOrderItem(t *testing.T, app *bootstrap.App, id, orderID string, qty, shippedQty float64) {
	t.Helper()
	item := &model.OrderItem{
		ID: id, OrderID: orderID, LineNo: 10, Name: "货品", Quantity: qty,
		UnitPrice: 10, ShippedQty: shippedQty,
	}
	if err := app.DB.Create(item).Error; err != nil {
		t.Fatalf("写入订单明细: %v", err)
	}
}

// TestOrderCreateDefaultsAndAmount 验证 POST /api/orders：缺省状态 pending、
// 货币 USD、金额按明细求和、单号前缀 GJ-SO-、splitSeq 缺省 1。
func TestOrderCreateDefaultsAndAmount(t *testing.T) {
	srv, _, token, owner, _ := seedOrderTeam(t, "create")

	body := `{"items":[{"name":"货品A","quantity":2,"unitPrice":10.5},{"name":"货品B","quantity":1,"unitPrice":3.45}]}`
	status, _, doc := call(t, srv, http.MethodPost, "/api/orders", body, token)
	if status != http.StatusOK {
		t.Fatalf("创建状态码 = %d，响应 %v", status, doc)
	}
	order, _ := doc["order"].(map[string]any)
	if order["status"] != "pending" || order["currency"] != "USD" {
		t.Errorf("缺省值有误: %v", order)
	}
	if order["ownerId"] != owner || order["source"] != "manual" {
		t.Errorf("归属与来源有误: %v", order)
	}
	if amount, _ := order["amount"].(float64); amount != 24.45 {
		t.Errorf("金额 = %v，期望 24.45", amount)
	}
	orderNo, _ := order["orderNo"].(string)
	if len(orderNo) < 6 || orderNo[:6] != "GJ-SO-" {
		t.Errorf("单号 = %s，期望 GJ-SO- 前缀", orderNo)
	}
	if splitSeq, _ := order["splitSeq"].(float64); splitSeq != 1 {
		t.Errorf("splitSeq = %v，期望 1", splitSeq)
	}
	items, _ := order["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("明细条数 = %d，期望 2", len(items))
	}
	first, _ := items[0].(map[string]any)
	if lineNo, _ := first["lineNo"].(float64); lineNo != 10 {
		t.Errorf("首条 lineNo = %v，期望 10", lineNo)
	}
}

// TestOrderCreateValidation 验证明细缺失或非法 → 400。
func TestOrderCreateValidation(t *testing.T) {
	srv, _, token, _, _ := seedOrderTeam(t, "valid")

	status, _, doc := call(t, srv, http.MethodPost, "/api/orders", `{}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("无明细状态码 = %d，响应 %v", status, doc)
	}
	status, _, doc = call(t, srv, http.MethodPost, "/api/orders",
		`{"items":[{"name":"","quantity":0,"unitPrice":1}]}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("非法明细状态码 = %d，响应 %v", status, doc)
	}
}

// TestOrderUpdateLocks 验证 PATCH：404、编辑字段生效、
// shipped 后改明细 409、有发货记录改明细 409。
func TestOrderUpdateLocks(t *testing.T) {
	srv, app, token, owner, teamID := seedOrderTeam(t, "update")

	status, _, doc := call(t, srv, http.MethodPatch, "/api/orders/nope", `{"remark":"x"}`, token)
	if status != http.StatusNotFound || doc["message"] != "订单不存在或无权查看" {
		t.Errorf("404 状态码 = %d，响应 %v", status, doc)
	}
	seedOrder(t, app, "ord-a", owner, teamID, "pending", nil)
	seedOrderItem(t, app, "oi-a1", "ord-a", 2, 0)
	status, _, doc = call(t, srv, http.MethodPatch, "/api/orders/ord-a",
		`{"buyerPoNo":"PO-1","items":[{"name":"新货","quantity":3,"unitPrice":5}]}`, token)
	if status != http.StatusOK {
		t.Fatalf("编辑状态码 = %d，响应 %v", status, doc)
	}
	order, _ := doc["order"].(map[string]any)
	if order["buyerPoNo"] != "PO-1" {
		t.Errorf("buyerPoNo 未更新: %v", order)
	}
	if amount, _ := order["amount"].(float64); amount != 15 {
		t.Errorf("金额应随明细重算 = %v，期望 15", amount)
	}

	// shipped 后改明细 → 409。
	seedOrder(t, app, "ord-b", owner, teamID, "shipped", nil)
	status, _, doc = call(t, srv, http.MethodPatch, "/api/orders/ord-b",
		`{"items":[{"name":"x","quantity":1,"unitPrice":1}]}`, token)
	if status != http.StatusConflict || doc["message"] != "已发货及之后的订单只能修改单号与备注" {
		t.Errorf("shipped 锁定状态码 = %d，响应 %v", status, doc)
	}
	// shipped 但只改备注 → 放行。
	status, _, doc = call(t, srv, http.MethodPatch, "/api/orders/ord-b", `{"remark":"ok"}`, token)
	if status != http.StatusOK {
		t.Errorf("shipped 改备注状态码 = %d，响应 %v", status, doc)
	}

	// 明细有发货数量 → 409。
	seedOrder(t, app, "ord-c", owner, teamID, "confirmed", nil)
	seedOrderItem(t, app, "oi-c1", "ord-c", 2, 1)
	status, _, doc = call(t, srv, http.MethodPatch, "/api/orders/ord-c",
		`{"items":[{"name":"x","quantity":1,"unitPrice":1}]}`, token)
	if status != http.StatusConflict || doc["message"] != "已有发货记录，不能修改明细数量" {
		t.Errorf("发货记录锁定状态码 = %d，响应 %v", status, doc)
	}
}

// TestOrderStatusForward 验证 confirmed 校验（缺 incoterm/明细 400）、
// in_production 未要求生产 400、shipped 手工 400、推进成功回 {order,event}。
func TestOrderStatusForward(t *testing.T) {
	srv, app, token, owner, teamID := seedOrderTeam(t, "forward")

	seedOrder(t, app, "ord-s1", owner, teamID, "pending", nil)
	// 缺 incoterm → 400。
	if err := app.DB.Model(&model.Order{}).Where("id = ?", "ord-s1").
		Update("incoterm", "").Error; err != nil {
		t.Fatalf("清 incoterm: %v", err)
	}
	status, _, doc := call(t, srv, http.MethodPost, "/api/orders/ord-s1/status",
		`{"toStatus":"confirmed"}`, token)
	if status != http.StatusBadRequest || doc["message"] != "确认前必须补全 Incoterm 与付款条件" {
		t.Errorf("缺 incoterm 状态码 = %d，响应 %v", status, doc)
	}
	// 补齐 incoterm/paymentTerm 但无明细 → 400「订单没有明细，不能确认」。
	if err := app.DB.Model(&model.Order{}).Where("id = ?", "ord-s1").
		Update("incoterm", "FOB").Error; err != nil {
		t.Fatalf("补 incoterm: %v", err)
	}
	status, _, doc = call(t, srv, http.MethodPost, "/api/orders/ord-s1/status",
		`{"toStatus":"confirmed"}`, token)
	if status != http.StatusBadRequest || doc["message"] != "订单没有明细，不能确认" {
		t.Errorf("缺明细状态码 = %d，响应 %v", status, doc)
	}
	// 补明细 → 推进成功。
	seedOrderItem(t, app, "oi-s1", "ord-s1", 2, 0)
	status, _, doc = call(t, srv, http.MethodPost, "/api/orders/ord-s1/status",
		`{"toStatus":"confirmed"}`, token)
	if status != http.StatusOK {
		t.Fatalf("确认状态码 = %d，响应 %v", status, doc)
	}
	order, _ := doc["order"].(map[string]any)
	if order["status"] != "confirmed" {
		t.Errorf("状态 = %v，期望 confirmed", order["status"])
	}
	event, _ := doc["event"].(map[string]any)
	if event["type"] != "status" {
		t.Errorf("事件类型 = %v，期望 status", event["type"])
	}
	if order["confirmedAt"] == nil || order["confirmedAt"] == "" {
		t.Errorf("confirmedAt 未写入: %v", order)
	}

	// in_production 未要求生产 → 400。
	status, _, doc = call(t, srv, http.MethodPost, "/api/orders/ord-s1/status",
		`{"toStatus":"in_production"}`, token)
	if status != http.StatusBadRequest || doc["message"] != "该订单未标记需要生产，无需进入生产中" {
		t.Errorf("未要求生产状态码 = %d，响应 %v", status, doc)
	}

	// shipped 手工 → 400。
	seedOrder(t, app, "ord-s2", owner, teamID, "ready_to_ship", nil)
	status, _, doc = call(t, srv, http.MethodPost, "/api/orders/ord-s2/status",
		`{"toStatus":"shipped"}`, token)
	if status != http.StatusBadRequest || doc["message"] != "「已发货」由发货单回写，不能手工设置；请先创建发货单" {
		t.Errorf("shipped 手工状态码 = %d，响应 %v", status, doc)
	}
}

// TestOrderStatusBackward 验证回退：无 override 权限 403、缺 reason 400、
// 同状态 409、终态 409、回退成功清时间戳。
func TestOrderStatusBackward(t *testing.T) {
	srv, app, token, owner, teamID := seedOrderTeam(t, "backward")

	shipped := time.Now().UTC().Format("2006-01-02T15:04:05.000Z07:00")
	seedOrder(t, app, "ord-b1", owner, teamID, "delivered", func(o *model.Order) {
		o.ShippedAt = shipped
		o.DeliveredAt = shipped
		o.ConfirmedAt = shipped
	})

	// 回退缺 override 权限：admin 有 order.status.override；这里的登录用户是 admin。
	// 先验证缺 reason（Node 顺序：check 失败先回 400，needsOverride 之后才查权限）。
	status, _, doc := call(t, srv, http.MethodPost, "/api/orders/ord-b1/status",
		`{"toStatus":"confirmed","reason":""}`, token)
	if status != http.StatusBadRequest || doc["message"] != "状态回退必须填写原因" {
		t.Errorf("缺 reason 状态码 = %d，响应 %v", status, doc)
	}

	// 同状态 → 409。
	status, _, doc = call(t, srv, http.MethodPost, "/api/orders/ord-b1/status",
		`{"toStatus":"delivered"}`, token)
	if status != http.StatusConflict || doc["message"] != "订单已处于该状态" {
		t.Errorf("同状态状态码 = %d，响应 %v", status, doc)
	}

	// 回退成功 → confirmedAt 保留、deliveredAt/shippedAt 清空。
	status, _, doc = call(t, srv, http.MethodPost, "/api/orders/ord-b1/status",
		`{"toStatus":"confirmed","reason":"客户改期"}`, token)
	if status != http.StatusOK {
		t.Fatalf("回退状态码 = %d，响应 %v", status, doc)
	}
	order, _ := doc["order"].(map[string]any)
	if order["status"] != "confirmed" {
		t.Errorf("状态 = %v，期望 confirmed", order["status"])
	}
	if order["deliveredAt"] != nil && order["deliveredAt"] != "" {
		t.Errorf("deliveredAt 应被清空: %v", order["deliveredAt"])
	}
	if order["shippedAt"] != nil && order["shippedAt"] != "" {
		t.Errorf("shippedAt 应被清空: %v", order["shippedAt"])
	}
	if order["confirmedAt"] == "" {
		t.Errorf("confirmedAt 不应被清空")
	}

	// 终态 → 409。
	seedOrder(t, app, "ord-b2", owner, teamID, "cancelled", nil)
	status, _, doc = call(t, srv, http.MethodPost, "/api/orders/ord-b2/status",
		`{"toStatus":"pending","reason":"x"}`, token)
	if status != http.StatusConflict || doc["message"] != "终态订单不能再变更状态" {
		t.Errorf("终态状态码 = %d，响应 %v", status, doc)
	}
}

// TestOrderStatusCancelled 验证取消：缺 reason 400、已发货缺 secondConfirm 409、
// secondConfirm 放行写 cancelReason。
func TestOrderStatusCancelled(t *testing.T) {
	srv, app, token, owner, teamID := seedOrderTeam(t, "cancel")

	seedOrder(t, app, "ord-cx", owner, teamID, "pending", nil)
	status, _, doc := call(t, srv, http.MethodPost, "/api/orders/ord-cx/status",
		`{"toStatus":"cancelled"}`, token)
	if status != http.StatusBadRequest || doc["message"] != "取消订单必须填写原因" {
		t.Errorf("缺 reason 状态码 = %d，响应 %v", status, doc)
	}

	seedOrder(t, app, "ord-cy", owner, teamID, "delivered", func(o *model.Order) {
		o.ShippedAt = "2026-01-01T00:00:00.000Z"
	})
	status, _, doc = call(t, srv, http.MethodPost, "/api/orders/ord-cy/status",
		`{"toStatus":"cancelled","reason":"不要了"}`, token)
	if status != http.StatusConflict || doc["message"] != "已发货订单取消需要二次确认" {
		t.Errorf("缺 secondConfirm 状态码 = %d，响应 %v", status, doc)
	}
	status, _, doc = call(t, srv, http.MethodPost, "/api/orders/ord-cy/status",
		`{"toStatus":"cancelled","reason":"不要了","secondConfirm":true}`, token)
	if status != http.StatusOK {
		t.Fatalf("secondConfirm 取消状态码 = %d，响应 %v", status, doc)
	}
	order, _ := doc["order"].(map[string]any)
	if order["status"] != "cancelled" || order["cancelReason"] != "不要了" {
		t.Errorf("取消结果有误: %v", order)
	}
}

// TestOrderStatusOverridePermission 验证 sales 无 order.status.override 权限时回退 403。
func TestOrderStatusOverridePermission(t *testing.T) {
	srv, app, adminToken, owner, teamID := seedOrderTeam(t, "perm")

	// 造一个 sales 账号，挂同团队同负责人。sales 的 legacy 权限没有 order.status.override。
	salesEmail := "order-sales-" + fmt.Sprint(time.Now().UnixNano()) + "@example.com"
	if err := app.DB.Create(&model.User{
		ID: "user-order-sales", Email: salesEmail, Name: "订单销售",
		PasswordHash: passwordHash(t, "sales123"), Role: "sales",
		TeamID: teamID, Status: "active", CreatedAt: time.Now().UTC(),
	}).Error; err != nil {
		t.Fatalf("创建 sales 账号: %v", err)
	}
	salesToken, salesID := login(t, srv, salesEmail, "sales123")

	seedOrder(t, app, "ord-p1", salesID, teamID, "confirmed", nil)
	seedOrderItem(t, app, "oi-p1", "ord-p1", 2, 0)

	// sales 本人订单，回退 → 403「该操作需要主管权限（订单状态回退/强推）」。
	status, _, doc := call(t, srv, http.MethodPost, "/api/orders/ord-p1/status",
		`{"toStatus":"pending","reason":"客户撤回"}`, salesToken)
	if status != http.StatusForbidden || doc["message"] != "该操作需要主管权限（订单状态回退/强推）" {
		t.Errorf("sales 回退状态码 = %d，响应 %v", status, doc)
	}

	// admin 的订单 sales 不可见 → 404。
	seedOrder(t, app, "ord-p2", owner, teamID, "pending", nil)
	_ = adminToken
	_ = salesID
	status, _, doc = call(t, srv, http.MethodGet, "/api/orders/ord-p2", "", salesToken)
	// owner 是 admin 本人，sales 同团队但 canSeeOwner(sales) 只看本人 → 404。
	if status != http.StatusNotFound || doc["message"] != "订单不存在或无权查看" {
		t.Errorf("sales 越权读状态码 = %d，响应 %v", status, doc)
	}
}

// TestOrderNotesAndFiles 验证 notes 201 事件、files 关联 404/409/PATCH/DELETE。
func TestOrderNotesAndFiles(t *testing.T) {
	srv, app, token, owner, teamID := seedOrderTeam(t, "files")

	seedOrder(t, app, "ord-f1", owner, teamID, "pending", nil)

	// notes：空内容 400，正常 201 语义返回 {event}（Go 端统一 200 信封，body 相同）。
	status, _, doc := call(t, srv, http.MethodPost, "/api/orders/ord-f1/notes",
		`{"content":"  "}`, token)
	if status != http.StatusBadRequest || doc["message"] != "备注内容不能为空" {
		t.Errorf("空备注状态码 = %d，响应 %v", status, doc)
	}
	status, _, doc = call(t, srv, http.MethodPost, "/api/orders/ord-f1/notes",
		`{"content":"客户催货"}`, token)
	if status != http.StatusOK {
		t.Fatalf("备注状态码 = %d，响应 %v", status, doc)
	}
	event, _ := doc["event"].(map[string]any)
	if event["type"] != "note" || event["content"] != "客户催货" {
		t.Errorf("备注事件有误: %v", event)
	}

	// files：素材不存在 404「文件不存在」。
	status, _, doc = call(t, srv, http.MethodPost, "/api/orders/ord-f1/files",
		`{"assetId":"ka-nope"}`, token)
	if status != http.StatusNotFound || doc["message"] != "文件不存在" {
		t.Errorf("素材 404 状态码 = %d，响应 %v", status, doc)
	}

	// 建素材再关联。
	asset := &model.KnowledgeAsset{
		ID: "ka-1", Title: "合同扫描件", OwnerID: owner,
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	if err := app.DB.Create(asset).Error; err != nil {
		t.Fatalf("写入素材: %v", err)
	}
	status, _, doc = call(t, srv, http.MethodPost, "/api/orders/ord-f1/files",
		`{"assetId":"ka-1","kind":"contract"}`, token)
	if status != http.StatusOK {
		t.Fatalf("关联状态码 = %d，响应 %v", status, doc)
	}
	file, _ := doc["file"].(map[string]any)
	if file == nil || file["kind"] != "contract" {
		t.Fatalf("文件关联响应有误: %v", doc)
	}
	fileID, _ := file["id"].(string)
	if len(fileID) < 5 || fileID[:5] != "ordf_" {
		t.Errorf("文件 id = %s，期望 ordf_ 前缀", fileID)
	}

	// 重复关联 → 409。
	status, _, doc = call(t, srv, http.MethodPost, "/api/orders/ord-f1/files",
		`{"assetId":"ka-1"}`, token)
	if status != http.StatusConflict || doc["message"] != "该文件已关联到本订单" {
		t.Errorf("重复关联状态码 = %d，响应 %v", status, doc)
	}

	// PATCH 文件备注。
	status, _, doc = call(t, srv, http.MethodPatch, "/api/orders/ord-f1/files/"+fileID,
		`{"note":"已归档"}`, token)
	if status != http.StatusOK {
		t.Fatalf("改备注状态码 = %d，响应 %v", status, doc)
	}
	if doc["file"].(map[string]any)["note"] != "已归档" {
		t.Errorf("备注未更新: %v", doc)
	}

	// DELETE → {ok:true}，再删 → 404「文件关联不存在」。
	status, _, doc = call(t, srv, http.MethodDelete, "/api/orders/ord-f1/files/"+fileID, "", token)
	if status != http.StatusOK || doc["ok"] != true {
		t.Errorf("删除状态码 = %d，响应 %v", status, doc)
	}
	status, _, doc = call(t, srv, http.MethodDelete, "/api/orders/ord-f1/files/"+fileID, "", token)
	if status != http.StatusNotFound || doc["message"] != "文件关联不存在" {
		t.Errorf("再删状态码 = %d，响应 %v", status, doc)
	}
}

// TestOrderSummaryListDetail 验证三条读端点：summary 汇总、list 带可见性过滤、detail 404。
func TestOrderSummaryListDetail(t *testing.T) {
	srv, app, token, owner, teamID := seedOrderTeam(t, "read")

	seedOrder(t, app, "ord-r1", owner, teamID, "pending", func(o *model.Order) { o.Amount = 100 })
	seedOrder(t, app, "ord-r2", owner, teamID, "confirmed", func(o *model.Order) { o.Amount = 50 })

	status, _, doc := call(t, srv, http.MethodGet, "/api/orders/summary", "", token)
	if status != http.StatusOK {
		t.Fatalf("summary 状态码 = %d，响应 %v", status, doc)
	}
	if total, _ := doc["total"].(float64); total != 2 {
		t.Errorf("total = %v，期望 2", doc["total"])
	}
	byStatus, _ := doc["byStatus"].(map[string]any)
	if byStatus["pending"] != float64(1) || byStatus["confirmed"] != float64(1) {
		t.Errorf("byStatus 有误: %v", byStatus)
	}

	status, _, doc = call(t, srv, http.MethodGet, "/api/orders", "", token)
	if status != http.StatusOK {
		t.Fatalf("list 状态码 = %d，响应 %v", status, doc)
	}
	orders, _ := doc["orders"].([]any)
	if len(orders) != 2 {
		t.Errorf("orders 条数 = %d，期望 2", len(orders))
	}

	status, _, doc = call(t, srv, http.MethodGet, "/api/orders/ord-r1", "", token)
	if status != http.StatusOK {
		t.Fatalf("detail 状态码 = %d，响应 %v", status, doc)
	}
	if doc["order"].(map[string]any)["id"] != "ord-r1" {
		t.Errorf("detail 返回错单: %v", doc)
	}
	status, _, doc = call(t, srv, http.MethodGet, "/api/orders/nope", "", token)
	if status != http.StatusNotFound || doc["message"] != "订单不存在或无权查看" {
		t.Errorf("detail 404 状态码 = %d，响应 %v", status, doc)
	}
}

// TestOrderRecalcAndBackfill 验证 recalc 幂等（无发货单 changed=false）
// 与 backfill：dryRun 预览、实跑为成交商机建单。
func TestOrderRecalcAndBackfill(t *testing.T) {
	srv, app, token, owner, teamID := seedOrderTeam(t, "recalc")

	seedOrder(t, app, "ord-x1", owner, teamID, "confirmed", nil)
	seedOrderItem(t, app, "oi-x1", "ord-x1", 5, 2)

	status, _, doc := call(t, srv, http.MethodPost, "/api/orders/ord-x1/recalc", "", token)
	if status != http.StatusOK {
		t.Fatalf("recalc 状态码 = %d，响应 %v", status, doc)
	}
	if doc["changed"] != false {
		t.Errorf("无发货单 changed 应为 false: %v", doc)
	}

	// backfill dryRun：建一条已成交未建单商机。
	customer := &model.Customer{
		ID: "cust-bf", Company: "回填客户", OwnerID: owner, TeamID: teamID,
		CreatedAt: time.Now().UTC(),
	}
	if err := app.DB.Create(customer).Error; err != nil {
		t.Fatalf("写入客户: %v", err)
	}
	now := time.Now().UTC()
	deal := &model.Deal{
		ID: "deal-bf", CustomerID: "cust-bf", Title: "成交商机", Stage: "成交",
		Product: "回填货品", Quantity: 10, UnitPrice: 30,
		Amount: 300, Currency: "USD", OwnerID: owner, TeamID: teamID,
		ClosedAt: &now, UpdatedAt: now,
	}
	if err := app.DB.Create(deal).Error; err != nil {
		t.Fatalf("写入商机: %v", err)
	}

	status, _, doc = call(t, srv, http.MethodPost, "/api/orders/backfill", `{"dryRun":true}`, token)
	if status != http.StatusOK {
		t.Fatalf("backfill dryRun 状态码 = %d，响应 %v", status, doc)
	}
	if doc["dryRun"] != true || doc["total"] != float64(1) {
		t.Errorf("dryRun 结果有误: %v", doc)
	}
	preview, _ := doc["preview"].([]any)
	if len(preview) != 1 {
		t.Fatalf("preview 行数 = %d，期望 1", len(preview))
	}
	row, _ := preview[0].(map[string]any)
	if row["dealId"] != "deal-bf" || row["title"] != "成交商机" {
		t.Errorf("preview 行有误: %v", row)
	}

	// 实跑：created=1、deal.orderId 回写、订单 source=backfill。
	status, _, doc = call(t, srv, http.MethodPost, "/api/orders/backfill", `{"dryRun":false}`, token)
	if status != http.StatusOK {
		t.Fatalf("backfill 实跑状态码 = %d，响应 %v", status, doc)
	}
	if doc["created"] != float64(1) {
		t.Fatalf("created = %v，期望 1: %v", doc["created"], doc)
	}
	var orderID string
	if err := app.DB.Model(&model.Deal{}).Where("id = ?", "deal-bf").
		Pluck("order_id", &orderID).Error; err != nil || orderID == "" {
		t.Fatalf("deal.orderId 未回写: %v %s", err, orderID)
	}
	var order model.Order
	if err := app.DB.Where("id = ?", orderID).First(&order).Error; err != nil {
		t.Fatalf("回读订单: %v", err)
	}
	if order.Source != "backfill" || order.CustomerID != "cust-bf" {
		t.Errorf("回填订单字段有误: %+v", order)
	}
	// 再跑一次 → created=0（幂等）。
	status, _, doc = call(t, srv, http.MethodPost, "/api/orders/backfill", `{"dryRun":false}`, token)
	if status != http.StatusOK || doc["created"] != float64(0) {
		t.Errorf("重复 backfill 应 created=0: %v", doc)
	}
}
