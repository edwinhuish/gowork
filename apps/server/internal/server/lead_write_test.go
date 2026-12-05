package server_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"example.com/app/internal/model"
)

// 线索写端点集成测试：走真实 HTTP 链路验证创建 / PATCH / 回收站 / 恢复 / 永久删除 / 跟进。
// 复用 customer_write_test.go 的测试基建（newTestApp / login / call / createAccount）。

// TestLeadCreateEndpoint 验证创建：缺省值、来源事件、系统活动、团队查重 409。
func TestLeadCreateEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-lead-write"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}

	// 首次创建：只传必填，其余字段走缺省值。
	body := `{"company":"新线索公司","country":"泰国"}`
	status, _, doc := call(t, srv, http.MethodPost, "/api/leads", body, token)
	if status != http.StatusOK {
		t.Fatalf("创建状态码 = %d，响应 %v", status, doc)
	}
	lead, _ := doc["lead"].(map[string]any)
	if lead == nil || lead["company"] != "新线索公司" {
		t.Fatalf("lead = %v", lead)
	}
	for k, want := range map[string]any{
		"intent": "中", "stage": "新线索", "status": "new",
		"sourceType": "outbound", "sourceChannel": "manual",
		"source": "手动录入",
	} {
		if got, ok := lead[k]; !ok || got != want {
			t.Errorf("%s = %v（存在 %v），want %v", k, got, ok, want)
		}
	}
	if d, ok := doc["duplicate"]; !ok || d != false {
		t.Errorf("duplicate = %v（存在 %v），want false", d, ok)
	}
	if lead["ownerId"] != userID || lead["teamId"] != teamID {
		t.Errorf("归属 = %v/%v", lead["ownerId"], lead["teamId"])
	}
	// sourceEvent 形状。
	event, _ := doc["sourceEvent"].(map[string]any)
	if event == nil || event["leadId"] != lead["id"] || event["channel"] != "manual" {
		t.Errorf("sourceEvent = %v", event)
	}

	leadID, _ := lead["id"].(string)
	// 团队查重：同名同国家 409 LEAD_DUPLICATE。
	status, _, doc = call(t, srv, http.MethodPost, "/api/leads", body, token)
	if status != http.StatusConflict {
		t.Fatalf("查重状态码 = %d，响应 %v", status, doc)
	}
	if doc["code"] != "LEAD_DUPLICATE" {
		t.Errorf("errorCode = %v", doc["code"])
	}

	// 库里应有 1 条系统活动（创建留痕）。
	var activityCount int64
	if err := app.DB.Model(&model.LeadActivity{}).Where("lead_id = ?", leadID).Count(&activityCount).Error; err != nil {
		t.Fatalf("查询活动: %v", err)
	}
	if activityCount != 1 {
		t.Errorf("系统活动数 = %d，want 1", activityCount)
	}
	var eventCount int64
	if err := app.DB.Model(&model.LeadSourceEvent{}).Where("lead_id = ?", leadID).Count(&eventCount).Error; err != nil {
		t.Fatalf("查询来源事件: %v", err)
	}
	if eventCount != 1 {
		t.Errorf("来源事件数 = %d，want 1", eventCount)
	}
}

// TestLeadUpdateAndActivity 验证 PATCH 部分更新 + 跟进记录（含阶段活动与状态推进）。
func TestLeadUpdateAndActivity(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-lead-update"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	lead := model.Lead{
		ID: "lead-patch", Company: "待改线索", Country: "美国", OwnerID: userID, TeamID: teamID,
		Intent: "高", Stage: "已联系", Status: "following", CreatedAt: time.Now().UTC(),
	}
	if err := app.DB.Create(&lead).Error; err != nil {
		t.Fatalf("造线索: %v", err)
	}

	// PATCH：只改 stage。
	status, _, doc := call(t, srv, http.MethodPatch, "/api/leads/lead-patch", `{"stage":"已报价"}`, token)
	if status != http.StatusOK {
		t.Fatalf("PATCH 状态码 = %d，响应 %v", status, doc)
	}
	updated, _ := doc["lead"].(map[string]any)
	if updated["stage"] != "已报价" {
		t.Errorf("stage = %v", updated["stage"])
	}
	if updated["company"] != "待改线索" {
		t.Errorf("未提交字段被改动: %v", updated["company"])
	}
	if updated["lastActivityAt"] != "刚刚" {
		t.Errorf("lastActivityAt = %v", updated["lastActivityAt"])
	}

	// PATCH 非法 status → 400。
	status, _, _ = call(t, srv, http.MethodPatch, "/api/leads/lead-patch", `{"status":"bogus"}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("非法 status 状态码 = %d", status)
	}

	// 跟进：type 缺省 note，nextFollowAt 同步，状态保持 following。
	status, _, doc = call(t, srv, http.MethodPost, "/api/leads/lead-patch/activities",
		`{"content":"电话沟通","nextFollowAt":"2026-07-01T00:00:00.000Z"}`, token)
	if status != http.StatusOK {
		t.Fatalf("跟进状态码 = %d，响应 %v", status, doc)
	}
	act, _ := doc["activity"].(map[string]any)
	if act == nil || act["type"] != "note" || act["content"] != "电话沟通" {
		t.Errorf("activity = %v", act)
	}
	if act["nextFollowAt"] != "2026-07-01T00:00:00.000Z" {
		t.Errorf("activity.nextFollowAt = %v", act["nextFollowAt"])
	}
	afterAct, _ := doc["lead"].(map[string]any)
	if afterAct["nextFollowAt"] != "2026-07-01T00:00:00.000Z" {
		t.Errorf("lead.nextFollowAt = %v", afterAct["nextFollowAt"])
	}

	// 库里：阶段活动 + 跟进各一条。
	var stageCount, noteCount int64
	if err := app.DB.Model(&model.LeadActivity{}).Where("lead_id = ? AND type = ?", "lead-patch", "stage").Count(&stageCount).Error; err != nil {
		t.Fatalf("查询阶段活动: %v", err)
	}
	if err := app.DB.Model(&model.LeadActivity{}).Where("lead_id = ? AND type = ?", "lead-patch", "note").Count(&noteCount).Error; err != nil {
		t.Fatalf("查询跟进: %v", err)
	}
	if stageCount != 1 || noteCount != 1 {
		t.Errorf("活动数 = stage %d / note %d", stageCount, noteCount)
	}

	// 他人（sales）不可改他人线索：另开账号只看本人。
	createAccount(t, app, "sales2@example.com", "sales123", "sales")
	otherToken, _ := login(t, srv, "sales2@example.com", "sales123")
	status, _, _ = call(t, srv, http.MethodPatch, "/api/leads/lead-patch", `{"stage":"x"}`, otherToken)
	if status != http.StatusNotFound {
		t.Errorf("他人线索 PATCH = %d，want 404", status)
	}
}

// TestLeadTrashLifecycle 验证回收站全生命周期：删除 → 列表消失 → trash 出现 → 恢复 → 永久删除。
func TestLeadTrashLifecycle(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-lead-trash"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	if err := app.DB.Create(&model.Lead{
		ID: "lead-trash", Company: "要删的线索", Country: "越南", OwnerID: userID, TeamID: teamID,
		Status: "following", CreatedAt: time.Now().UTC(),
	}).Error; err != nil {
		t.Fatalf("造线索: %v", err)
	}

	// 删除（进回收站）。
	status, _, doc := call(t, srv, http.MethodDelete, "/api/leads/lead-trash", `{"reason":"暂不跟进"}`, token)
	if status != http.StatusOK {
		t.Fatalf("删除状态码 = %d，响应 %v", status, doc)
	}
	del, _ := doc["lead"].(map[string]any)
	if del["deletedAt"] == nil || del["deletedReason"] != "暂不跟进" || del["deletedBy"] != userID {
		t.Errorf("回收站标记 = %v", del)
	}
	if del["status"] != "invalid" || del["purgeAt"] == nil {
		t.Errorf("status/purgeAt = %v / %v", del["status"], del["purgeAt"])
	}
	// statusBeforeDelete 暂存了 following。
	if before, _ := del["statusBeforeDelete"].(string); before != "following" {
		t.Errorf("statusBeforeDelete = %v", del["statusBeforeDelete"])
	}

	// 默认列表消失，回收站出现。
	status, _, doc = call(t, srv, http.MethodGet, "/api/leads", "", token)
	leads, _ := doc["leads"].([]any)
	if status != http.StatusOK || len(leads) != 0 {
		t.Fatalf("默认列表 = %d / %v", status, leads)
	}
	status, _, doc = call(t, srv, http.MethodGet, "/api/leads?trash=true", "", token)
	leads, _ = doc["leads"].([]any)
	if status != http.StatusOK || len(leads) != 1 {
		t.Fatalf("回收站 = %d / %v", status, leads)
	}

	// 重复删除 → 400。
	status, _, _ = call(t, srv, http.MethodDelete, "/api/leads/lead-trash", `{}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("重复删除 = %d，want 400", status)
	}

	// 恢复：status 回 following。
	status, _, doc = call(t, srv, http.MethodPost, "/api/leads/lead-trash/restore", "", token)
	if status != http.StatusOK {
		t.Fatalf("恢复状态码 = %d，响应 %v", status, doc)
	}
	restored, _ := doc["lead"].(map[string]any)
	if restored["deletedAt"] != nil || restored["status"] != "following" {
		t.Errorf("恢复后 = %v", restored)
	}

	// 未回收时永久删除 → 400。
	status, _, _ = call(t, srv, http.MethodDelete, "/api/leads/lead-trash/permanent", "", token)
	if status != http.StatusBadRequest {
		t.Errorf("未回收永久删除 = %d，want 400", status)
	}

	// 再删一次然后永久删除：级联删来源事件与活动。
	call(t, srv, http.MethodDelete, "/api/leads/lead-trash", `{"reason":"x"}`, token)
	// 造来源事件与活动，验证级联删除。
	if err := app.DB.Create(&model.LeadSourceEvent{
		ID: "lse-1", LeadID: "lead-trash", SourceType: "outbound", Channel: "manual",
		ExternalID: "lead-trash", OccurredAt: time.Now().UTC(), ReceivedAt: time.Now().UTC(),
		RawPayload: "{}", OwnerID: userID, TeamID: teamID,
	}).Error; err != nil {
		t.Fatalf("造来源事件: %v", err)
	}
	status, _, doc = call(t, srv, http.MethodDelete, "/api/leads/lead-trash/permanent", "", token)
	if status != http.StatusOK {
		t.Fatalf("永久删除状态码 = %d，响应 %v", status, doc)
	}
	if doc["ok"] != true || doc["id"] != "lead-trash" || doc["sourceEventsDeleted"] != float64(1) {
		t.Errorf("永久删除回执 = %v", doc)
	}
	// 库里三类记录全没了。
	var n int64
	app.DB.Model(&model.Lead{}).Where("id = ?", "lead-trash").Count(&n)
	if n != 0 {
		t.Errorf("线索未删干净: %d", n)
	}
	app.DB.Model(&model.LeadActivity{}).Where("lead_id = ?", "lead-trash").Count(&n)
	if n != 0 {
		t.Errorf("活动未删干净: %d", n)
	}
	app.DB.Model(&model.LeadSourceEvent{}).Where("lead_id = ?", "lead-trash").Count(&n)
	if n != 0 {
		t.Errorf("来源事件未删干净: %d", n)
	}
}

// TestLeadActivityTypeValidation 验证跟进 type 枚举外的值回退 note（Node 缺省语义）。
func TestLeadActivityTypeValidation(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-lead-act"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	if err := app.DB.Create(&model.Lead{
		ID: "lead-act", Company: "跟进线索", OwnerID: userID, TeamID: teamID,
		Status: "new", CreatedAt: time.Now().UTC(),
	}).Error; err != nil {
		t.Fatalf("造线索: %v", err)
	}

	// type=phone 不在枚举里 → note；new 状态推进 following。
	status, _, doc := call(t, srv, http.MethodPost, "/api/leads/lead-act/activities",
		`{"type":"phone","content":"打了个电话"}`, token)
	if status != http.StatusOK {
		t.Fatalf("跟进状态码 = %d，响应 %v", status, doc)
	}
	act, _ := doc["activity"].(map[string]any)
	if act["type"] != "note" {
		t.Errorf("type = %v，want note", act["type"])
	}
	lead, _ := doc["lead"].(map[string]any)
	if lead["status"] != "following" {
		t.Errorf("status = %v，want following", lead["status"])
	}

	// 空内容 → 400（binding required）。
	status, _, _ = call(t, srv, http.MethodPost, "/api/leads/lead-act/activities", `{"content":""}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("空内容 = %d，want 400", status)
	}

	// content 长度上限 20000（Node z.string().max(20000)）只对 inquiryContent，跟进无上限；
	// 这里只验证正常内容入库。
	var count int64
	if err := app.DB.Model(&model.LeadActivity{}).Where("lead_id = ?", "lead-act").Count(&count).Error; err != nil {
		t.Fatalf("查询活动: %v", err)
	}
	if count != 1 {
		t.Errorf("活动数 = %d，want 1", count)
	}
	if !strings.Contains(act["content"].(string), "电话") {
		t.Errorf("content = %v", act["content"])
	}
}
