package server_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"example.com/app/internal/bootstrap"
	"example.com/app/internal/model"
)

// 线索发信端点集成测试（契约 6x 节，批次 F4）：走真实 HTTP 链路验证
// 资格校验各失败分支的文案与状态码、成功路径的响应形状、outbound_email_logs
// 与 prospect_touchpoints 落库，以及 requestId 幂等（重放 / 内容冲突）。
// SMTP 用 memSMTP 后端（mail_test.go），邮件账号用 seedMailAccount 造。

// sendEmailBody 组一发信请求体。
func sendEmailBody(to, subject, body, requestID, mailboxID string) string {
	return fmt.Sprintf(`{"to":%q,"subject":%q,"body":%q,"requestId":%q,"mailboxId":%q}`,
		to, subject, body, requestID, mailboxID)
}

// seedSendEmailFixture 造一条可发信的线索（historical 分支：已存邮箱一致）。
func seedSendEmailFixture(t *testing.T, app *bootstrap.App, teamID, ownerID, leadID, email string) {
	t.Helper()
	seedLead(t, app, model.Lead{
		ID: leadID, Company: "发信测试公司", Country: "美国", Email: email,
		OwnerID: ownerID, TeamID: teamID, Status: "new", Stage: "新线索",
		CreatedAt: time.Now().UTC(),
	})
}

func TestLeadSendEmailSuccessAndReplay(t *testing.T) {
	smtpSrv := &memSMTP{}
	smtpPort := startMemSMTP(t, &memSMTPBackend{m: smtpSrv})

	srv, app := newTestApp(t, devConfigYAML(t))
	token, adminID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-send"
	if err := app.DB.Model(&model.User{}).Where("id = ?", adminID).
		Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	mailboxID := seedMailAccount(t, app, teamID, 0, smtpPort)
	seedSendEmailFixture(t, app, teamID, adminID, "lead-send-1", "client@example.com")

	// ---- 成功路径：historical 分支（to 与已存邮箱一致）----
	body := sendEmailBody("client@example.com", "报价说明",
		"您好，附件是本期报价单，请查收确认。", "req-1", mailboxID)
	status, _, doc := call(t, srv, http.MethodPost, "/api/leads/lead-send-1/send-email", body, token)
	if status != http.StatusOK {
		t.Fatalf("send-email 状态码 = %d，响应 %v", status, doc)
	}

	// sent 对象形状。
	sent, _ := doc["sent"].(map[string]any)
	if sent == nil {
		t.Fatalf("响应缺 sent: %v", doc)
	}
	if sent["status"] != "sent" || sent["simulated"] != false || sent["replayed"] != false {
		t.Errorf("sent 状态三件 = %v / %v / %v", sent["status"], sent["simulated"], sent["replayed"])
	}
	if sent["from"] != "smtp-user@example.com" {
		t.Errorf("sent.from = %v，期望邮件账号地址", sent["from"])
	}
	if sent["senderName"] != "测试邮箱" {
		t.Errorf("sent.senderName = %v，期望账号名兜底", sent["senderName"])
	}
	if sent["to"] != "client@example.com" || sent["company"] != "发信测试公司" || sent["subject"] != "报价说明" {
		t.Errorf("sent 收件人三件 = %v / %v / %v", sent["to"], sent["company"], sent["subject"])
	}
	if id, _ := sent["id"].(string); id == "" {
		t.Errorf("sent.id 为空")
	}
	if msgID, _ := sent["messageId"].(string); msgID == "" {
		t.Errorf("sent.messageId 为空")
	}

	// lead 回写：status new→following、lastActivityAt=「刚刚」。
	lead, _ := doc["lead"].(map[string]any)
	if lead["status"] != "following" || lead["lastActivityAt"] != "刚刚" {
		t.Errorf("线索回写 = %v / %v", lead["status"], lead["lastActivityAt"])
	}
	// activity：邮件发送文案。
	activity, _ := doc["activity"].(map[string]any)
	if activity["content"] != "邮件发送：报价说明" || activity["type"] != "email" {
		t.Errorf("activity = %v / %v", activity["content"], activity["type"])
	}

	// SMTP 实收一封。
	if n := smtpSrv.count(); n != 1 {
		t.Fatalf("SMTP 收信数 = %d，期望 1", n)
	}

	// ---- outbound_email_logs 落库断言 ----
	var logRow model.OutboundEmailLog
	if err := app.DB.Where("request_id = ?", "req-1").First(&logRow).Error; err != nil {
		t.Fatalf("outbound_email_logs 未落库: %v", err)
	}
	if logRow.DispatchStatus != "sent" || logRow.Recipient != "client@example.com" ||
		logRow.EntityType != "lead" || logRow.PayloadHash == "" {
		t.Errorf("台账行 = status:%s recipient:%s entity:%s hash:%q",
			logRow.DispatchStatus, logRow.Recipient, logRow.EntityType, logRow.PayloadHash)
	}
	// ---- prospect_touchpoints 落库断言（requestId 带 send: 前缀）----
	var tpRow model.ProspectTouchpoint
	if err := app.DB.Where("request_id = ?", "send:req-1").First(&tpRow).Error; err != nil {
		t.Fatalf("prospect_touchpoints 未落库: %v", err)
	}
	if tpRow.EventType != "send" || tpRow.Direction != "outbound" || tpRow.LeadID != "lead-send-1" {
		t.Errorf("触点行 = event:%s dir:%s lead:%s", tpRow.EventType, tpRow.Direction, tpRow.LeadID)
	}

	// ---- 幂等重放：同 requestId 同内容 → replayed=true，不再发信、不写新留痕 ----
	status, _, doc = call(t, srv, http.MethodPost, "/api/leads/lead-send-1/send-email", body, token)
	if status != http.StatusOK {
		t.Fatalf("重放状态码 = %d，响应 %v", status, doc)
	}
	sent, _ = doc["sent"].(map[string]any)
	if sent["replayed"] != true {
		t.Errorf("重放 replayed = %v，期望 true", sent["replayed"])
	}
	if sent["id"] != logRow.ID {
		t.Errorf("重放 sent.id = %v，期望原台账 %s", sent["id"], logRow.ID)
	}
	if n := smtpSrv.count(); n != 1 {
		t.Errorf("重放后 SMTP 收信数 = %d，期望仍为 1", n)
	}
	var actCount, tpCount int64
	app.DB.Model(&model.LeadActivity{}).Where("lead_id = ?", "lead-send-1").Count(&actCount)
	app.DB.Model(&model.ProspectTouchpoint{}).Where("lead_id = ?", "lead-send-1").Count(&tpCount)
	if actCount != 1 || tpCount != 1 {
		t.Errorf("重放不应新增留痕：activity=%d touchpoint=%d", actCount, tpCount)
	}

	// ---- 幂等冲突：同 requestId 不同内容 → 409 IDEMPOTENCY_CONFLICT ----
	conflict := sendEmailBody("client@example.com", "报价说明(改)",
		"您好，附件是修订版报价单，请查收确认。", "req-1", mailboxID)
	status, _, doc = call(t, srv, http.MethodPost, "/api/leads/lead-send-1/send-email", conflict, token)
	if status != http.StatusConflict {
		t.Fatalf("幂等冲突状态码 = %d，响应 %v", status, doc)
	}
	if doc["message"] != "该 requestId 已用于不同邮件内容" || doc["code"] != "OUTBOUND_EMAIL_IDEMPOTENCY_CONFLICT" {
		t.Errorf("幂等冲突错误体 = %v / %v", doc["message"], doc["code"])
	}
}

func TestLeadSendEmailEligibilityFailures(t *testing.T) {
	smtpPort := startMemSMTP(t, &memSMTPBackend{m: &memSMTP{}})

	srv, app := newTestApp(t, devConfigYAML(t))
	token, adminID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-send-guard"
	if err := app.DB.Model(&model.User{}).Where("id = ?", adminID).
		Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	mailboxID := seedMailAccount(t, app, teamID, 0, smtpPort)

	// ---- 404：线索不存在 ----
	body := sendEmailBody("client@example.com", "主题", "正文正文正文正文正文。", "req-404", mailboxID)
	status, _, doc := call(t, srv, http.MethodPost, "/api/leads/lead-ghost/send-email", body, token)
	if status != http.StatusNotFound || doc["message"] != "线索不存在、已删除或无权访问" {
		t.Errorf("404 分支 = %d / %v", status, doc["message"])
	}

	// ---- 403：非归属（线索挂在同事名下，管理员可见但不是归属人）----
	createAccount(t, app, "peer@example.com", "peer123", "sales")
	if err := app.DB.Model(&model.User{}).Where("email = ?", "peer@example.com").
		Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置同事: %v", err)
	}
	var peerID string
	app.DB.Model(&model.User{}).Where("email = ?", "peer@example.com").Pluck("id", &peerID)
	seedSendEmailFixture(t, app, teamID, peerID, "lead-foreign", "client@example.com")
	status, _, doc = call(t, srv, http.MethodPost, "/api/leads/lead-foreign/send-email", body, token)
	if status != http.StatusForbidden {
		t.Errorf("非归属状态码 = %d，期望 403（响应 %v）", status, doc)
	}
	if doc["message"] != "只有对象归属业务员可以发起真实外联" || doc["code"] != "PROSPECT_OUTREACH_NOT_OWNED" {
		t.Errorf("非归属错误体 = %v / %v", doc["message"], doc["code"])
	}

	// ---- 404：删除态（Node 的 lead-not-found 分支含 deletedAt，plan §1.18）----
	seedSendEmailFixture(t, app, teamID, adminID, "lead-dead", "client@example.com")
	dead := time.Now().UTC()
	app.DB.Model(&model.Lead{}).Where("id = ?", "lead-dead").
		Update("deleted_at", dead)
	status, _, doc = call(t, srv, http.MethodPost, "/api/leads/lead-dead/send-email", body, token)
	if status != http.StatusNotFound || doc["message"] != "线索不存在、已删除或无权访问" {
		t.Errorf("删除态分支 = %d / %v", status, doc["message"])
	}

	// ---- 409：无效态 ----
	seedSendEmailFixture(t, app, teamID, adminID, "lead-invalid", "client@example.com")
	app.DB.Model(&model.Lead{}).Where("id = ?", "lead-invalid").Update("status", "invalid")
	status, _, doc = call(t, srv, http.MethodPost, "/api/leads/lead-invalid/send-email", body, token)
	if status != http.StatusConflict {
		t.Errorf("无效态状态码 = %d，期望 409（响应 %v）", status, doc)
	}
	if doc["message"] != "线索已删除或标记为无效，不能发起外联" || doc["code"] != "PROSPECT_OUTREACH_DO_NOT_CONTACT" {
		t.Errorf("无效态错误体 = %v / %v", doc["message"], doc["code"])
	}

	// ---- 400：historical 无已存邮箱 ----
	seedSendEmailFixture(t, app, teamID, adminID, "lead-noemail", "")
	status, _, doc = call(t, srv, http.MethodPost, "/api/leads/lead-noemail/send-email", body, token)
	if status != http.StatusBadRequest {
		t.Errorf("无邮箱状态码 = %d，期望 400（响应 %v）", status, doc)
	}
	if doc["message"] != "历史 CRM 对象没有可用的已保存联系方式" || doc["code"] != "PROSPECT_OUTREACH_RECIPIENT_MISSING" {
		t.Errorf("无邮箱错误体 = %v / %v", doc["message"], doc["code"])
	}

	// ---- 400：CHANNEL_MISMATCH（to 与已存邮箱不一致）----
	seedSendEmailFixture(t, app, teamID, adminID, "lead-saved", "saved@example.com")
	status, _, doc = call(t, srv, http.MethodPost, "/api/leads/lead-saved/send-email", body, token)
	if status != http.StatusBadRequest {
		t.Errorf("渠道不一致状态码 = %d，期望 400（响应 %v）", status, doc)
	}
	if doc["message"] != "实际收件目标必须与 CRM 中已保存的联系方式一致" || doc["code"] != "PROSPECT_OUTREACH_CHANNEL_MISMATCH" {
		t.Errorf("渠道不一致错误体 = %v / %v", doc["message"], doc["code"])
	}

	// ---- 400：requestId 缺失 ----
	seedSendEmailFixture(t, app, teamID, adminID, "lead-noreq", "client@example.com")
	noReq := sendEmailBody("client@example.com", "主题", "正文正文正文正文正文。", "", mailboxID)
	status, _, doc = call(t, srv, http.MethodPost, "/api/leads/lead-noreq/send-email", noReq, token)
	if status != http.StatusBadRequest {
		t.Errorf("缺 requestId 状态码 = %d，期望 400（响应 %v）", status, doc)
	}
	if doc["message"] != "缺少发信请求编号" || doc["code"] != "OUTBOUND_EMAIL_REQUEST_ID_REQUIRED" {
		t.Errorf("缺 requestId 错误体 = %v / %v", doc["message"], doc["code"])
	}
}

func TestLeadSendEmailLineageAndGuards(t *testing.T) {
	smtpPort := startMemSMTP(t, &memSMTPBackend{m: &memSMTP{}})

	srv, app := newTestApp(t, devConfigYAML(t))
	token, adminID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-send-lineage"
	if err := app.DB.Model(&model.User{}).Where("id = ?", adminID).
		Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	mailboxID := seedMailAccount(t, app, teamID, 0, smtpPort)
	body := sendEmailBody("client@example.com", "主题", "正文正文正文正文正文。", "req-lineage", mailboxID)

	// ---- 409 NOT_RESOLVED：managed（有搜客血缘）但找不到候选 ----
	seedSendEmailFixture(t, app, teamID, adminID, "lead-managed", "client@example.com")
	seedLeadSourceEvent(t, app, "lse-1", "lead-managed", teamID, adminID, "ext-not-match")
	status, _, doc := call(t, srv, http.MethodPost, "/api/leads/lead-managed/send-email", body, token)
	if status != http.StatusConflict {
		t.Errorf("managed 无候选状态码 = %d，期望 409（响应 %v）", status, doc)
	}
	if doc["message"] != "CRM 对象带有搜客血缘，但对应候选资格记录不存在" || doc["code"] != "PROSPECT_OUTREACH_NOT_RESOLVED" {
		t.Errorf("managed 无候选错误体 = %v / %v", doc["message"], doc["code"])
	}

	// ---- 409 NOT_ACTIVE：血缘候选命中但 outreach_state=suppressed ----
	seedSendEmailFixture(t, app, teamID, adminID, "lead-suppressed", "client@example.com")
	seedLeadSourceEvent(t, app, "lse-2", "lead-suppressed", teamID, adminID, "tp-sup")
	opp := model.WebsiteOpportunity{
		ID: "opp-sup", Company: "抑制企业", OwnerID: adminID, TeamID: teamID,
		LeadID: strPtr("lead-suppressed"), TenantProspectID: strPtr("tp-sup"),
		OutreachState: strPtr("suppressed"), CreatedAt: time.Now().UTC(),
	}
	if err := app.DB.Create(&opp).Error; err != nil {
		t.Fatalf("造网站商机: %v", err)
	}
	status, _, doc = call(t, srv, http.MethodPost, "/api/leads/lead-suppressed/send-email", body, token)
	if status != http.StatusConflict {
		t.Errorf("suppressed 状态码 = %d，期望 409（响应 %v）", status, doc)
	}
	if doc["message"] != "搜客对象当前处于排除、抑制或不可联系状态" || doc["code"] != "PROSPECT_OUTREACH_NOT_ACTIVE" {
		t.Errorf("suppressed 错误体 = %v / %v", doc["message"], doc["code"])
	}

	// ---- 400：风控同域 10 分钟窗口（已有 5 封同域发信）----
	seedSendEmailFixture(t, app, teamID, adminID, "lead-guard", "client@example.com")
	now := time.Now().UTC()
	for i := 0; i < 5; i++ {
		row := model.OutboundEmailLog{
			ID: fmt.Sprintf("oel-guard-%d", i), TeamID: teamID, OwnerID: adminID,
			MessageID: fmt.Sprintf("gj-guard-%d", i), EntityType: "lead", EntityID: "lead-guard",
			Recipient: "other@example.com", Subject: "历史", SentAt: now, CreatedAt: now,
			RequestID: fmt.Sprintf("guard-%d", i), PayloadHash: "x", DispatchStatus: "sent",
		}
		if err := app.DB.Create(&row).Error; err != nil {
			t.Fatalf("造台账行: %v", err)
		}
	}
	status, _, doc = call(t, srv, http.MethodPost, "/api/leads/lead-guard/send-email", body, token)
	if status != http.StatusBadRequest {
		t.Errorf("风控状态码 = %d，期望 400（响应 %v）", status, doc)
	}
	if msg, _ := doc["message"].(string); !strings.HasPrefix(msg, "发信保护：") {
		t.Errorf("风控文案前缀 = %v，期望以「发信保护：」开头", doc["message"])
	}
}

// seedLeadSourceEvent 造一条搜客转化来源事件（managed 血缘判定用）。
func seedLeadSourceEvent(t *testing.T, app *bootstrap.App, id, leadID, teamID, ownerID, externalID string) {
	t.Helper()
	now := time.Now().UTC()
	ev := model.LeadSourceEvent{
		ID: id, LeadID: leadID, SourceType: "outbound", Channel: "prospect_conversion",
		ExternalID: externalID, OccurredAt: now, ReceivedAt: now,
		RawPayload: fmt.Sprintf(`{"prospectId":%q}`, externalID),
		OwnerID:    ownerID, TeamID: teamID,
	}
	if err := app.DB.Create(&ev).Error; err != nil {
		t.Fatalf("造来源事件 %s: %v", id, err)
	}
}
