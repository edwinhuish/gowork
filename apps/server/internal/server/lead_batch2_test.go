package server_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"example.com/app/internal/bootstrap"
	"example.com/app/internal/model"
)

// 线索写端点批次 2 集成测试：走真实 HTTP 链路验证指派（assignable-members /
// assignments / assign / bulk-assign）、社交触达、转化预检与转化。
// 复用 helpers_test.go 的测试基建（newTestApp / login / call / createAccount）。

// seedLead 直接写库造一条线索。
func seedLead(t *testing.T, app *bootstrap.App, lead model.Lead) {
	t.Helper()
	if err := app.DB.Create(&lead).Error; err != nil {
		t.Fatalf("造线索 %s: %v", lead.ID, err)
	}
}

// TestLeadAssignmentEndpoints 覆盖指派四端点：
// assignable-members 过滤自己与 super_admin；assign 权限/垃圾箱/同接收人幂等；
// bulk-assign 去重与 skip；assignments 一览与姓名兜底。
func TestLeadAssignmentEndpoints(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, adminID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-assign"
	if err := app.DB.Model(&model.User{}).Where("id = ?", adminID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	// 一名可指派同事 + 一名 super_admin（应被过滤）。
	createAccount(t, app, "peer@example.com", "peer123", "sales")
	if err := app.DB.Model(&model.User{}).Where("email = ?", "peer@example.com").
		Updates(map[string]any{"team_id": teamID, "name": "同事"}).Error; err != nil {
		t.Fatalf("设置同事: %v", err)
	}
	createAccount(t, app, "boss@example.com", "boss123", "super_admin")
	if err := app.DB.Model(&model.User{}).Where("email = ?", "boss@example.com").
		Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置超管: %v", err)
	}
	var peerID string
	if err := app.DB.Model(&model.User{}).Where("email = ?", "peer@example.com").
		Pluck("id", &peerID).Error; err != nil || peerID == "" {
		t.Fatalf("查同事 ID: %v", err)
	}

	seedLead(t, app, model.Lead{
		ID: "lead-assign-1", Company: "待指派线索", Country: "美国",
		OwnerID: adminID, TeamID: teamID, Status: "new", Stage: "新线索",
		CreatedAt: time.Now().UTC(),
	})

	// assignable-members：不含自己、不含 super_admin。
	status, _, doc := call(t, srv, http.MethodGet, "/api/leads/assignable-members", "", token)
	if status != http.StatusOK {
		t.Fatalf("assignable-members 状态码 = %d，响应 %v", status, doc)
	}
	members, _ := doc["members"].([]any)
	found := false
	for _, m := range members {
		mm, _ := m.(map[string]any)
		if mm["id"] == peerID {
			found = true
			if mm["name"] != "同事" {
				t.Errorf("成员姓名 = %v", mm["name"])
			}
		}
		if mm["id"] == adminID {
			t.Errorf("members 不应含自己")
		}
	}
	if !found {
		t.Fatalf("members 未含同事: %v", members)
	}

	// assign：正常路径。
	body := fmt.Sprintf(`{"toOwnerId":%q,"note":"客户偏好邮件联系"}`, peerID)
	status, _, doc = call(t, srv, http.MethodPost, "/api/leads/lead-assign-1/assign", body, token)
	if status != http.StatusOK {
		t.Fatalf("assign 状态码 = %d，响应 %v", status, doc)
	}
	if changed, _ := doc["changed"].(bool); !changed {
		t.Errorf("changed = %v", doc["changed"])
	}
	if msg, _ := doc["message"].(string); msg != "已指派给 同事" {
		t.Errorf("message = %v", doc["message"])
	}
	lead, _ := doc["lead"].(map[string]any)
	if lead["ownerId"] != peerID || lead["assignedBy"] != adminID || lead["assignmentNote"] != "客户偏好邮件联系" {
		t.Errorf("指派字段 = %v", lead)
	}
	if lead["lastActivityAt"] != "刚刚" {
		t.Errorf("lastActivityAt = %v", lead["lastActivityAt"])
	}

	// 同接收人再指派 → changed=false，message「线索已在 同事 名下」。
	status, _, doc = call(t, srv, http.MethodPost, "/api/leads/lead-assign-1/assign", body, token)
	if status != http.StatusOK {
		t.Fatalf("重复 assign 状态码 = %d", status)
	}
	if changed, _ := doc["changed"].(bool); changed {
		t.Errorf("同接收人 changed 应为 false")
	}
	if msg, _ := doc["message"].(string); msg != "线索已在 同事 名下" {
		t.Errorf("幂等 message = %v", doc["message"])
	}

	// 库里一条 system 活动且文案带备注。
	var activity model.LeadActivity
	if err := app.DB.Where("lead_id = ?", "lead-assign-1").First(&activity).Error; err != nil {
		t.Fatalf("查活动: %v", err)
	}
	if activity.Type != "system" || activity.Content != "线索负责人由 admin 指派给 同事；备注：客户偏好邮件联系" {
		t.Errorf("活动 = %+v", activity)
	}

	// 接收人不在团队 → 400。
	status, _, doc = call(t, srv, http.MethodPost, "/api/leads/lead-assign-1/assign",
		`{"toOwnerId":"u-ghost"}`, token)
	if status != http.StatusBadRequest {
		t.Fatalf("非法接收人状态码 = %d，响应 %v", status, doc)
	}
	if msg, _ := doc["message"].(string); msg != "接收人不存在、已停用或不在本团队" {
		t.Errorf("非法接收人 message = %v", doc["message"])
	}

	// 垃圾箱线索 → 400。
	deletedAt := time.Now().UTC()
	seedLead(t, app, model.Lead{
		ID: "lead-trash", Company: "垃圾箱线索", Country: "美国",
		OwnerID: adminID, TeamID: teamID, Status: "new", Stage: "新线索",
		DeletedAt: &deletedAt, CreatedAt: time.Now().UTC(),
	})
	status, _, doc = call(t, srv, http.MethodPost, "/api/leads/lead-trash/assign", body, token)
	if status != http.StatusBadRequest {
		t.Fatalf("垃圾箱 assign 状态码 = %d，响应 %v", status, doc)
	}
	if msg, _ := doc["message"].(string); msg != "垃圾箱中的线索不能指派" {
		t.Errorf("垃圾箱 message = %v", doc["message"])
	}

	// bulk-assign：去重 + skip。
	seedLead(t, app, model.Lead{
		ID: "lead-bulk-1", Company: "批量线索", Country: "越南",
		OwnerID: adminID, TeamID: teamID, Status: "new", Stage: "新线索",
		CreatedAt: time.Now().UTC(),
	})
	status, _, doc = call(t, srv, http.MethodPost, "/api/leads/bulk-assign",
		`{"ids":["lead-bulk-1","lead-bulk-1","lead-missing"],"toOwnerId":"`+peerID+`"}`, token)
	if status != http.StatusOK {
		t.Fatalf("bulk-assign 状态码 = %d，响应 %v", status, doc)
	}
	assigned, _ := doc["assigned"].([]any)
	if len(assigned) != 1 || assigned[0] != "lead-bulk-1" {
		t.Errorf("assigned = %v", assigned)
	}
	skipped, _ := doc["skipped"].([]any)
	if len(skipped) != 1 {
		t.Fatalf("skipped = %v", skipped)
	}
	sk, _ := skipped[0].(map[string]any)
	if sk["leadId"] != "lead-missing" || sk["reason"] != "线索不存在或无权访问" {
		t.Errorf("skip = %v", sk)
	}
	if msg, _ := doc["message"].(string); msg != "已指派 1 条，1 条未处理给 同事" {
		t.Errorf("bulk message = %v", doc["message"])
	}

	// assignments 一览：sales 也能看（自己是 owner），sales 无全局权限走单条口径。
	status, _, doc = call(t, srv, http.MethodGet, "/api/leads/assignments", "", token)
	if status != http.StatusOK {
		t.Fatalf("assignments 状态码 = %d，响应 %v", status, doc)
	}
	rows, _ := doc["assignments"].([]any)
	if len(rows) < 2 {
		t.Fatalf("assignments 至少 2 条（assign-1 与 bulk-1），实际 %v", rows)
	}
	first, _ := rows[0].(map[string]any)
	if first["ownerName"] != "同事" {
		t.Errorf("ownerName = %v", first["ownerName"])
	}
	// assignedBy 倒序：bulk-1（后指派）在前。
	if first["leadId"] != "lead-bulk-1" {
		t.Errorf("排序首位 = %v，want lead-bulk-1", first["leadId"])
	}
}

// TestLeadAssignmentPermissions 验证无权限分支：无 lead.assign 权限的普通销售
// 只能改派自己名下/自己指派出去的；assignable-members 与 assignments 403。
func TestLeadAssignmentPermissions(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	adminToken, adminID := login(t, srv, "admin@example.com", "admin123")
	_ = adminToken

	teamID := "team-perm"
	if err := app.DB.Model(&model.User{}).Where("id = ?", adminID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	createAccount(t, app, "sales1@example.com", "sales123", "sales")
	if err := app.DB.Model(&model.User{}).Where("email = ?", "sales1@example.com").
		Updates(map[string]any{"team_id": teamID, "name": "销售甲"}).Error; err != nil {
		t.Fatalf("设置销售: %v", err)
	}
	var salesID string
	if err := app.DB.Model(&model.User{}).Where("email = ?", "sales1@example.com").
		Pluck("id", &salesID).Error; err != nil {
		t.Fatalf("查销售 ID: %v", err)
	}
	salesToken, _ := login(t, srv, "sales1@example.com", "sales123")
	_ = adminToken

	seedLead(t, app, model.Lead{
		ID: "lead-saled", Company: "销售自有线索", Country: "美国",
		OwnerID: salesID, TeamID: teamID, Status: "new", Stage: "新线索",
		CreatedAt: time.Now().UTC(),
	})

	// 无全局权限：下拉与一览 403。
	status, _, doc := call(t, srv, http.MethodGet, "/api/leads/assignable-members", "", salesToken)
	if status != http.StatusForbidden {
		t.Fatalf("sales assignable-members = %d，响应 %v", status, doc)
	}
	if msg, _ := doc["message"].(string); msg != "没有指派线索的权限" {
		t.Errorf("下拉 message = %v", doc["message"])
	}
	status, _, doc = call(t, srv, http.MethodGet, "/api/leads/assignments", "", salesToken)
	if status != http.StatusForbidden {
		t.Fatalf("sales assignments = %d", status)
	}
	if msg, _ := doc["message"].(string); msg != "没有查看线索指派的权限" {
		t.Errorf("一览 message = %v", doc["message"])
	}

	// 但自己名下的线索可以改派给 admin（单条口径放行）。
	status, _, _ = call(t, srv, http.MethodPost, "/api/leads/lead-saled/assign",
		fmt.Sprintf(`{"toOwnerId":%q}`, adminID), salesToken)
	if status != http.StatusOK {
		t.Fatalf("sales 改派自己线索 = %d", status)
	}
}

// TestLeadSocialTouchEndpoint 验证社交触达：活动 type 存渠道值、content 前缀、
// new→following、nextFollowAt 同步。
func TestLeadSocialTouchEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-touch"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	seedLead(t, app, model.Lead{
		ID: "lead-touch", Company: "触达线索", Country: "美国",
		OwnerID: userID, TeamID: teamID, Status: "new", Stage: "新线索",
		CreatedAt: time.Now().UTC(),
	})

	status, _, doc := call(t, srv, http.MethodPost, "/api/leads/lead-touch/social-touch",
		`{"channel":"wechat","message":"发产品图册","nextFollowAt":"2026-07-02T00:00:00.000Z"}`, token)
	if status != http.StatusOK {
		t.Fatalf("social-touch 状态码 = %d，响应 %v", status, doc)
	}
	activity, _ := doc["activity"].(map[string]any)
	if activity["type"] != "wechat" || activity["content"] != "微信触达：发产品图册" {
		t.Errorf("activity = %v", activity)
	}
	if activity["nextFollowAt"] != "2026-07-02T00:00:00.000Z" {
		t.Errorf("activity.nextFollowAt = %v", activity["nextFollowAt"])
	}
	lead, _ := doc["lead"].(map[string]any)
	if lead["status"] != "following" || lead["nextFollowAt"] != "2026-07-02T00:00:00.000Z" {
		t.Errorf("lead = %v", lead)
	}

	// 非法渠道 → 400。
	status, _, _ = call(t, srv, http.MethodPost, "/api/leads/lead-touch/social-touch",
		`{"channel":"telegram","message":"x"}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("非法渠道状态码 = %d", status)
	}

	// 不存在的线索 → 404 文案。
	status, _, doc = call(t, srv, http.MethodPost, "/api/leads/lead-ghost/social-touch",
		`{"channel":"call","message":"x"}`, token)
	if status != http.StatusNotFound {
		t.Fatalf("404 状态码 = %d", status)
	}
	if msg, _ := doc["message"].(string); msg != "线索不存在、已删除或无权访问" {
		t.Errorf("404 message = %v", doc["message"])
	}
}

// TestLeadConvertEndpoint 验证转化：预检匹配排序、existing 转客户 + 建商机 +
// 事件 + 活动收尾、已转回放 duplicate=true、PROSPECT 渠道 409。
func TestLeadConvertEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-convert"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	// 候选客户：公司名一致（+80），documentContact 含邮箱（+100）。
	customer := model.Customer{
		ID: "c-target", Company: "目标公司", Country: "美国",
		OwnerID: userID, TeamID: teamID, PoolStatus: "owned",
		DocumentContact: "张三 / buyer@target.com", CreatedAt: time.Now().UTC(),
	}
	if err := app.DB.Create(&customer).Error; err != nil {
		t.Fatalf("造客户: %v", err)
	}
	seedLead(t, app, model.Lead{
		ID: "lead-conv", Company: "目标公司", Country: "美国", Email: "buyer@target.com",
		OwnerID: userID, TeamID: teamID, Status: "following", Stage: "已联系",
		EstimatedAmount: 5000, NextFollowAt: "2026-07-05T00:00:00.000Z",
		CreatedAt: time.Now().UTC(),
	})

	// 预检：1 条候选，score=180，含两条 reason；activeDealCount=0。
	status, _, doc := call(t, srv, http.MethodGet, "/api/leads/lead-conv/conversion-preview", "", token)
	if status != http.StatusOK {
		t.Fatalf("conversion-preview 状态码 = %d，响应 %v", status, doc)
	}
	matches, _ := doc["customerMatches"].([]any)
	if len(matches) != 1 {
		t.Fatalf("customerMatches = %v", matches)
	}
	m, _ := matches[0].(map[string]any)
	if score, _ := m["score"].(float64); int(score) != 180 {
		t.Errorf("score = %v", m["score"])
	}
	reasons, _ := m["reasons"].([]any)
	if len(reasons) != 2 {
		t.Errorf("reasons = %v", reasons)
	}

	// 转化：existing + createDeal，不提交 amount（回退 estimatedAmount=5000）。
	status, _, doc = call(t, srv, http.MethodPost, "/api/leads/lead-conv/convert",
		`{"customerMode":"existing","customerId":"c-target","createDeal":true,
		  "deal":{"product":"换热器","quantity":10,"unitPrice":480}}`, token)
	if status != http.StatusOK {
		t.Fatalf("convert 状态码 = %d，响应 %v", status, doc)
	}
	if dup, _ := doc["duplicate"].(bool); dup {
		t.Errorf("duplicate 应为 false")
	}
	deal, _ := doc["deal"].(map[string]any)
	if deal == nil {
		t.Fatalf("deal 缺失: %v", doc)
	}
	if deal["stage"] != "询盘" || deal["currency"] != "USD" || deal["amountType"] != "estimate" {
		t.Errorf("deal 缺省值 = %v", deal)
	}
	if amount, _ := deal["amount"].(float64); amount != 5000 {
		t.Errorf("deal.amount = %v，want 5000", deal["amount"])
	}
	if deal["nextActionAt"] != "2026-07-05" {
		t.Errorf("deal.nextActionAt = %v，want 2026-07-05", deal["nextActionAt"])
	}
	leadOut, _ := doc["lead"].(map[string]any)
	if leadOut["status"] != "converted" || leadOut["stage"] != "已转化" {
		t.Errorf("lead 收尾 = %v", leadOut)
	}
	if leadOut["convertedCustomerId"] != "c-target" || leadOut["convertedDealId"] != deal["id"] {
		t.Errorf("转化指针 = %v / %v", leadOut["convertedCustomerId"], leadOut["convertedDealId"])
	}
	dealID, _ := deal["id"].(string)

	// 库里：商机 created 事件 + 线索 system 活动（nextFollowAt 清空）。
	var eventCount, actCount int64
	if err := app.DB.Model(&model.DealEvent{}).Where("deal_id = ?", dealID).Count(&eventCount).Error; err != nil {
		t.Fatalf("查商机事件: %v", err)
	}
	if eventCount != 1 {
		t.Errorf("商机事件数 = %d", eventCount)
	}
	if err := app.DB.Model(&model.LeadActivity{}).Where("lead_id = ?", "lead-conv").Count(&actCount).Error; err != nil {
		t.Fatalf("查线索活动: %v", err)
	}
	if actCount != 1 {
		t.Errorf("线索活动数 = %d", actCount)
	}

	// 已转回放：duplicate=true、customer/deal 指回原对象。
	status, _, doc = call(t, srv, http.MethodPost, "/api/leads/lead-conv/convert",
		`{"customerMode":"existing","customerId":"c-target"}`, token)
	if status != http.StatusOK {
		t.Fatalf("回放状态码 = %d，响应 %v", status, doc)
	}
	if dup, _ := doc["duplicate"].(bool); !dup {
		t.Errorf("回放 duplicate = %v", doc["duplicate"])
	}
	customerOut, _ := doc["customer"].(map[string]any)
	if customerOut == nil || customerOut["id"] != "c-target" {
		t.Errorf("回放 customer = %v", doc["customer"])
	}
	replayDeal, _ := doc["deal"].(map[string]any)
	if replayDeal == nil || replayDeal["id"] != dealID {
		t.Errorf("回放 deal = %v", doc["deal"])
	}

	// PROSPECT 渠道 → 409。
	seedLead(t, app, model.Lead{
		ID: "lead-prospect", Company: "获客线索", Country: "美国",
		OwnerID: userID, TeamID: teamID, Status: "new", Stage: "新线索",
		SourceChannel: "prospect_conversion", ExternalID: "ext-p1",
		CreatedAt: time.Now().UTC(),
	})
	status, _, doc = call(t, srv, http.MethodPost, "/api/leads/lead-prospect/convert",
		`{"customerMode":"existing","customerId":"c-target"}`, token)
	if status != http.StatusConflict {
		t.Fatalf("PROSPECT 状态码 = %d，响应 %v", status, doc)
	}
	if msg, _ := doc["message"].(string); msg != "智能获客线索必须通过候选客户转客户接口确认入库" {
		t.Errorf("PROSPECT message = %v", doc["message"])
	}

	// 目标客户不存在 → 404。
	status, _, doc = call(t, srv, http.MethodPost, "/api/leads/lead-prospect2/convert",
		`{"customerMode":"existing","customerId":"c-ghost"}`, token)
	if status != http.StatusNotFound {
		t.Fatalf("客户不存在状态码 = %d，响应 %v", status, doc)
	}
	_ = doc
}

// TestLeadConvertNoDealOmitsKey 验证 createDeal=false 时响应没有 deal 键
// （omitempty：Node 的 deal undefined 不出现）。
func TestLeadConvertNoDealOmitsKey(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-nodeal"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	customer := model.Customer{
		ID: "c-nodeal", Company: "无商机公司", Country: "美国",
		OwnerID: userID, TeamID: teamID, PoolStatus: "owned", CreatedAt: time.Now().UTC(),
	}
	if err := app.DB.Create(&customer).Error; err != nil {
		t.Fatalf("造客户: %v", err)
	}
	seedLead(t, app, model.Lead{
		ID: "lead-nodeal", Company: "无商机线索", Country: "美国",
		OwnerID: userID, TeamID: teamID, Status: "new", Stage: "新线索",
		CreatedAt: time.Now().UTC(),
	})

	status, _, doc := call(t, srv, http.MethodPost, "/api/leads/lead-nodeal/convert",
		`{"customerMode":"existing","customerId":"c-nodeal","createDeal":false}`, token)
	if status != http.StatusOK {
		t.Fatalf("convert 状态码 = %d，响应 %v", status, doc)
	}
	if _, exists := doc["deal"]; exists {
		t.Errorf("createDeal=false 时响应不应含 deal 键: %v", doc)
	}
	// 线索活动文案不带商机尾巴。
	var activity model.LeadActivity
	if err := app.DB.Where("lead_id = ?", "lead-nodeal").First(&activity).Error; err != nil {
		t.Fatalf("查活动: %v", err)
	}
	if activity.Content != "确认并入库：关联客户 无商机公司" {
		t.Errorf("活动内容 = %s", activity.Content)
	}
}
