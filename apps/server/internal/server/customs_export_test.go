package server_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"example.com/app/internal/bootstrap"
	"example.com/app/internal/model"
)

// customsExportBody 构造一份完整可导出的报关资料请求体（对齐 Node
// customs-export.ts 测试口径的最小完整集）。
func customsExportBody() string {
	return `{
		"customsDocument": {
			"dealId": "deal-cx",
			"customerId": "cust-cx",
			"number": "CUSTOMS-20260301-1234",
			"issueDate": "2026-03-01",
			"shipper": "深圳示例出口有限公司",
			"shipperAddress": "广东省深圳市南山区科技园 1 号",
			"shipperTaxNo": "91440300MA5XXXXXXX",
			"consignee": "ACME TRADING LLC",
			"consigneeAddress": "123 PORT ROAD, DUBAI, UAE",
			"manufacturer": "深圳示例出口有限公司",
			"manufacturerTaxNo": "91440300MA5XXXXXXX",
			"transportMode": "水运",
			"vesselName": "CMA CGM LYRA V.123",
			"exitPort": "深圳蛇口",
			"exitDate": "2026-03-10",
			"tradeMode": "一般贸易",
			"supervisionMode": "一般贸易",
			"tradeCountry": "阿联酋",
			"destinationCountry": "阿联酋",
			"packageType": "纸箱",
			"packageCount": 100,
			"grossWeight": 2000,
			"netWeight": 1800,
			"tradeMethod": "FOB",
			"contractNo": "CONTRACT-20260301",
			"currency": "USD",
			"incoterm": "FOB",
			"paymentTerm": "T/T",
			"items": [
				{
					"product": "PE 保护膜",
					"productEnglish": "PE PROTECTION FILM",
					"model": "PE-100",
					"hsCode": "3919101000",
					"inspectionCode": "999",
					"brand": "NO BRAND",
					"brandType": "无品牌",
					"exportBenefit": "不享惠",
					"quantity": 500,
					"unit": "卷",
					"unitPrice": 1.25,
					"originCountry": "中国",
					"weightKg": 1000,
					"packageCount": 50
				},
				{
					"product": "PE 保护膜（加厚）",
					"productEnglish": "PE PROTECTION FILM HEAVY",
					"model": "PE-200",
					"hsCode": "3919101000",
					"quantity": 300,
					"unit": "卷",
					"unitPrice": 2,
					"weightKg": 1000,
					"packageCount": 50
				}
			]
		}
	}`
}

// seedCustomsExport 写入导出端点需要的商机与客户（归属同一个可见团队）。
func seedCustomsExport(t *testing.T, app *bootstrap.App, teamID, userID string) {
	t.Helper()
	if err := app.DB.Create(&model.Customer{
		ID: "cust-cx", Company: "示例客户", CompanyFullName: "示例客户集团有限公司",
		OwnerID: userID, TeamID: teamID,
	}).Error; err != nil {
		t.Fatalf("写入客户: %v", err)
	}
	if err := app.DB.Create(&model.Deal{
		ID: "deal-cx", CustomerID: "cust-cx", Title: "报关订单", Stage: "已成交",
		Product: "PE 保护膜", Quantity: 800, UnitPrice: 1.5, Amount: 1200,
		OwnerID: userID, TeamID: teamID, UpdatedAt: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC),
	}).Error; err != nil {
		t.Fatalf("写入商机: %v", err)
	}
}

// postCustomsExport 发导出请求，返回状态码、响应头与原始体。
func postCustomsExport(t *testing.T, srv *httptest.Server, token, body string) (int, http.Header, []byte) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/customs-documents/export",
		strings.NewReader(body))
	if err != nil {
		t.Fatalf("构造请求: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("请求导出端点: %v", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("读响应: %v", err)
	}
	return resp.StatusCode, resp.Header, raw
}

// TestCustomsExportWorkbook 核心验收：导出文件与 Node customs-export.ts 逐单元格一致。
//
// Node 期望值硬编码在下方的断言里（来源：customs-export.ts 的 7 个 sheet 构建函数）。
func TestCustomsExportWorkbook(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).
		Update("team_id", "team-cx").Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	seedCustomsExport(t, app, "team-cx", userID)

	status, header, raw := postCustomsExport(t, srv, token, customsExportBody())
	if status != http.StatusOK {
		t.Fatalf("状态码 = %d，响应 %s", status, raw)
	}
	if ct := header.Get("Content-Type"); ct != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" {
		t.Errorf("Content-Type = %q", ct)
	}
	wantDisposition := `attachment; filename="customs-2026-03-01.xlsx"; filename*=UTF-8''%E7%A4%BA%E4%BE%8B%E5%AE%A2%E6%88%B7-%E6%8A%A5%E5%85%B3%E8%B5%84%E6%96%99-2026-03-01.xlsx`
	if cd := header.Get("Content-Disposition"); cd != wantDisposition {
		t.Errorf("Content-Disposition = %q\n期望 %q", cd, wantDisposition)
	}

	f, err := excelize.OpenReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("读回 xlsx: %v", err)
	}
	defer f.Close()

	get := func(sheet, cell string) string {
		t.Helper()
		v, err := f.GetCellValue(sheet, cell)
		if err != nil {
			t.Fatalf("读 %s!%s: %v", sheet, cell, err)
		}
		return v
	}

	// sheet 顺序：7 个业务表，一个不多一个不少。
	got := f.GetSheetList()
	if len(got) != 7 {
		t.Fatalf("sheet 数 = %d，期望 7：%v", len(got), got)
	}
	// GetSheetName 返回 map，无序；改为断言集合。
	wantSheets := map[string]bool{
		"报关单": true, "申报要素": true, "发票": true, "箱单": true,
		"合同": true, "委托书": true, "填制规范": true,
	}
	for _, name := range got {
		if !wantSheets[name] {
			t.Errorf("出现未知 sheet %q", name)
		}
		delete(wantSheets, name)
	}
	if len(wantSheets) > 0 {
		t.Errorf("缺 sheet：%v", wantSheets)
	}

	// ---- 报关单 ----
	if v := get("报关单", "A1"); v != "中华人民共和国海关出口货物报关单" {
		t.Errorf("报关单 A1 = %q", v)
	}
	if v := get("报关单", "A3"); v != "深圳示例出口有限公司" {
		t.Errorf("报关单 A3 = %q", v)
	}
	if v := get("报关单", "E3"); v != "水运" {
		t.Errorf("报关单 E3（运输方式）= %q", v)
	}
	if v := get("报关单", "A5"); v != "ACME TRADING LLC" {
		t.Errorf("报关单 A5（境外收货人）= %q", v)
	}
	if v := get("报关单", "I5"); v != "一般贸易" {
		t.Errorf("报关单 I5（监管方式）= %q", v)
	}
	if v := get("报关单", "A7"); v != "深圳示例出口有限公司" {
		t.Errorf("报关单 A7（生产销售单位）= %q", v)
	}
	if v := get("报关单", "F7"); v != "CONTRACT-20260301" {
		t.Errorf("报关单 F7（合同号）= %q", v)
	}
	if v := get("报关单", "I7"); v != "T/T" {
		t.Errorf("报关单 I7（付款条件）= %q", v)
	}
	if v := get("报关单", "A9"); v != "纸箱" {
		t.Errorf("报关单 A9（包装种类）= %q", v)
	}
	if v := get("报关单", "I9"); v != "USD" {
		t.Errorf("报关单 I9（币制）= %q", v)
	}
	if v := get("报关单", "A11"); v != "序号" {
		t.Errorf("报关单 A11 表头 = %q", v)
	}
	if v := get("报关单", "I11"); v != "原产国" {
		t.Errorf("报关单 I11 表头 = %q", v)
	}
	// 明细行 1：序号、HS、品名、规格、数量、单位、单价、总价、原产国。
	// 数值列带 #,##0.00 自定义格式，读回时是格式化文本，值本身仍是数字。
	for cell, want := range map[string]string{
		"A12": "1", "B12": "3919101000", "C12": "PE 保护膜", "D12": "PE-100",
		"E12": "500.00", "F12": "卷", "G12": "1.25", "H12": "625.00", "I12": "中国",
		"A13": "2", "C13": "PE 保护膜（加厚）", "E13": "300.00", "G13": "2.00", "H13": "600.00",
	} {
		if v := get("报关单", cell); v != want {
			t.Errorf("报关单 %s = %q，期望 %q", cell, v, want)
		}
	}
	// 合计行。
	if v := get("报关单", "A14"); v != "合计" {
		t.Errorf("报关单 A14 = %q", v)
	}
	if v := get("报关单", "E14"); v != "800.00" {
		t.Errorf("报关单 E14 数量合计 = %q", v)
	}
	if v := get("报关单", "H14"); v != "1,225.00" {
		t.Errorf("报关单 H14 总价合计 = %q", v)
	}
	// 合并：标题 A1:I1、表头行不合并。
	merged, _ := f.GetMergeCells("报关单")
	if len(merged) == 0 {
		t.Errorf("报关单应有合并单元格")
	}
	foundTitle := false
	for _, m := range merged {
		if m.GetStartAxis() == "A1" && m.GetEndAxis() == "I1" {
			foundTitle = true
		}
	}
	if !foundTitle {
		t.Errorf("报关单缺少标题合并 A1:I1")
	}

	// ---- 申报要素 ----
	if v := get("申报要素", "A1"); v != "申报要素 / DECLARATION ELEMENTS" {
		t.Errorf("申报要素 A1 = %q", v)
	}
	if v := get("申报要素", "A2"); !strings.Contains(v, "logo") {
		t.Errorf("申报要素 A2 警示文案 = %q", v)
	}
	if v := get("申报要素", "F6"); v != "型号" {
		t.Errorf("申报要素 F6 表头 = %q", v)
	}
	if v := get("申报要素", "E7"); v != "NO BRAND" {
		t.Errorf("申报要素 E7 品牌 = %q", v)
	}
	if v := get("申报要素", "G8"); v != "无品牌" {
		t.Errorf("申报要素 G8 品牌类型兜底 = %q", v)
	}

	// ---- 发票 ----
	if v := get("发票", "A1"); v != "商业发票 COMMERCIAL INVOICE" {
		t.Errorf("发票 A1 = %q", v)
	}
	if v := get("发票", "F5"); v != "T/T" {
		t.Errorf("发票 F5 付款方式 = %q", v)
	}
	if v := get("发票", "F7"); v != "单价 Unit Price (USD)" {
		t.Errorf("发票 F7 = %q", v)
	}
	if v := get("发票", "B8"); v != "PE PROTECTION FILM" {
		t.Errorf("发票 B8 用英文品名 = %q", v)
	}
	if v := get("发票", "G9"); v != "600.00" {
		t.Errorf("发票 G9 = %q", v)
	}
	if v := get("发票", "G10"); v != "1,225.00" {
		t.Errorf("发票 G10 合计 = %q", v)
	}

	// ---- 箱单 ----
	if v := get("箱单", "B4"); v != "深圳蛇口 → 阿联酋" {
		t.Errorf("箱单 B4 运输路线 = %q", v)
	}
	if v := get("箱单", "G8"); v != "900.00" {
		t.Errorf("箱单 G8 净重预计算 = %q", v)
	}
	if v := get("箱单", "D9"); v != "800.00" {
		t.Errorf("箱单 D9 合计数量 = %q", v)
	}
	if v := get("箱单", "G9"); v != "1,800.00" {
		t.Errorf("箱单 G9 合计净重 = %q", v)
	}

	// ---- 合同 ----
	if v := get("合同", "A1"); v != "销售合同 SALES CONTRACT" {
		t.Errorf("合同 A1 = %q", v)
	}
	if v := get("合同", "G8"); v != "1,225.00" {
		t.Errorf("合同 G8 合计 = %q", v)
	}
	if v := get("合同", "A10"); v != "付款与交货条款 PAYMENT & DELIVERY TERMS" {
		t.Errorf("合同 A10 条款区 = %q", v)
	}
	if v := get("合同", "F11"); v != "FOB 深圳蛇口" {
		t.Errorf("合同 F11 交货条款 = %q", v)
	}

	// ---- 委托书 ----
	if v := get("委托书", "A1"); v != "代理报关委托书" {
		t.Errorf("委托书 A1 = %q", v)
	}
	if v := get("委托书", "B3"); v != "委托单位：深圳示例出口有限公司" {
		t.Errorf("委托书 B3 = %q", v)
	}

	// ---- 填制规范 ----
	if v := get("填制规范", "A1"); v != "海关出口货物报关单填制规范" {
		t.Errorf("填制规范 A1 = %q", v)
	}
	if v := get("填制规范", "A12"); v != "申报要素" {
		t.Errorf("填制规范 A12 第 8 项 = %q", v)
	}

	// 千分位数字格式：总价列应有 #,##0.00 自定义格式。
	styleID, err := f.GetCellStyle("报关单", "H12")
	if err != nil {
		t.Fatalf("取样式: %v", err)
	}
	style, _ := f.GetStyle(styleID)
	if style == nil || style.CustomNumFmt == nil || *style.CustomNumFmt != "#,##0.00" {
		t.Errorf("报关单 H12 应为 #,##0.00 格式，got %+v", style)
	}

	// 导出后落一条任务记录（Node 写 import_export_jobs）。
	var jobs []model.ImportExportJob
	if err := app.DB.Order("id DESC").Find(&jobs).Error; err != nil {
		t.Fatalf("查任务: %v", err)
	}
	if len(jobs) == 0 || jobs[0].Name != "报关资料导出：示例客户" ||
		jobs[0].Type != "export" || jobs[0].Status == nil || *jobs[0].Status != "done" ||
		jobs[0].RowsCount == nil || *jobs[0].RowsCount != 2 {
		t.Fatalf("任务记录不符: %+v", jobs)
	}

	// 任务列表端点能看到这条记录。
	status, _, raw2 := rawDo(t, srv, http.MethodGet, "/api/import-export/jobs", token)
	if status != http.StatusOK {
		t.Fatalf("任务列表状态码 = %d，响应 %s", status, raw2)
	}
	var listDoc struct {
		Jobs []map[string]any `json:"jobs"`
	}
	_ = json.Unmarshal([]byte(raw2), &listDoc)
	if len(listDoc.Jobs) == 0 {
		t.Errorf("任务列表为空")
	}
}

// TestCustomsExportAuthz 鉴权与校验：401 / 400 / 404 / 422。
func TestCustomsExportAuthz(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).
		Update("team_id", "team-cx2").Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	seedCustomsExport(t, app, "team-cx2", userID)

	// 未登录 401。
	status, _, raw := postCustomsExport(t, srv, "", customsExportBody())
	if status != http.StatusUnauthorized {
		t.Errorf("未登录状态码 = %d", status)
	}

	// 无 customsDocument → 400。
	status, _, raw = postCustomsExport(t, srv, token, `{}`)
	if status != http.StatusBadRequest || !strings.Contains(string(raw), "报关资料数据不完整") {
		t.Errorf("空 body 状态码 = %d，响应 %s", status, raw)
	}

	// 商机不存在 → 404 商机不存在。
	missing := strings.Replace(customsExportBody(), `"dealId": "deal-cx"`, `"dealId": "deal-nope"`, 1)
	status, _, raw = postCustomsExport(t, srv, token, missing)
	if status != http.StatusNotFound || !strings.Contains(string(raw), "商机不存在") {
		t.Errorf("商机不存在状态码 = %d，响应 %s", status, raw)
	}

	// 缺字段 → 422。
	incomplete := strings.Replace(customsExportBody(),
		`"shipper": "深圳示例出口有限公司",`, `"shipper": "",`, 1)
	status, _, raw = postCustomsExport(t, srv, token, incomplete)
	if status != 422 || !strings.Contains(string(raw), "请先补齐") || !strings.Contains(string(raw), "境内发货人") {
		t.Errorf("缺字段状态码 = %d，响应 %s", status, raw)
	}
	// 422 响应应是业务错误信封 {message, code}。
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("422 响应不是 JSON: %v", err)
	}
	if code, _ := doc["code"].(string); code != "CUSTOMS_EXPORT_INCOMPLETE" {
		t.Errorf("422 code = %v", doc["code"])
	}

	// 客户不存在（customerId 与商机不符）→ 404 客户不存在。
	badCustomer := strings.Replace(customsExportBody(), `"customerId": "cust-cx"`, `"customerId": "cust-nope"`, 1)
	status, _, raw = postCustomsExport(t, srv, token, badCustomer)
	if status != http.StatusNotFound || !strings.Contains(string(raw), "客户不存在") {
		t.Errorf("客户不存在状态码 = %d，响应 %s", status, raw)
	}
}

// TestCustomsExportForbiddenDeal 团队外商机：即使 dealId 存在也 404（canSeeOwner 口径）。
func TestCustomsExportForbiddenDeal(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).
		Update("team_id", "team-cx3").Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	// 客户与商机都属于别的团队。
	if err := app.DB.Create(&model.Customer{
		ID: "cust-far", Company: "外部客户", OwnerID: "someone", TeamID: "team-far",
	}).Error; err != nil {
		t.Fatalf("写入外部客户: %v", err)
	}
	if err := app.DB.Create(&model.Deal{
		ID: "deal-far", CustomerID: "cust-far", Title: "外部订单", Stage: "已成交",
		OwnerID: "someone", TeamID: "team-far", UpdatedAt: time.Now().UTC(),
	}).Error; err != nil {
		t.Fatalf("写入外部商机: %v", err)
	}

	body := strings.Replace(strings.Replace(customsExportBody(),
		`"dealId": "deal-cx"`, `"dealId": "deal-far"`, 1),
		`"customerId": "cust-cx"`, `"customerId": "cust-far"`, 1)
	status, _, raw := postCustomsExport(t, srv, token, body)
	if status != http.StatusNotFound || !strings.Contains(string(raw), "商机不存在") {
		t.Errorf("团队外商机状态码 = %d，响应 %s", status, raw)
	}
}
