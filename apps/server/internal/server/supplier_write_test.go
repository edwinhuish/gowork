package server_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"example.com/app/internal/model"
	"example.com/app/internal/pkg/role"
)

// 供应商端点的集成测试（契约 5c 节）：走真实 HTTP 链路，
// 守「路由注册、校验规则、编码自动生成、查重与撞码、团队资产口径、批量删除响应形状」。
// 与客户域的关键差异：供应商只按 teamId 过滤，没有公池 / 可见性那套。

// TestSupplierCreateEndpoint 覆盖创建：缺省值、编码清洗与自动生成、查重、撞码。
func TestSupplierCreateEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")
	teamID := "team-sup-write"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).
		Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}

	// 只给 company：编码自动生成 SUP-0001，其余字段走缺省值。
	status, _, doc := call(t, srv, http.MethodPost, "/api/suppliers",
		`{"company":"  供应商A  "}`, token)
	if status != http.StatusOK {
		t.Fatalf("创建状态码 = %d，响应 %v", status, doc)
	}
	supplier, _ := doc["supplier"].(map[string]any)
	if supplier == nil {
		t.Fatalf("响应缺 supplier: %v", doc)
	}
	if supplier["company"] != "供应商A" {
		t.Errorf("company 未 trim = %v", supplier["company"])
	}
	if supplier["code"] != "SUP-0001" {
		t.Errorf("自动编码 = %v，want SUP-0001", supplier["code"])
	}
	if supplier["companyFullName"] != "供应商A" {
		t.Errorf("全名回落 = %v", supplier["companyFullName"])
	}
	if supplier["grade"] != "C" || supplier["status"] != "active" ||
		supplier["source"] != "手动新增" || supplier["leadTimeDays"] != float64(0) {
		t.Errorf("缺省值不齐 = %v", supplier)
	}
	if supplier["ownerId"] != userID || supplier["teamId"] != teamID {
		t.Errorf("归属 = %v / %v", supplier["ownerId"], supplier["teamId"])
	}
	if supplier["id"] == "" || supplier["createdAt"] == "" || supplier["updatedAt"] == "" {
		t.Errorf("主键或时间缺 = %v", supplier)
	}

	// 编码清洗：合法字符小写被大写化落库（清洗只对合法字符生效，非法字符直接 400）。
	// 下一支自动码顺延到 0002。
	status, _, doc = call(t, srv, http.MethodPost, "/api/suppliers",
		`{"company":"供应商B","code":"sup-0002"}`, token)
	if status != http.StatusOK {
		t.Fatalf("创建 B 状态码 = %d，响应 %v", status, doc)
	}
	supplier, _ = doc["supplier"].(map[string]any)
	if supplier["code"] != "SUP-0002" {
		t.Errorf("清洗编码 = %v，want SUP-0002（大写化）", supplier["code"])
	}

	// 人工码撞号 → 409 SUPPLIER_CODE_DUPLICATE。
	status, _, doc = call(t, srv, http.MethodPost, "/api/suppliers",
		`{"company":"供应商C","code":"SUP-0001"}`, token)
	if status != http.StatusConflict {
		t.Fatalf("撞码状态码 = %d，响应 %v", status, doc)
	}
	if doc["code"] != "SUPPLIER_CODE_DUPLICATE" || doc["message"] != "供应商编码「SUP-0001」已被占用，请换一个" {
		t.Errorf("撞码响应 = %v / %v", doc["code"], doc["message"])
	}

	// 团队口径查重：company 删空白 + 忽略大小写、country trim + 忽略大小写 → 409。
	// 第一条创建时未填国家，此处 country 缺省同口径命中。
	status, _, doc = call(t, srv, http.MethodPost, "/api/suppliers",
		`{"company":"供 应 商a"}`, token)
	if status != http.StatusConflict {
		t.Fatalf("查重状态码 = %d，响应 %v", status, doc)
	}
	if doc["code"] != "SUPPLIER_DUPLICATE" {
		t.Errorf("查重机器码 = %v", doc["code"])
	}
	if doc["message"] != "供应商已存在：「供应商A」（国家未登记）已在供应商库里" {
		t.Errorf("查重文案 = %q", doc["message"])
	}

	// grade 小写 / 非法值清洗为合法枚举；status 非法回 active。
	status, _, doc = call(t, srv, http.MethodPost, "/api/suppliers",
		`{"company":"供应商D","grade":"a","status":"weird"}`, token)
	if status != http.StatusOK {
		t.Fatalf("创建 D 状态码 = %d，响应 %v", status, doc)
	}
	supplier, _ = doc["supplier"].(map[string]any)
	if supplier["grade"] != "A" || supplier["status"] != "active" {
		t.Errorf("枚举清洗 = %v / %v", supplier["grade"], supplier["status"])
	}

	// leadTimeDays 非法 → 400（binding 拦 0-3650 之外）。
	status, _, _ = call(t, srv, http.MethodPost, "/api/suppliers",
		`{"company":"供应商E","leadTimeDays":-1}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("负数交货周期 = %d", status)
	}

	// 必填缺失 → 400；编码含非法字符 → 400（validator 直接拦，与 Node zod 一致）。
	status, _, _ = call(t, srv, http.MethodPost, "/api/suppliers", `{"country":"美国"}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("缺 company = %d", status)
	}
	status, _, _ = call(t, srv, http.MethodPost, "/api/suppliers",
		`{"company":"供应商F","code":"中文编码"}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("非法编码字符 = %d", status)
	}
}

// TestSupplierUpdateEndpoint 覆盖更新：字段保留、编码保留与撞码、团队口径 404。
func TestSupplierUpdateEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")
	teamID := "team-sup-upd"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).
		Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	mine := model.Supplier{
		ID: "sup-upd", OwnerID: userID, TeamID: teamID, Code: "SUP-0100",
		Company: "更新供应商", CompanyFullName: "更新供应商全称", Country: "越南",
		Contact: "阿玲", Grade: "B", Status: "evaluating", CreatedAt: base, UpdatedAt: base,
	}
	other := model.Supplier{
		ID: "sup-other", OwnerID: "someone-else", TeamID: "team-sup-other",
		Code: "SUP-0200", Company: "别家供应商", CreatedAt: base, UpdatedAt: base,
	}
	// 同团队的另一支编码，供撞码用例（撞码是团队口径：别团队的编码不算占用）。
	peer := model.Supplier{
		ID: "sup-peer", OwnerID: "someone-else", TeamID: teamID,
		Code: "SUP-0300", Company: "同团队供应商", CreatedAt: base, UpdatedAt: base,
	}
	for _, s := range []model.Supplier{mine, other, peer} {
		if err := app.DB.Create(&s).Error; err != nil {
			t.Fatalf("写入 %s: %v", s.ID, err)
		}
	}

	// 只改 contact：其余字段全保留（未提交 ≠ 零值）。
	status, _, doc := call(t, srv, http.MethodPatch, "/api/suppliers/sup-upd",
		`{"contact":"小周"}`, token)
	if status != http.StatusOK {
		t.Fatalf("更新状态码 = %d，响应 %v", status, doc)
	}
	supplier, _ := doc["supplier"].(map[string]any)
	if supplier["contact"] != "小周" || supplier["company"] != "更新供应商" ||
		supplier["country"] != "越南" || supplier["grade"] != "B" ||
		supplier["status"] != "evaluating" || supplier["code"] != "SUP-0100" {
		t.Errorf("未提交字段被改 = %v", supplier)
	}

	// code 提交空串 → 保留原编码，绝不改成空。
	status, _, doc = call(t, srv, http.MethodPatch, "/api/suppliers/sup-upd",
		`{"code":""}`, token)
	if status != http.StatusOK {
		t.Fatalf("空编码状态码 = %d，响应 %v", status, doc)
	}
	supplier, _ = doc["supplier"].(map[string]any)
	if supplier["code"] != "SUP-0100" {
		t.Errorf("空编码应保留原值 = %v", supplier["code"])
	}

	// grade 传小写 → 清洗大写；status 合法切换。
	status, _, doc = call(t, srv, http.MethodPatch, "/api/suppliers/sup-upd",
		`{"grade":"d","status":"paused"}`, token)
	if status != http.StatusOK {
		t.Fatalf("枚举更新状态码 = %d", status)
	}
	supplier, _ = doc["supplier"].(map[string]any)
	if supplier["grade"] != "D" || supplier["status"] != "paused" {
		t.Errorf("枚举清洗 = %v / %v", supplier["grade"], supplier["status"])
	}

	// companyFullName 提交空串 → 回落 company。
	status, _, doc = call(t, srv, http.MethodPatch, "/api/suppliers/sup-upd",
		`{"companyFullName":""}`, token)
	if status != http.StatusOK {
		t.Fatalf("空全名状态码 = %d", status)
	}
	supplier, _ = doc["supplier"].(map[string]any)
	if supplier["companyFullName"] != "更新供应商" {
		t.Errorf("全名回落 = %v", supplier["companyFullName"])
	}

	// 改成同团队已占用的编码 → 409（别团队的 SUP-0200 不算占用，团队口径）。
	status, _, doc = call(t, srv, http.MethodPatch, "/api/suppliers/sup-upd",
		`{"code":"SUP-0300"}`, token)
	if status != http.StatusConflict || doc["code"] != "SUPPLIER_CODE_DUPLICATE" {
		t.Errorf("改码撞号 = %d %v", status, doc["code"])
	}
	// 改成别团队的编码 → 放行（团队内唯一即可）。
	status, _, doc = call(t, srv, http.MethodPatch, "/api/suppliers/sup-upd",
		`{"code":"SUP-0200"}`, token)
	if status != http.StatusOK {
		t.Fatalf("跨团队编码放行 = %d，响应 %v", status, doc)
	}
	supplier, _ = doc["supplier"].(map[string]any)
	if supplier["code"] != "SUP-0200" {
		t.Errorf("跨团队编码 = %v", supplier["code"])
	}

	// 别的团队的供应商 → 404「供应商不存在或无权访问」（团队资产口径，无 409）。
	status, _, doc = call(t, srv, http.MethodPatch, "/api/suppliers/sup-other",
		`{"contact":"x"}`, token)
	if status != http.StatusNotFound || doc["message"] != "供应商不存在或无权访问" {
		t.Errorf("跨团队更新 = %d %v", status, doc["message"])
	}

	// 不存在的 id → 404。
	status, _, _ = call(t, srv, http.MethodPatch, "/api/suppliers/sup-none",
		`{"contact":"x"}`, token)
	if status != http.StatusNotFound {
		t.Errorf("不存在 id = %d", status)
	}
}

// TestSupplierListAndBulkDeleteEndpoint 覆盖列表排序、批量删除（团队口径 + deleted 为 id 数组）。
func TestSupplierListAndBulkDeleteEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")
	teamID := "team-sup-bulk"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).
		Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	createAccount(t, app, "suppeer@example.com", "suppeer123", role.Sales)
	if err := app.DB.Model(&model.User{}).Where("email = ?", "suppeer@example.com").
		Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置同事团队: %v", err)
	}
	base := time.Now().UTC().Add(-time.Hour)
	// 两条本人录入 + 一条同事录入（同团队都能删，团队资产口径）+ 一条别团队（删不到）。
	a := model.Supplier{ID: "sup-a", OwnerID: userID, TeamID: teamID, Code: "SUP-0001",
		Company: "供应商甲", CreatedAt: base, UpdatedAt: base.Add(-2 * time.Minute)}
	b := model.Supplier{ID: "sup-b", OwnerID: userID, TeamID: teamID, Code: "SUP-0002",
		Company: "供应商乙", CreatedAt: base, UpdatedAt: base}
	peer := model.Supplier{ID: "sup-peer", OwnerID: "suppeer@example.com", TeamID: teamID,
		Code: "SUP-0003", Company: "同事供应商", CreatedAt: base, UpdatedAt: base.Add(-time.Minute)}
	outside := model.Supplier{ID: "sup-out", OwnerID: "x", TeamID: "team-sup-out",
		Code: "SUP-0004", Company: "别团队供应商", CreatedAt: base, UpdatedAt: base}
	for _, s := range []model.Supplier{a, b, peer, outside} {
		if err := app.DB.Create(&s).Error; err != nil {
			t.Fatalf("写入 %s: %v", s.ID, err)
		}
	}

	// 列表：按 updated_at 倒序（b 最先）。
	status, _, doc := call(t, srv, http.MethodGet, "/api/suppliers", "", token)
	if status != http.StatusOK {
		t.Fatalf("列表状态码 = %d，响应 %v", status, doc)
	}
	list, _ := doc["suppliers"].([]any)
	if len(list) != 3 {
		t.Fatalf("列表数量 = %d，want 3（不含别团队）", len(list))
	}
	first, _ := list[0].(map[string]any)
	if first["id"] != "sup-b" {
		t.Errorf("排序首位 = %v，want sup-b（最近更新）", first["id"])
	}

	// 批量删除：本人 + 同事 + 不存在混在一起，重复 id 去重；别团队的删不到。
	status, _, doc = call(t, srv, http.MethodPost, "/api/suppliers/bulk-delete",
		`{"ids":["sup-a","sup-peer","sup-a","sup-out","sup-none"]}`, token)
	if status != http.StatusOK {
		t.Fatalf("批量删除状态码 = %d，响应 %v", status, doc)
	}
	deleted, _ := doc["deleted"].([]any)
	if len(deleted) != 2 || deleted[0] != "sup-a" || deleted[1] != "sup-peer" {
		t.Fatalf("deleted = %v，want [sup-a sup-peer]（id 数组）", deleted)
	}
	suppliers, _ := doc["suppliers"].([]any)
	if len(suppliers) != 1 {
		t.Fatalf("删除后列表 = %d 条", len(suppliers))
	}
	row, _ := suppliers[0].(map[string]any)
	if row["id"] != "sup-b" {
		t.Errorf("剩余供应商 = %v", row["id"])
	}

	// 只剩别团队与不存在 → 404。
	status, _, doc = call(t, srv, http.MethodPost, "/api/suppliers/bulk-delete",
		`{"ids":["sup-out","sup-none"]}`, token)
	if status != http.StatusNotFound || doc["message"] != "未找到可删除的供应商" {
		t.Errorf("无可删供应商 = %d %v", status, doc["message"])
	}

	// ids 空 → 400。
	status, _, _ = call(t, srv, http.MethodPost, "/api/suppliers/bulk-delete", `{"ids":[]}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("空 ids = %d", status)
	}
}

// TestSupplierWriteRequiresAuth：四条端点未登录都回 401。
func TestSupplierWriteRequiresAuth(t *testing.T) {
	srv := newTestServer(t)
	cases := []struct {
		method, path, body string
	}{
		{http.MethodGet, "/api/suppliers", ""},
		{http.MethodPost, "/api/suppliers", `{"company":"x"}`},
		{http.MethodPatch, "/api/suppliers/sup-1", `{"contact":"x"}`},
		{http.MethodPost, "/api/suppliers/bulk-delete", `{"ids":["sup-1"]}`},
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
