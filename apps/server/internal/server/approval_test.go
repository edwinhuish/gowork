package server_test

// 审批域（TODO C4）的验收测试：主链路（草稿→校验→发布→发起→同意→approved）、
// 拒绝、撤回、转交/加签/评论/催办，以及越权与重复发布。
//
// 造数方式与 iam_mgmt_test.go 对齐：newTestApp + seedIam 种租户与角色，
// 审批人账号走成员创建 API（roleId=role-sales），再由 service 的
// membership() 换算成员身份。

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"example.com/app/internal/bootstrap"
	"example.com/app/internal/model"
)

// approvalDraftBody 是单审批人流程的请求体（specific_member 策略，single 模式）。
// 只有审批节点：normalizeApprovalGraph 会自动补开始 / 结束节点与连线。
func approvalDraftBody(code, approverMembershipID string) string {
	return fmt.Sprintf(`{
		"code": %q,
		"name": "合同审批",
		"businessType": "contract",
		"nodes": [
			{"id":"n-approval","type":"approval","name":"主管审批",
			 "approverStrategy":"specific_member","approvalMode":"single",
			 "approverConfig":{"membershipIds":[%q],"allowSelfApproval":false}}
		],
		"edges": []
	}`, code, approverMembershipID)
}

// createPublishedWorkflow 创建并发布一个单审批人流程，返回 workflow id。
func createPublishedWorkflow(t *testing.T, srv *httptest.Server, token, code, approverMembershipID string) string {
	t.Helper()
	status, _, doc := call(t, srv, http.MethodPost, "/api/v1/approval-workflows",
		approvalDraftBody(code, approverMembershipID), token)
	if status != http.StatusOK {
		t.Fatalf("创建流程草稿状态码 = %d（响应 %v）", status, doc)
	}
	workflowID, _ := doc["workflow"].(map[string]any)["id"].(string)
	status, _, doc = call(t, srv, http.MethodPost,
		"/api/v1/approval-workflows/"+workflowID+"/publish", "", token)
	if status != http.StatusOK {
		t.Fatalf("发布流程状态码 = %d（响应 %v）", status, doc)
	}
	return workflowID
}

// startInstance 以 admin 身份发起审批，返回 (instanceID, 首个任务 ID, doc)。
func startInstance(t *testing.T, srv *httptest.Server, token, workflowID, businessID, idemKey string) (string, string, map[string]any) {
	t.Helper()
	body := fmt.Sprintf(
		`{"workflowId":%q,"businessId":%q,"title":"审批单","summary":"待审批","idempotencyKey":%q}`,
		workflowID, businessID, idemKey)
	status, _, doc := call(t, srv, http.MethodPost, "/api/v1/approval-instances", body, token)
	if status != http.StatusOK {
		t.Fatalf("发起审批状态码 = %d（响应 %v）", status, doc)
	}
	instanceID, _ := doc["instance"].(map[string]any)["id"].(string)
	tasks, _ := doc["tasks"].([]any)
	if len(tasks) == 0 {
		t.Fatalf("发起审批响应缺任务: %v", doc)
	}
	taskID, _ := tasks[0].(map[string]any)["id"].(string)
	return instanceID, taskID, doc
}

// seedAdminMembership 给 admin 账号补一行 active 成员身份
// （审批域的可见性与动作都挂在成员身份上）。
func seedAdminMembership(t *testing.T, app *bootstrap.App, tenantID string) string {
	t.Helper()
	memberID := "mem-ap-admin"
	if err := app.DB.Create(&model.TenantMembership{
		ID: memberID, TenantID: tenantID, UserID: "test-admin@example.com",
		Status: "active",
	}).Error; err != nil {
		t.Fatalf("种 admin 成员身份: %v", err)
	}
	return memberID
}

// 场景 1：创建草稿 → 校验 → 发布 → 发起 → 同意 → approved 终态；越权 403。
func TestApprovalFullApproveChain(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	tenantID, roleID := seedIam(t, app, false)
	seedAdminMembership(t, app, tenantID)
	token, _ := login(t, srv, "admin@example.com", "admin123")
	_ = tenantID

	// 造审批人成员（申请人 = admin 自己）。
	status, _, doc := call(t, srv, http.MethodPost, "/api/v1/members", fmt.Sprintf(
		`{"name":"审批人","email":"approver@example.com","password":"password123","roleId":%q}`, roleID), token)
	if status != http.StatusOK {
		t.Fatalf("创建审批人成员状态码 = %d（响应 %v）", status, doc)
	}
	approverMem, _ := doc["data"].(map[string]any)["membershipId"].(string)
	if approverMem == "" {
		t.Fatalf("创建成员响应缺 membershipId: %v", doc)
	}
	approverToken, _ := login(t, srv, "approver@example.com", "password123")

	// 创建草稿。
	status, _, doc = call(t, srv, http.MethodPost, "/api/v1/approval-workflows",
		approvalDraftBody("contract-v1", approverMem), token)
	if status != http.StatusOK {
		t.Fatalf("创建流程草稿状态码 = %d（响应 %v）", status, doc)
	}
	workflow, _ := doc["workflow"].(map[string]any)
	workflowID, _ := workflow["id"].(string)
	if wfStatus, _ := workflow["status"].(string); wfStatus != "draft" {
		t.Fatalf("新流程状态 = %v，期望 draft", wfStatus)
	}
	if nodes, _ := workflow["nodes"].([]any); len(nodes) != 3 {
		t.Fatalf("规范化后节点数 = %d，期望 3（自动补开始/结束）", len(nodes))
	}

	// 校验。
	status, _, doc = call(t, srv, http.MethodPost,
		"/api/v1/approval-workflows/"+workflowID+"/validate", "", token)
	if status != http.StatusOK {
		t.Fatalf("校验流程状态码 = %d（响应 %v）", status, doc)
	}
	if valid, _ := doc["valid"].(bool); !valid {
		t.Fatalf("校验结果应为 valid=true: %v", doc["issues"])
	}

	// 发布。
	status, _, doc = call(t, srv, http.MethodPost,
		"/api/v1/approval-workflows/"+workflowID+"/publish", "", token)
	if status != http.StatusOK {
		t.Fatalf("发布流程状态码 = %d（响应 %v）", status, doc)
	}
	workflow, _ = doc["workflow"].(map[string]any)
	if wfStatus, _ := workflow["status"].(string); wfStatus != "active" {
		t.Fatalf("发布后流程状态 = %v，期望 active", wfStatus)
	}

	// 发起。
	status, _, doc = call(t, srv, http.MethodPost, "/api/v1/approval-instances", fmt.Sprintf(
		`{"workflowId":%q,"businessId":"biz-1","title":"季度合同","summary":"需要审批","idempotencyKey":"idem-1"}`,
		workflowID), token)
	if status != http.StatusOK {
		t.Fatalf("发起审批状态码 = %d（响应 %v）", status, doc)
	}
	instance, _ := doc["instance"].(map[string]any)
	instanceID, _ := instance["id"].(string)
	if s, _ := instance["status"].(string); s != "running" {
		t.Fatalf("新实例状态 = %v，期望 running", s)
	}
	tasks, _ := doc["tasks"].([]any)
	if len(tasks) != 1 {
		t.Fatalf("首节点任务数 = %d，期望 1: %v", len(tasks), doc)
	}
	task0, _ := tasks[0].(map[string]any)
	taskID, _ := task0["id"].(string)
	if assignee, _ := task0["assigneeMembershipId"].(string); assignee != approverMem {
		t.Fatalf("任务审批人 = %v，期望 %s", assignee, approverMem)
	}

	// 越权：admin 发起的实例，admin 不是审批人 → 403。
	status, _, doc = call(t, srv, http.MethodPost,
		"/api/v1/approval-tasks/"+taskID+"/approve", `{"comment":"越权"}`, token)
	if status != http.StatusForbidden {
		t.Fatalf("非审批人审批状态码 = %d，期望 403（响应 %v）", status, doc)
	}

	// 审批人同意（带乐观锁版本号）。
	status, _, doc = call(t, srv, http.MethodPost,
		"/api/v1/approval-tasks/"+taskID+"/approve", `{"comment":"同意","version":1}`, approverToken)
	if status != http.StatusOK {
		t.Fatalf("同意审批状态码 = %d（响应 %v）", status, doc)
	}
	instance, _ = doc["instance"].(map[string]any)
	if s, _ := instance["status"].(string); s != "approved" {
		t.Fatalf("同意后实例状态 = %v，期望 approved", s)
	}

	// 终态再审批 → 409。
	status, _, doc = call(t, srv, http.MethodPost,
		"/api/v1/approval-tasks/"+taskID+"/approve", `{"comment":"再同意"}`, approverToken)
	if status != http.StatusConflict {
		t.Fatalf("终态再审批状态码 = %d，期望 409（响应 %v）", status, doc)
	}

	// 出站事件落了一条 approved。
	var outbox int64
	app.DB.Model(&model.ApprovalOutboxEvent{}).
		Where("instance_id = ? AND event_type = ?", instanceID, "approval.instance.completed").
		Count(&outbox)
	if outbox != 1 {
		t.Fatalf("approved 后出站事件数 = %d，期望 1", outbox)
	}
}

// 场景 2：拒绝链路——发起后拒绝，实例 rejected、pending 任务被取消。
func TestApprovalRejectChain(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	tenantID, roleID := seedIam(t, app, false)
	seedAdminMembership(t, app, tenantID)
	token, _ := login(t, srv, "admin@example.com", "admin123")
	status, _, doc := call(t, srv, http.MethodPost, "/api/v1/members", fmt.Sprintf(
		`{"name":"拒绝人","email":"rejecter@example.com","password":"password123","roleId":%q}`, roleID), token)
	approverMem, _ := doc["data"].(map[string]any)["membershipId"].(string)
	approverToken, _ := login(t, srv, "rejecter@example.com", "password123")

	status, _, doc = call(t, srv, http.MethodPost, "/api/v1/approval-workflows",
		approvalDraftBody("contract-r", approverMem), token)
	workflowID, _ := doc["workflow"].(map[string]any)["id"].(string)
	status, _, _ = call(t, srv, http.MethodPost,
		"/api/v1/approval-workflows/"+workflowID+"/publish", "", token)
	if status != http.StatusOK {
		t.Fatalf("发布流程状态码 = %d", status)
	}
	_, taskID, _ := startInstance(t, srv, token, workflowID, "biz-2", "idem-r")

	status, _, doc = call(t, srv, http.MethodPost,
		"/api/v1/approval-tasks/"+taskID+"/reject", `{"comment":"金额超限"}`, approverToken)
	if status != http.StatusOK {
		t.Fatalf("拒绝审批状态码 = %d（响应 %v）", status, doc)
	}
	if s, _ := doc["instance"].(map[string]any)["status"].(string); s != "rejected" {
		t.Fatalf("拒绝后实例状态 = %v，期望 rejected", s)
	}
	// 所有 pending 任务被取消。
	var pending int64
	app.DB.Model(&model.ApprovalTask{}).
		Where("instance_id = ? AND status = ?", doc["instance"].(map[string]any)["id"], "pending").
		Count(&pending)
	if pending != 0 {
		t.Fatalf("拒绝后仍有 %d 个 pending 任务", pending)
	}
}

// 场景 3：撤回——发起人撤回 running 实例；再撤回回 409；催办终态回 409。
func TestApprovalWithdraw(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	tenantID, roleID := seedIam(t, app, false)
	seedAdminMembership(t, app, tenantID)
	token, _ := login(t, srv, "admin@example.com", "admin123")
	status, _, doc := call(t, srv, http.MethodPost, "/api/v1/members", fmt.Sprintf(
		`{"name":"撤回审批人","email":"withdraw-approver@example.com","password":"password123","roleId":%q}`, roleID), token)
	approverMem, _ := doc["data"].(map[string]any)["membershipId"].(string)

	status, _, doc = call(t, srv, http.MethodPost, "/api/v1/approval-workflows",
		approvalDraftBody("contract-w", approverMem), token)
	workflowID, _ := doc["workflow"].(map[string]any)["id"].(string)
	call(t, srv, http.MethodPost, "/api/v1/approval-workflows/"+workflowID+"/publish", "", token)
	instanceID, _, _ := startInstance(t, srv, token, workflowID, "biz-3", "idem-w")

	status, _, doc = call(t, srv, http.MethodPost,
		"/api/v1/approval-instances/"+instanceID+"/withdraw", "", token)
	if status != http.StatusOK {
		t.Fatalf("撤回状态码 = %d（响应 %v）", status, doc)
	}
	if s, _ := doc["instance"].(map[string]any)["status"].(string); s != "withdrawn" {
		t.Fatalf("撤回后实例状态 = %v，期望 withdrawn", s)
	}
	// 再撤回 → 409。
	status, _, doc = call(t, srv, http.MethodPost,
		"/api/v1/approval-instances/"+instanceID+"/withdraw", "", token)
	if status != http.StatusConflict {
		t.Fatalf("重复撤回状态码 = %d，期望 409（响应 %v）", status, doc)
	}
	// 终态催办 → 409。
	status, _, doc = call(t, srv, http.MethodPost,
		"/api/v1/approval-instances/"+instanceID+"/remind", `{"comment":"催一下"}`, token)
	if status != http.StatusConflict {
		t.Fatalf("终态催办状态码 = %d，期望 409（响应 %v）", status, doc)
	}
}

// 场景 4：转交 / 加签 / 评论 / 催办各成功一次。
func TestApprovalTaskActions(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	tenantID, roleID := seedIam(t, app, false)
	seedAdminMembership(t, app, tenantID)
	token, _ := login(t, srv, "admin@example.com", "admin123")

	// 操作人 A（初始审批人）、操作人 B（转交接收人）。
	status, _, doc := call(t, srv, http.MethodPost, "/api/v1/members", fmt.Sprintf(
		`{"name":"操作人A","email":"actor-a@example.com","password":"password123","roleId":%q}`, roleID), token)
	aMem, _ := doc["data"].(map[string]any)["membershipId"].(string)
	status, _, doc = call(t, srv, http.MethodPost, "/api/v1/members", fmt.Sprintf(
		`{"name":"操作人B","email":"actor-b@example.com","password":"password123","roleId":%q}`, roleID), token)
	bMem, _ := doc["data"].(map[string]any)["membershipId"].(string)
	aToken, _ := login(t, srv, "actor-a@example.com", "password123")
	bToken, _ := login(t, srv, "actor-b@example.com", "password123")

	status, _, doc = call(t, srv, http.MethodPost, "/api/v1/approval-workflows",
		approvalDraftBody("contract-a", aMem), token)
	workflowID, _ := doc["workflow"].(map[string]any)["id"].(string)
	call(t, srv, http.MethodPost, "/api/v1/approval-workflows/"+workflowID+"/publish", "", token)
	instanceID, taskID, doc := startInstance(t, srv, token, workflowID, "biz-4", "idem-a")
	nodeID, _ := doc["tasks"].([]any)[0].(map[string]any)["nodeId"].(string)

	// 催办成功。
	status, _, doc = call(t, srv, http.MethodPost,
		"/api/v1/approval-instances/"+instanceID+"/remind", `{"comment":"请尽快处理"}`, token)
	if status != http.StatusOK {
		t.Fatalf("催办状态码 = %d（响应 %v）", status, doc)
	}
	if ok, _ := doc["ok"].(bool); !ok {
		t.Fatalf("催办响应 ok != true: %v", doc)
	}

	// 评论成功。
	status, _, doc = call(t, srv, http.MethodPost,
		"/api/v1/approval-tasks/"+taskID+"/comment", `{"comment":"材料已补齐"}`, aToken)
	if status != http.StatusOK {
		t.Fatalf("评论状态码 = %d（响应 %v）", status, doc)
	}
	// 空评论 → 400。
	status, _, _ = call(t, srv, http.MethodPost,
		"/api/v1/approval-tasks/"+taskID+"/comment", `{"comment":"  "}`, aToken)
	if status != http.StatusBadRequest {
		t.Fatalf("空评论状态码 = %d，期望 400", status)
	}

	// 转交给操作人 B。
	status, _, doc = call(t, srv, http.MethodPost,
		"/api/v1/approval-tasks/"+taskID+"/transfer",
		fmt.Sprintf(`{"membershipId":%q,"comment":"出差中"}`, bMem), aToken)
	if status != http.StatusOK {
		t.Fatalf("转交状态码 = %d（响应 %v）", status, doc)
	}
	// 转交后 A 不再是审批人 → 403。
	status, _, doc = call(t, srv, http.MethodPost,
		"/api/v1/approval-tasks/"+taskID+"/add-approver",
		fmt.Sprintf(`{"membershipId":%q}`, bMem), aToken)
	if status != http.StatusForbidden {
		t.Fatalf("转交后原审批人加签状态码 = %d，期望 403（响应 %v）", status, doc)
	}
	// B 加签 C → 同节点多一个 pending 任务。
	status, _, doc = call(t, srv, http.MethodPost, "/api/v1/members", fmt.Sprintf(
		`{"name":"操作人C","email":"actor-c@example.com","password":"password123","roleId":%q}`, roleID), token)
	cMem, _ := doc["data"].(map[string]any)["membershipId"].(string)
	status, _, doc = call(t, srv, http.MethodPost,
		"/api/v1/approval-tasks/"+taskID+"/add-approver",
		fmt.Sprintf(`{"membershipId":%q}`, cMem), bToken)
	if status != http.StatusOK {
		t.Fatalf("加签状态码 = %d（响应 %v）", status, doc)
	}
	var pending int64
	app.DB.Model(&model.ApprovalTask{}).
		Where("instance_id = ? AND node_id = ? AND status = ?", instanceID, nodeID, "pending").
		Count(&pending)
	if pending != 2 {
		t.Fatalf("加签后 pending 任务数 = %d，期望 2", pending)
	}
}

// 场景 5：越权访问——非审批人 / 非发起人看不到别人的实例（404）。
func TestApprovalForbiddenAccess(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	tenantID, roleID := seedIam(t, app, false)
	seedAdminMembership(t, app, tenantID)
	token, _ := login(t, srv, "admin@example.com", "admin123")
	status, _, doc := call(t, srv, http.MethodPost, "/api/v1/members", fmt.Sprintf(
		`{"name":"审批人X","email":"viewer-x@example.com","password":"password123","roleId":%q}`, roleID), token)
	xMem, _ := doc["data"].(map[string]any)["membershipId"].(string)
	status, _, doc = call(t, srv, http.MethodPost, "/api/v1/members", fmt.Sprintf(
		`{"name":"路人Y","email":"viewer-y@example.com","password":"password123","roleId":%q}`, roleID), token)
	yMem, _ := doc["data"].(map[string]any)["membershipId"].(string)
	yToken, _ := login(t, srv, "viewer-y@example.com", "password123")

	status, _, doc = call(t, srv, http.MethodPost, "/api/v1/approval-workflows",
		approvalDraftBody("contract-x", xMem), token)
	workflowID, _ := doc["workflow"].(map[string]any)["id"].(string)
	call(t, srv, http.MethodPost, "/api/v1/approval-workflows/"+workflowID+"/publish", "", token)
	instanceID, taskID, _ := startInstance(t, srv, token, workflowID, "biz-5", "idem-x")

	// 路人 Y 看实例详情 → 404（不暴露存在性）。
	status, _, doc = call(t, srv, http.MethodGet,
		"/api/v1/approval-instances/"+instanceID, "", yToken)
	if status != http.StatusNotFound {
		t.Fatalf("路人看实例详情状态码 = %d，期望 404（响应 %v）", status, doc)
	}
	// 路人 Y 审批 → 403。
	status, _, doc = call(t, srv, http.MethodPost,
		"/api/v1/approval-tasks/"+taskID+"/approve", `{"comment":"越权"}`, yToken)
	if status != http.StatusForbidden {
		t.Fatalf("路人审批状态码 = %d，期望 403（响应 %v）", status, doc)
	}
	// 路人 Y 的任务列表为空（不包含别人的任务）。
	status, _, doc = call(t, srv, http.MethodGet, "/api/v1/approval-tasks", "", yToken)
	if status != http.StatusOK {
		t.Fatalf("任务列表状态码 = %d", status)
	}
	if tasks, _ := doc["tasks"].([]any); len(tasks) != 0 {
		t.Fatalf("路人任务列表应为空: %v", doc)
	}
	_ = yMem
}

// 场景 6：草稿重复发布——发布后 draft_version_id 清空，再发布回 409；
// 相同 code 再建流程回 409。
func TestApprovalPublishTwice(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	tenantID, roleID := seedIam(t, app, false)
	seedAdminMembership(t, app, tenantID)
	token, _ := login(t, srv, "admin@example.com", "admin123")
	status, _, doc := call(t, srv, http.MethodPost, "/api/v1/members", fmt.Sprintf(
		`{"name":"发布审批人","email":"pub-approver@example.com","password":"password123","roleId":%q}`, roleID), token)
	approverMem, _ := doc["data"].(map[string]any)["membershipId"].(string)

	status, _, doc = call(t, srv, http.MethodPost, "/api/v1/approval-workflows",
		approvalDraftBody("contract-p", approverMem), token)
	workflowID, _ := doc["workflow"].(map[string]any)["id"].(string)
	status, _, doc = call(t, srv, http.MethodPost,
		"/api/v1/approval-workflows/"+workflowID+"/publish", "", token)
	if status != http.StatusOK {
		t.Fatalf("首次发布状态码 = %d（响应 %v）", status, doc)
	}
	// 再发布 → 409（当前没有待发布的草稿版本）。
	status, _, doc = call(t, srv, http.MethodPost,
		"/api/v1/approval-workflows/"+workflowID+"/publish", "", token)
	if status != http.StatusConflict {
		t.Fatalf("重复发布状态码 = %d，期望 409（响应 %v）", status, doc)
	}
	// 相同 code 再创建 → 409（流程编码已存在）。
	status, _, doc = call(t, srv, http.MethodPost, "/api/v1/approval-workflows",
		approvalDraftBody("contract-p", approverMem), token)
	if status != http.StatusConflict {
		t.Fatalf("重复编码创建状态码 = %d，期望 409（响应 %v）", status, doc)
	}
}

// 幂等：同 idempotencyKey 的发起请求返回既有实例，不重复创建。
func TestApprovalInstanceIdempotency(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	tenantID, roleID := seedIam(t, app, false)
	seedAdminMembership(t, app, tenantID)
	token, _ := login(t, srv, "admin@example.com", "admin123")
	status, _, doc := call(t, srv, http.MethodPost, "/api/v1/members", fmt.Sprintf(
		`{"name":"幂等审批人","email":"idem-approver@example.com","password":"password123","roleId":%q}`, roleID), token)
	if status != http.StatusOK {
		t.Fatalf("创建幂等审批人状态码 = %d（响应 %v）", status, doc)
	}
	approverMem, _ := doc["data"].(map[string]any)["membershipId"].(string)

	workflowID := createPublishedWorkflow(t, srv, token, "contract-i", approverMem)
	instanceID1, _, _ := startInstance(t, srv, token, workflowID, "biz-i", "idem-same")
	instanceID2, _, _ := startInstance(t, srv, token, workflowID, "biz-i", "idem-same")
	if instanceID1 != instanceID2 {
		t.Fatalf("相同幂等键返回不同实例：%s vs %s", instanceID1, instanceID2)
	}
}
