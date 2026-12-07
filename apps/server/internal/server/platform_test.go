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

// 平台管理面（/api/platform/v1/*，TODO F1）的 HTTP 层用例。
// 权限门禁在 service（requirePlatformPermission 查 platform_* 四表）：
// 默认 admin@example.com 没有 platform_operators 行 → 一律 403；
// 用例里插满四表（operators/roles/permissions/assignments）后再走主流程。

const (
	platformBase = "/api/platform/v1"
	// platformAdminPassword 与 helpers_test 的登录口令一致（12 位以上，走 bootstrap 校验用）。
	platformAdminPassword = "admin123456"
)

// grantPlatformPermission 给一个既有用户插满平台权限四表：
// platform_operators → platform_operator_role_assignments → platform_roles →
// platform_role_permissions。codes 是授予的权限码集合。
func grantPlatformPermission(t *testing.T, app *bootstrap.App, userID string, codes []string) {
	t.Helper()
	db := app.DB
	now := time.Now().UTC()
	op := &model.PlatformOperator{
		ID: "plop-" + userID, UserID: userID, Status: "active",
		MfaRequired: false, CreatedAt: now, UpdatedAt: now,
	}
	if err := db.Create(op).Error; err != nil {
		t.Fatalf("插入 platform_operators: %v", err)
	}
	pr := &model.PlatformRole{
		ID: "plrole-" + userID, Name: "平台管理员", Code: "platform_admin",
		Status: "active", CreatedAt: now, UpdatedAt: now,
	}
	if err := db.Create(pr).Error; err != nil {
		t.Fatalf("插入 platform_roles: %v", err)
	}
	if err := db.Create(&model.PlatformOperatorRoleAssignment{
		ID: "plora-" + userID, OperatorID: op.ID, RoleID: pr.ID,
		Status: "active", CreatedAt: now,
	}).Error; err != nil {
		t.Fatalf("插入 platform_operator_role_assignments: %v", err)
	}
	for i, code := range codes {
		if err := db.Create(&model.PlatformRolePermission{
			ID: fmt.Sprintf("plrp-%s-%d", userID, i), RoleID: pr.ID,
			PermissionCode: code, CreatedAt: now,
		}).Error; err != nil {
			t.Fatalf("插入 platform_role_permissions %s: %v", code, err)
		}
	}
}

// platformSeedPermissions 把权限目录种子写进 permissions 表（tenant create 的
// 模板角色绑定依赖 catalog 代码，不依赖 permissions 表；这里只为稳妥）。
// 实际不需要：seedTenantRoles 用的是 service 包内的 iamPermissionCatalog 常量。

func TestPlatformRequiresOperatorRole(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, _ := login(t, srv, "admin@example.com", "admin123")

	// 默认 admin 没有 platform_operators 行：全部端点 403（不是 401/404）。
	paths := []struct{ method, path string }{
		{http.MethodGet, platformBase + "/overview"},
		{http.MethodGet, platformBase + "/tenants"},
		{http.MethodPost, platformBase + "/tenants"},
		{http.MethodGet, platformBase + "/operators"},
		{http.MethodGet, platformBase + "/support-requests"},
		{http.MethodGet, platformBase + "/audit"},
		{http.MethodGet, platformBase + "/health"},
	}
	for _, p := range paths {
		// Node 的 zod 在路由层先行：body 不合法时未授权也拿 400，
		// 所以写端点用合法 body，才能断言「无权限 → 403」这条门禁。
		body := ""
		if p.method == http.MethodPost {
			body = `{"name":"公司名","code":"ok-code"}`
		}
		status, _, doc := call(t, srv, p.method, p.path, body, token)
		if status != http.StatusForbidden {
			t.Errorf("%s %s 的状态码 = %d，期望 403（响应 %v）", p.method, p.path, status, doc)
		}
		if msg, _ := doc["message"].(string); msg != "当前账号没有该平台运维权限" {
			t.Errorf("%s %s 的 message = %q，期望权限文案", p.method, p.path, msg)
		}
	}
	_ = app
}

func TestPlatformOverviewAndAuditFlow(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")
	grantPlatformPermission(t, app, userID, []string{
		"platform.dashboard.read", "platform.tenant.metadata.read",
		"platform.tenant.create", "platform.audit.read",
	})

	// 总览：空库全 0。
	status, _, doc := call(t, srv, http.MethodGet, platformBase+"/overview", "", token)
	if status != http.StatusOK {
		t.Fatalf("overview 状态码 = %d（响应 %v）", status, doc)
	}
	if _, ok := doc["generatedAt"].(string); !ok {
		t.Errorf("overview 缺 generatedAt: %v", doc)
	}
	metrics, _ := doc["metrics"].(map[string]any)
	if metrics == nil {
		t.Fatalf("overview 缺 metrics: %v", doc)
	}
	if got, _ := metrics["tenantCount"].(float64); got != 0 {
		t.Errorf("空库 tenantCount = %v，期望 0", got)
	}

	// 创建租户主流程。
	status, _, doc = call(t, srv, http.MethodPost, platformBase+"/tenants",
		`{"name":"测试公司","code":"Test-Co"}`, token)
	if status != http.StatusOK {
		t.Fatalf("创建租户状态码 = %d（响应 %v）", status, doc)
	}
	tenant, _ := doc["tenant"].(map[string]any)
	if tenant == nil {
		t.Fatalf("创建租户缺 tenant: %v", doc)
	}
	if code, _ := tenant["code"].(string); code != "test-co" {
		t.Errorf("租户编码 = %q，期望转小写 test-co", code)
	}
	if plan, _ := tenant["planCode"].(string); plan != "beta" {
		t.Errorf("缺省 planCode = %q，期望 beta", plan)
	}
	if seat, _ := tenant["seatLimit"].(float64); seat != 50 {
		t.Errorf("缺省 seatLimit = %v，期望 50", seat)
	}
	if st, _ := tenant["status"].(string); st != "trial" {
		t.Errorf("创建后 status = %q，期望 trial", st)
	}

	// 租户列表出现新租户，成员计数为 0。
	status, _, doc = call(t, srv, http.MethodGet, platformBase+"/tenants", "", token)
	if status != http.StatusOK {
		t.Fatalf("tenants 状态码 = %d（响应 %v）", status, doc)
	}
	list, _ := doc["tenants"].([]any)
	if len(list) != 1 {
		t.Fatalf("tenants 长度 = %d，期望 1（响应 %v）", len(list), doc)
	}

	// 审计：创建租户的动作已落 audit。
	status, _, doc = call(t, srv, http.MethodGet, platformBase+"/audit?limit=10", "", token)
	if status != http.StatusOK {
		t.Fatalf("audit 状态码 = %d（响应 %v）", status, doc)
	}
	events, _ := doc["events"].([]any)
	if len(events) != 1 {
		t.Fatalf("audit 事件数 = %d，期望 1（响应 %v）", len(events), doc)
	}
	evt, _ := events[0].(map[string]any)
	if code, _ := evt["actionCode"].(string); code != "platform.tenant.create" {
		t.Errorf("audit actionCode = %q，期望 platform.tenant.create", code)
	}
	if name, _ := evt["actorName"].(string); name == "" {
		t.Errorf("audit 缺 actorName: %v", evt)
	}
}

func TestPlatformTenantCreateValidation(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")
	grantPlatformPermission(t, app, userID, []string{"platform.tenant.create"})

	cases := []struct{ name, body string }{
		{"名称过短", `{"name":"A","code":"ok-code"}`},
		{"编码不合法", `{"name":"公司名","code":"Bad Code!"}`},
		{"原因过短", `{"name":"公司名","code":"ok-code","reason":"短"}`},
	}
	for _, c := range cases {
		status, _, doc := call(t, srv, http.MethodPost, platformBase+"/tenants", c.body, token)
		if status != http.StatusBadRequest {
			t.Errorf("%s 的状态码 = %d，期望 400（响应 %v）", c.name, status, doc)
		}
		if msg, _ := doc["message"].(string); msg != "公司名称或公司编码格式无效" {
			t.Errorf("%s 的 message = %q", c.name, msg)
		}
	}

	// seatLimit/planCode 越界不报错：对齐 Node 的钳制/截断语义。
	longPlan := strings.Repeat("超", 45)
	status2, _, doc2 := call(t, srv, http.MethodPost, platformBase+"/tenants",
		fmt.Sprintf(`{"name":"公司名","code":"clamp-code","seatLimit":20000,"planCode":%q}`, longPlan), token)
	if status2 != http.StatusOK {
		t.Fatalf("钳制用例状态码 = %d（响应 %v）", status2, doc2)
	}
	tenant, _ := doc2["tenant"].(map[string]any)
	if sl, _ := tenant["seatLimit"].(float64); sl != 10000 {
		t.Errorf("seatLimit 钳制后 = %v，期望 10000", sl)
	}
	if pc, _ := tenant["planCode"].(string); len([]rune(pc)) != 40 {
		t.Errorf("planCode 截断后 rune 数 = %d，期望 40", len([]rune(pc)))
	}

	// 编码冲突：同 code 再建一次 → 409。
	call(t, srv, http.MethodPost, platformBase+"/tenants", `{"name":"公司一","code":"dup-code"}`, token)
	status, _, doc := call(t, srv, http.MethodPost, platformBase+"/tenants", `{"name":"公司二","code":"dup-code"}`, token)
	if status != http.StatusConflict {
		t.Errorf("重复编码状态码 = %d，期望 409（响应 %v）", status, doc)
	}
}

func TestPlatformTenantStatusAndSupport(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")
	grantPlatformPermission(t, app, userID, []string{
		"platform.tenant.create", "platform.tenant.suspend", "platform.tenant.restore",
		"platform.support.request.create", "platform.support.request.approve",
		"platform.support.session.start",
	})

	// 建租户拿 id。
	_, _, doc := call(t, srv, http.MethodPost, platformBase+"/tenants", `{"name":"状态公司","code":"status-co"}`, token)
	tenant, _ := doc["tenant"].(map[string]any)
	tenantID, _ := tenant["id"].(string)

	// suspend：reason 过短 → 400。
	status, _, doc := call(t, srv, http.MethodPost, platformBase+"/tenants/"+tenantID+"/suspend",
		`{"reason":"短"}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("suspend reason 过短状态码 = %d，期望 400", status)
	}
	status, _, doc = call(t, srv, http.MethodPost, platformBase+"/tenants/"+tenantID+"/suspend",
		`{"reason":"暂停该公司的试用期"}`, token)
	if status != http.StatusOK {
		t.Fatalf("suspend 状态码 = %d（响应 %v）", status, doc)
	}
	if st, _ := doc["status"].(string); st != "suspended" {
		t.Errorf("suspend 后 status = %q，期望 suspended", st)
	}
	status, _, doc = call(t, srv, http.MethodPost, platformBase+"/tenants/"+tenantID+"/restore",
		`{"reason":"恢复该公司的正常使用"}`, token)
	if status != http.StatusOK {
		t.Fatalf("restore 状态码 = %d（响应 %v）", status, doc)
	}
	if st, _ := doc["status"].(string); st != "active" {
		t.Errorf("restore 后 status = %q，期望 active", st)
	}

	// 不存在的租户 → 404。
	status, _, doc = call(t, srv, http.MethodPost, platformBase+"/tenants/tenant-none/suspend",
		`{"reason":"暂停一个不存在的公司"}`, token)
	if status != http.StatusNotFound {
		t.Errorf("不存在租户 suspend 状态码 = %d，期望 404", status)
	}

	// 支持申请主流程。
	status, _, doc = call(t, srv, http.MethodPost, platformBase+"/support-requests",
		fmt.Sprintf(`{"tenantId":%q,"ticketNo":"TICKET-1","reason":"协助排查客户数据问题","permissionCodes":["customer.read","customer.read"],"requestedMinutes":30}`, tenantID), token)
	if status != http.StatusOK {
		t.Fatalf("创建支持申请状态码 = %d（响应 %v）", status, doc)
	}
	if st, _ := doc["status"].(string); st != "pending" {
		t.Errorf("申请 status = %q，期望 pending", st)
	}
	requestID, _ := doc["requestId"].(string)

	// 审批意见过短 → 400；自己审批自己 → 403。
	status, _, _ = call(t, srv, http.MethodPost, platformBase+"/support-requests/"+requestID+"/approve",
		`{"reviewNote":"好"}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("审批意见过短状态码 = %d，期望 400", status)
	}
	status, _, _ = call(t, srv, http.MethodPost, platformBase+"/support-requests/"+requestID+"/approve",
		`{"reviewNote":"同意本次支持访问"}`, token)
	if status != http.StatusForbidden {
		t.Errorf("申请人自批状态码 = %d，期望 403", status)
	}
}
