package server_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"example.com/app/internal/model"
	"example.com/app/internal/pkg/role"
)

// 客户写端点的集成测试（契约 5b 节）：走真实 HTTP 链路，
// 守「路由注册、校验规则、缺省值、查重文案、可见性、级联删除」这六件事。
// 数据用库表里的真实行（与客户列表的测试同一个思路），不 mock service。

// TestCustomerCreateEndpoint 覆盖创建：缺省值、互推、whatsapp 校验、团队口径查重。
func TestCustomerCreateEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")
	teamID := "team-write"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).
		Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}

	// 只给 company：其余字段全部走缺省值。
	status, _, doc := call(t, srv, http.MethodPost, "/api/customers",
		`{"company":"  客户A  "}`, token)
	if status != http.StatusOK {
		t.Fatalf("创建状态码 = %d，响应 %v", status, doc)
	}
	customer, _ := doc["customer"].(map[string]any)
	if customer == nil {
		t.Fatalf("响应缺 customer: %v", doc)
	}
	if customer["company"] != "客户A" {
		t.Errorf("company 未 trim = %v", customer["company"])
	}
	if customer["country"] != "未知" || customer["contact"] != "待维护" ||
		customer["stage"] != "询盘" || customer["source"] != "手动新增" ||
		customer["grade"] != "C" || customer["lifecycleStatus"] != "open" ||
		customer["nextReminder"] != "明天 10:00" {
		t.Errorf("缺省值不齐 = %v", customer)
	}
	if customer["health"] != float64(72) || customer["amount"] != float64(0) {
		t.Errorf("数值缺省 = health %v / amount %v", customer["health"], customer["amount"])
	}
	if customer["companyFullName"] != "客户A" || customer["billingName"] != "客户A" {
		t.Errorf("名称互推 = %v / %v", customer["companyFullName"], customer["billingName"])
	}
	if customer["ownerId"] != userID || customer["teamId"] != teamID {
		t.Errorf("归属 = %v / %v", customer["ownerId"], customer["teamId"])
	}

	// companyFullName 只传一个时另一个跟着推。
	status, _, doc = call(t, srv, http.MethodPost, "/api/customers",
		`{"company":"客户B","companyFullName":"客户B全称","billingName":""}`, token)
	if status != http.StatusOK {
		t.Fatalf("创建 B 状态码 = %d，响应 %v", status, doc)
	}
	customer, _ = doc["customer"].(map[string]any)
	if customer["companyFullName"] != "客户B全称" || customer["billingName"] != "客户B全称" {
		t.Errorf("B 名称互推 = %v / %v", customer["companyFullName"], customer["billingName"])
	}

	// whatsapp 非法 → 400。
	status, _, doc = call(t, srv, http.MethodPost, "/api/customers",
		`{"company":"客户C","whatsapp":"12345"}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("非法 whatsapp 状态码 = %d，响应 %v", status, doc)
	}

	// lifecycleStatus=won → wonAt 补上。
	status, _, doc = call(t, srv, http.MethodPost, "/api/customers",
		`{"company":"客户D","lifecycleStatus":"won"}`, token)
	if status != http.StatusOK {
		t.Fatalf("创建 D 状态码 = %d", status)
	}
	customer, _ = doc["customer"].(map[string]any)
	if customer["wonAt"] == "" || customer["wonAt"] == nil {
		t.Errorf("won 状态缺 wonAt: %v", customer["wonAt"])
	}

	// 团队口径查重：大小写与空白归一化后相等即重复，409 带 code。
	status, _, doc = call(t, srv, http.MethodPost, "/api/customers",
		`{"company":"客户a","country":"未知"}`, token)
	if status != http.StatusConflict {
		t.Fatalf("查重状态码 = %d，响应 %v", status, doc)
	}
	want := "客户已存在：「客户A」（未知）已在客户列表中，不能重复添加"
	if doc["message"] != want {
		t.Errorf("查重文案 = %q, want %q", doc["message"], want)
	}
	if doc["code"] != "CUSTOMER_DUPLICATE" {
		t.Errorf("查重机器码 = %v", doc["code"])
	}

	// 必填缺失 → 400。
	status, _, _ = call(t, srv, http.MethodPost, "/api/customers", `{"country":"美国"}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("缺 company 状态码 = %d", status)
	}
}

// TestCustomerUpdateEndpoint 覆盖更新：互推、won/open 痕迹、可见性 404/409。
func TestCustomerUpdateEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")
	teamID := "team-update"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).
		Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	mine := model.Customer{
		ID: "c-upd", Company: "更新公司", Country: "美国", Contact: "老王",
		OwnerID: userID, TeamID: teamID, PoolStatus: "owned",
		BillingName: "更新公司", CompanyFullName: "更新公司", CreatedAt: base,
	}
	won := model.Customer{
		ID: "c-won", Company: "成交公司", OwnerID: userID, TeamID: teamID,
		PoolStatus: "owned", Lifecycle: "won", WonAt: &base, WonByDealID: "d-old", CreatedAt: base,
	}
	pool := model.Customer{
		ID: "c-pool", Company: "公池公司", OwnerID: "", TeamID: teamID,
		PoolStatus: "public", CreatedAt: base,
	}
	other := model.Customer{
		ID: "c-other", Company: "同事公司", OwnerID: "someone-else", TeamID: "team-other",
		PoolStatus: "owned", CreatedAt: base,
	}
	for _, c := range []model.Customer{mine, won, pool, other} {
		if err := app.DB.Create(&c).Error; err != nil {
			t.Fatalf("写入 %s: %v", c.ID, err)
		}
	}

	// 只改 stage：其它字段不动。
	status, _, doc := call(t, srv, http.MethodPatch, "/api/customers/c-upd",
		`{"stage":"成交"}`, token)
	if status != http.StatusOK {
		t.Fatalf("更新状态码 = %d，响应 %v", status, doc)
	}
	customer, _ := doc["customer"].(map[string]any)
	if customer["stage"] != "成交" || customer["contact"] != "老王" {
		t.Errorf("更新后 = %v", customer)
	}

	// 只传 billingName：companyFullName 跟着推。
	status, _, doc = call(t, srv, http.MethodPatch, "/api/customers/c-upd",
		`{"billingName":"账单名"}`, token)
	if status != http.StatusOK {
		t.Fatalf("改 billingName 状态码 = %d", status)
	}
	customer, _ = doc["customer"].(map[string]any)
	if customer["companyFullName"] != "账单名" || customer["billingName"] != "账单名" {
		t.Errorf("billingName 互推 = %v / %v", customer["companyFullName"], customer["billingName"])
	}

	// open → won：wonAt 补 now。
	status, _, doc = call(t, srv, http.MethodPatch, "/api/customers/c-upd",
		`{"lifecycleStatus":"won"}`, token)
	if status != http.StatusOK {
		t.Fatalf("转 won 状态码 = %d，响应 %v", status, doc)
	}
	customer, _ = doc["customer"].(map[string]any)
	if customer["wonAt"] == nil {
		t.Errorf("转 won 缺 wonAt")
	}

	// won → open：wonAt 清空、wonByDealId 清空。
	status, _, doc = call(t, srv, http.MethodPatch, "/api/customers/c-won",
		`{"lifecycleStatus":"open"}`, token)
	if status != http.StatusOK {
		t.Fatalf("转 open 状态码 = %d，响应 %v", status, doc)
	}
	customer, _ = doc["customer"].(map[string]any)
	if customer["wonAt"] != nil || customer["wonByDealId"] != "" {
		t.Errorf("转 open 应清成交痕迹 = %v / %v", customer["wonAt"], customer["wonByDealId"])
	}

	// 公池客户：同团队非平台身份 → 409。
	status, _, doc = call(t, srv, http.MethodPatch, "/api/customers/c-pool",
		`{"stage":"询盘"}`, token)
	if status != http.StatusConflict || doc["message"] != "公池客户为只读，请先领取后再操作" {
		t.Errorf("公池更新 = %d %v", status, doc["message"])
	}

	// 别的团队的客户 → 404「客户不存在」。
	status, _, doc = call(t, srv, http.MethodPatch, "/api/customers/c-other",
		`{"stage":"询盘"}`, token)
	if status != http.StatusNotFound || doc["message"] != "客户不存在" {
		t.Errorf("跨团队更新 = %d %v", status, doc["message"])
	}

	// 不存在的 id → 404。
	status, _, _ = call(t, srv, http.MethodPatch, "/api/customers/c-none",
		`{"stage":"询盘"}`, token)
	if status != http.StatusNotFound {
		t.Errorf("不存在 id = %d", status)
	}
}

// TestCustomerBulkDeleteEndpoint 覆盖批量删除：级联、可见性过滤、404、返回列表。
func TestCustomerBulkDeleteEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")
	teamID := "team-bulk"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).
		Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	base := time.Now().UTC().Add(-time.Hour)
	mine := model.Customer{
		ID: "c-del1", Company: "删除公司一", OwnerID: userID, TeamID: teamID,
		PoolStatus: "owned", CreatedAt: base,
	}
	mine2 := model.Customer{
		ID: "c-del2", Company: "删除公司二", OwnerID: userID, TeamID: teamID,
		PoolStatus: "owned", CreatedAt: base,
	}
	keep := model.Customer{
		ID: "c-keep", Company: "保留公司", OwnerID: userID, TeamID: teamID,
		PoolStatus: "owned", CreatedAt: base,
	}
	pool := model.Customer{
		ID: "c-pool", Company: "公池公司", OwnerID: "", TeamID: teamID,
		PoolStatus: "public", CreatedAt: base,
	}
	for _, c := range []model.Customer{mine, mine2, keep, pool} {
		if err := app.DB.Create(&c).Error; err != nil {
			t.Fatalf("写入 %s: %v", c.ID, err)
		}
	}
	// 级联数据：跟进、建议、商机、商机事件、本人相关待办。
	seed := []any{
		&model.CustomerActivity{ID: "a1", CustomerID: "c-del1", Type: "call", Content: "电话", OperatorID: userID, CreatedAt: base},
		&model.CustomerIntelligenceSuggestion{ID: "s1", TeamID: teamID, OwnerID: userID, CustomerID: "c-del1", Status: "pending", CreatedAt: base},
		&model.Deal{ID: "d1", CustomerID: "c-del1", Stage: "谈判", Amount: 100, OwnerID: userID, TeamID: teamID, UpdatedAt: base},
		&model.DealEvent{ID: "e1", DealID: "d1", Type: "note", Content: "备注", OperatorID: userID, CreatedAt: base},
	}
	for _, row := range seed {
		if err := app.DB.Create(row).Error; err != nil {
			t.Fatalf("写入级联数据: %v", err)
		}
	}

	// 公池 + 不存在的 id 混在一起：只删得到 c-del1/c-del2，重复 id 自动去重。
	status, _, doc := call(t, srv, http.MethodPost, "/api/customers/bulk-delete",
		`{"ids":["c-del1","c-del2","c-del1","c-pool","c-none"]}`, token)
	if status != http.StatusOK {
		t.Fatalf("批量删除状态码 = %d，响应 %v", status, doc)
	}
	deleted, _ := doc["deleted"].([]any)
	if len(deleted) != 2 {
		t.Fatalf("deleted 数量 = %d，应只含两条自有客户", len(deleted))
	}
	customers, _ := doc["customers"].([]any)
	if len(customers) != 1 {
		t.Fatalf("删除后列表 = %v，应只剩保留公司", customers)
	}
	first, _ := customers[0].(map[string]any)
	if first["id"] != "c-keep" {
		t.Errorf("剩余客户 = %v", first["id"])
	}

	// 级联确认：四张表都没有 c-del1 的数据了。
	var n int64
	for table, cond := range map[string]string{
		"customer_activities": "customer_id = ?",
		"deals":               "customer_id = ?",
	} {
		if err := app.DB.Table(table).Where(cond, "c-del1").Count(&n).Error; err != nil || n != 0 {
			t.Errorf("%s 残留 %d 行 (err=%v)", table, n, err)
		}
	}
	if err := app.DB.Where("id = ?", "e1").First(&model.DealEvent{}).Error; err == nil {
		t.Errorf("商机事件未级联删除")
	}
	if err := app.DB.Where("id = ?", "s1").First(&model.CustomerIntelligenceSuggestion{}).Error; err == nil {
		t.Errorf("智能建议未级联删除")
	}

	// 全部删不到（只有公池与不存在）→ 404。
	status, _, doc = call(t, srv, http.MethodPost, "/api/customers/bulk-delete",
		`{"ids":["c-pool","c-none"]}`, token)
	if status != http.StatusNotFound || doc["message"] != "未找到可删除的客户" {
		t.Errorf("无可删客户 = %d %v", status, doc["message"])
	}

	// ids 空 → 400。
	status, _, _ = call(t, srv, http.MethodPost, "/api/customers/bulk-delete", `{"ids":[]}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("空 ids = %d", status)
	}
}

// TestCustomerActivityEndpoint 覆盖跟进：写入、nextReminder 同步、可见性、校验。
func TestCustomerActivityEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")
	teamID := "team-act"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).
		Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	base := time.Now().UTC().Add(-time.Hour)
	mine := model.Customer{
		ID: "c-act", Company: "跟进公司", OwnerID: userID, TeamID: teamID,
		PoolStatus: "owned", NextReminder: "旧的提醒", CreatedAt: base,
	}
	pool := model.Customer{
		ID: "c-pool", Company: "公池跟进", OwnerID: "", TeamID: teamID,
		PoolStatus: "public", CreatedAt: base,
	}
	for _, c := range []model.Customer{mine, pool} {
		if err := app.DB.Create(&c).Error; err != nil {
			t.Fatalf("写入 %s: %v", c.ID, err)
		}
	}

	status, _, doc := call(t, srv, http.MethodPost, "/api/customers/c-act/activities",
		`{"type":"call","content":"  电话沟通  ","nextReminder":"明天 14:00"}`, token)
	if status != http.StatusOK {
		t.Fatalf("新增跟进状态码 = %d，响应 %v", status, doc)
	}
	activity, _ := doc["activity"].(map[string]any)
	if activity == nil {
		t.Fatalf("响应缺 activity: %v", doc)
	}
	if activity["type"] != "call" || activity["content"] != "电话沟通" {
		t.Errorf("activity = %v", activity)
	}
	if activity["operatorId"] != userID {
		t.Errorf("operatorId = %v", activity["operatorId"])
	}
	if activity["operatorName"] == "" {
		t.Errorf("operatorName 未补上")
	}
	customer, _ := doc["customer"].(map[string]any)
	if customer["nextReminder"] != "明天 14:00" {
		t.Errorf("nextReminder 未同步到客户 = %v", customer["nextReminder"])
	}
	// 库里确实更新了。
	row := model.Customer{}
	if err := app.DB.Where("id = ?", "c-act").First(&row).Error; err != nil || row.NextReminder != "明天 14:00" {
		t.Errorf("客户行 nextReminder = %q (err=%v)", row.NextReminder, err)
	}
	// 跟进记录入库了。
	var acts []model.CustomerActivity
	if err := app.DB.Where("customer_id = ?", "c-act").Find(&acts).Error; err != nil || len(acts) != 1 {
		t.Errorf("跟进记录 = %d 行 (err=%v)", len(acts), err)
	}

	// nextReminder 为空串：不更新客户的提醒列。
	status, _, doc = call(t, srv, http.MethodPost, "/api/customers/c-act/activities",
		`{"type":"note","content":"仅记录"}`, token)
	if status != http.StatusOK {
		t.Fatalf("无提醒跟进状态码 = %d，响应 %v", status, doc)
	}
	if err := app.DB.Where("id = ?", "c-act").First(&row).Error; err != nil || row.NextReminder != "明天 14:00" {
		t.Errorf("空 nextReminder 不应改客户 = %q (err=%v)", row.NextReminder, err)
	}

	// 非法 type → 400；空 content → 400。
	status, _, _ = call(t, srv, http.MethodPost, "/api/customers/c-act/activities",
		`{"type":"fax","content":"x"}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("非法 type = %d", status)
	}
	status, _, _ = call(t, srv, http.MethodPost, "/api/customers/c-act/activities",
		`{"type":"note","content":"   "}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("空白 content = %d", status)
	}

	// 公池 → 409；跨团队 → 404；不存在 → 404。
	status, _, _ = call(t, srv, http.MethodPost, "/api/customers/c-pool/activities",
		`{"type":"note","content":"x"}`, token)
	if status != http.StatusConflict {
		t.Errorf("公池跟进 = %d", status)
	}
	status, _, _ = call(t, srv, http.MethodPost, "/api/customers/c-none/activities",
		`{"type":"note","content":"x"}`, token)
	if status != http.StatusNotFound {
		t.Errorf("不存在客户跟进 = %d", status)
	}
}

// TestCustomerCreateDuplicateIsTeamScope：同团队同事名下的同名客户也会被拦（团队口径）。
func TestCustomerCreateDuplicateIsTeamScope(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")
	teamID := "team-dup"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).
		Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	createAccount(t, app, "peer@example.com", "peer123", role.Sales)
	if err := app.DB.Model(&model.User{}).Where("email = ?", "peer@example.com").
		Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置同事团队: %v", err)
	}
	if err := app.DB.Create(&model.Customer{
		ID: "c-peer", Company: "Acme Corp", Country: "USA",
		OwnerID: "test-peer@example.com", TeamID: teamID,
		PoolStatus: "owned", CreatedAt: time.Now().UTC(),
	}).Error; err != nil {
		t.Fatalf("写入同事客户: %v", err)
	}

	// 大小写不同也应命中查重。
	status, _, doc := call(t, srv, http.MethodPost, "/api/customers",
		`{"company":"acme corp","country":"usa"}`, token)
	if status != http.StatusConflict {
		t.Fatalf("团队查重状态码 = %d，响应 %v", status, doc)
	}
	if doc["code"] != "CUSTOMER_DUPLICATE" {
		t.Errorf("机器码 = %v", doc["code"])
	}
}

// TestCustomerWriteRequiresAuth：四条写端点未登录都回 401。
func TestCustomerWriteRequiresAuth(t *testing.T) {
	srv := newTestServer(t)
	cases := []struct {
		method, path, body string
	}{
		{http.MethodPost, "/api/customers", `{"company":"x"}`},
		{http.MethodPatch, "/api/customers/c-1", `{"stage":"x"}`},
		{http.MethodPost, "/api/customers/bulk-delete", `{"ids":["c-1"]}`},
		{http.MethodPost, "/api/customers/c-1/activities", `{"type":"note","content":"x"}`},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%s %s", tc.method, tc.path), func(t *testing.T) {
			status, _, _ := call(t, srv, tc.method, tc.path, tc.body, "")
			if status != http.StatusUnauthorized {
				t.Errorf("未登录状态码 = %d", status)
			}
		})
	}
}
