package server_test

// 临时授权与审计端点（TODO C3）的验收测试。
//
// 覆盖：创建/撤销临时授权（含参数校验与 404）、审计事件列表（含 limit 截断）、
// evaluate-preview 的快照求值（角色绑定 + 临时授权增量、scopeMode 不匹配、默认拒绝）。

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"example.com/app/internal/bootstrap"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/role"
)

// seedGrantTestEnv 在 seedIam 基础上额外种一个成员（归属租户），返回成员 membershipID。
func seedGrantTestEnv(t *testing.T, app *bootstrap.App) (tenantID, roleID, membershipID string) {
	t.Helper()
	tenantID, roleID = seedIam(t, app, false)
	membershipID = "mbr-1"
	if err := app.DB.Create(&model.TenantMembership{
		ID: membershipID, TenantID: tenantID, UserID: "user-zhang", Status: "active",
	}).Error; err != nil {
		t.Fatalf("种成员: %v", err)
	}
	return tenantID, roleID, membershipID
}

// 场景 1：admin 给成员建临时授权；过期时间 / 越界 scopeMode / 缺 reason 均 400；成员不存在 404。
func TestTemporaryGrantCreate(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	tenantID, roleID, mbrID := seedGrantTestEnv(t, app)
	token, _ := login(t, srv, "admin@example.com", "admin123")

	validUntil := time.Now().UTC().AddDate(0, 0, 7).Format(time.RFC3339)
	body := fmt.Sprintf(`{"permissionCode":"member.manage","scopeMode":"org_unit","validUntil":%q,"reason":"临时顶班","ticketNo":"T-1"}`, validUntil)
	status, _, doc := call(t, srv, http.MethodPost,
		"/api/v1/members/"+mbrID+"/temporary-grants", body, token)
	if status != http.StatusOK {
		t.Fatalf("创建临时授权状态码 = %d（响应 %v）", status, doc)
	}
	if ok, _ := doc["ok"].(bool); !ok {
		t.Fatalf("创建临时授权 ok != true: %v", doc)
	}
	data, _ := doc["data"].(map[string]any)
	if data["permissionCode"] != "member.manage" || data["scopeMode"] != "org_unit" {
		t.Fatalf("after 不对: %v", data)
	}
	if data["validUntil"] == "" {
		t.Fatalf("after 缺 validUntil: %v", data)
	}

	// 过期时间（过去）→ 400。
	past := time.Now().UTC().AddDate(0, 0, -1).Format(time.RFC3339)
	status, _, doc = call(t, srv, http.MethodPost,
		"/api/v1/members/"+mbrID+"/temporary-grants",
		fmt.Sprintf(`{"permissionCode":"member.manage","scopeMode":"org_unit","validUntil":%q,"reason":"x"}`, past), token)
	if status != http.StatusBadRequest {
		t.Fatalf("过期时间状态码 = %d，期望 400（响应 %v）", status, doc)
	}

	// 超过 90 天 → 400。
	tooFar := time.Now().UTC().AddDate(0, 0, 91).Format(time.RFC3339)
	status, _, _ = call(t, srv, http.MethodPost,
		"/api/v1/members/"+mbrID+"/temporary-grants",
		fmt.Sprintf(`{"permissionCode":"member.manage","scopeMode":"org_unit","validUntil":%q,"reason":"x"}`, tooFar), token)
	if status != http.StatusBadRequest {
		t.Fatalf("超 90 天状态码 = %d，期望 400", status)
	}

	// 权限目录里没有的 scopeMode → 400（member.manage 不允许 public_pool）。
	status, _, _ = call(t, srv, http.MethodPost,
		"/api/v1/members/"+mbrID+"/temporary-grants",
		fmt.Sprintf(`{"permissionCode":"member.manage","scopeMode":"public_pool","validUntil":%q,"reason":"x"}`, validUntil), token)
	if status != http.StatusBadRequest {
		t.Fatalf("非法 scopeMode 状态码 = %d，期望 400", status)
	}

	// 成员不存在 → 404。
	status, _, doc = call(t, srv, http.MethodPost,
		"/api/v1/members/no-such-member/temporary-grants",
		fmt.Sprintf(`{"permissionCode":"member.manage","scopeMode":"org_unit","validUntil":%q,"reason":"x"}`, validUntil), token)
	if status != http.StatusNotFound {
		t.Fatalf("成员不存在状态码 = %d，期望 404（响应 %v）", status, doc)
	}
	_ = tenantID
	_ = roleID
}

// 场景 2：revoke 后成员总览不再含该授权；再次 revoke 404「临时授权不存在」。
func TestTemporaryGrantRevoke(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	tenantID, _, mbrID := seedGrantTestEnv(t, app)
	token, _ := login(t, srv, "admin@example.com", "admin123")

	validUntil := time.Now().UTC().AddDate(0, 0, 7).Format(time.RFC3339)
	status, _, doc := call(t, srv, http.MethodPost,
		"/api/v1/members/"+mbrID+"/temporary-grants",
		fmt.Sprintf(`{"permissionCode":"member.manage","scopeMode":"org_unit","validUntil":%q,"reason":"x"}`, validUntil), token)
	if status != http.StatusOK {
		t.Fatalf("创建临时授权状态码 = %d（响应 %v）", status, doc)
	}

	// 总览里能看到 active 授权。
	status, _, doc = call(t, srv, http.MethodGet, "/api/v1/members?tenantId="+tenantID, "", token)
	data, _ := doc["data"].([]any)
	member, _ := data[0].(map[string]any)
	grants, _ := member["temporaryGrants"].([]any)
	if len(grants) != 1 {
		t.Fatalf("temporaryGrants 数 = %d，期望 1", len(grants))
	}

	grantID, _ := grants[0].(map[string]any)["id"].(string)
	status, _, doc = call(t, srv, http.MethodDelete,
		"/api/v1/member-temporary-grants/"+grantID, `{"reason":"项目结束"}`, token)
	if status != http.StatusOK {
		t.Fatalf("撤销状态码 = %d（响应 %v）", status, doc)
	}

	// 撤销后总览不再含该授权。
	status, _, doc = call(t, srv, http.MethodGet, "/api/v1/members?tenantId="+tenantID, "", token)
	data, _ = doc["data"].([]any)
	member, _ = data[0].(map[string]any)
	grants, _ = member["temporaryGrants"].([]any)
	if len(grants) != 0 {
		t.Fatalf("撤销后 temporaryGrants 数 = %d，期望 0", len(grants))
	}

	// 再次 revoke → 404。
	status, _, doc = call(t, srv, http.MethodDelete,
		"/api/v1/member-temporary-grants/"+grantID, `{}`, token)
	if status != http.StatusNotFound {
		t.Fatalf("重复撤销状态码 = %d，期望 404（响应 %v）", status, doc)
	}
	if msg, _ := doc["message"].(string); msg != "临时授权不存在" {
		t.Fatalf("重复撤销文案 = %q，期望 临时授权不存在", msg)
	}
}

// 场景 3：写操作后审计事件可查；limit 截断 ≤200；非管理员 403。
func TestAccessAuditEvents(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	_, roleID, mbrID := seedGrantTestEnv(t, app)
	token, _ := login(t, srv, "admin@example.com", "admin123")

	// 先做一次写操作（创建临时授权）。
	validUntil := time.Now().UTC().AddDate(0, 0, 7).Format(time.RFC3339)
	call(t, srv, http.MethodPost, "/api/v1/members/"+mbrID+"/temporary-grants",
		fmt.Sprintf(`{"permissionCode":"member.manage","scopeMode":"org_unit","validUntil":%q,"reason":"x"}`, validUntil), token)

	status, _, doc := call(t, srv, http.MethodGet,
		"/api/v1/access-audit-events?limit=50", "", token)
	if status != http.StatusOK {
		t.Fatalf("审计列表状态码 = %d（响应 %v）", status, doc)
	}
	events, _ := doc["events"].([]any)
	if len(events) == 0 {
		t.Fatalf("审计事件为空")
	}
	first, _ := events[0].(map[string]any)
	if first["actionCode"] != "member.grants.create" {
		t.Fatalf("最新 actionCode = %v，期望 member.grants.create", first["actionCode"])
	}
	if first["reason"] != "x" || first["resultStatus"] != "success" {
		t.Fatalf("审计字段不对: %v", first)
	}

	// limit 越界夹取：>200 按 200 处理（回包不应报错）。
	status, _, doc = call(t, srv, http.MethodGet,
		"/api/v1/access-audit-events?limit=999", "", token)
	if status != http.StatusOK {
		t.Fatalf("limit=999 状态码 = %d（响应 %v）", status, doc)
	}
	// limit 非法值回默认 50。
	status, _, doc = call(t, srv, http.MethodGet,
		"/api/v1/access-audit-events?limit=abc", "", token)
	if status != http.StatusOK {
		t.Fatalf("limit=abc 状态码 = %d（响应 %v）", status, doc)
	}

	// 非管理员 403：另造一个 member 账号。
	createAccount(t, app, "plain@example.com", "password123", role.Sales)
	ptoken, _ := login(t, srv, "plain@example.com", "password123")
	status, _, doc = call(t, srv, http.MethodGet, "/api/v1/access-audit-events", "", ptoken)
	if status != http.StatusForbidden {
		t.Fatalf("非管理员状态码 = %d，期望 403（响应 %v）", status, doc)
	}
	if msg, _ := doc["message"].(string); msg != "权限审计仅管理员和超级管理员可访问" {
		t.Fatalf("403 文案 = %q", msg)
	}
	_ = roleID
}

// 场景 4：evaluate-preview 走真实快照求值（角色绑定 + 临时授权增量）。
func TestEvaluatePreview(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	tenantID, roleID, mbrID := seedGrantTestEnv(t, app)
	token, _ := login(t, srv, "admin@example.com", "admin123")

	// admin（team 已指到 tenant，helpers 建号 id 固定为 test-admin@example.com）
	// 在 seedIam 里没有 membership，先种一个并让 user_id 对齐登录身份，
	// 这样 preview 才能按 user_id 解析出它的授权快照。
	if err := app.DB.Create(&model.TenantMembership{
		ID: "mbr-admin", TenantID: tenantID, UserID: "test-admin@example.com", Status: "active",
	}).Error; err != nil {
		t.Fatalf("种 admin 成员: %v", err)
	}
	if err := app.DB.Create(&model.MemberRoleAssignment{
		ID: "asg-1", TenantID: tenantID, MembershipID: "mbr-admin",
		RoleID: roleID, Status: "active", GrantedBy: "test-admin@example.com",
		GrantedAt: time.Now().UTC(),
	}).Error; err != nil {
		t.Fatalf("种角色分配: %v", err)
	}

	// 角色绑定 member.read:tenant。
	if err := app.DB.Create(&model.RolePermissionBinding{
		ID: "b-1", TenantID: tenantID, RoleID: roleID,
		PermissionCode: "member.read", ScopeMode: "tenant",
	}).Error; err != nil {
		t.Fatalf("种权限绑定: %v", err)
	}

	status, _, doc := call(t, srv, http.MethodPost, "/api/v1/access/evaluate-preview",
		`{"permissionCode":"member.read","scopeMode":"tenant"}`, token)
	if status != http.StatusOK {
		t.Fatalf("preview 状态码 = %d（响应 %v）", status, doc)
	}
	data, _ := doc["data"].(map[string]any)
	if data == nil {
		t.Fatalf("preview 响应缺 data: %v", doc)
	}
	if allowed, _ := data["allowed"].(bool); !allowed {
		t.Fatalf("绑定权限 preview allowed != true: %v", data)
	}
	matched, _ := data["matchedScopes"].([]any)
	if len(matched) == 0 || matched[0] != "tenant" {
		t.Fatalf("matchedScopes 不含 tenant: %v", matched)
	}
	if data["reason"] != "命中当前授权快照" {
		t.Fatalf("reason = %v", data["reason"])
	}

	// scopeMode 不匹配 → false。
	status, _, doc = call(t, srv, http.MethodPost, "/api/v1/access/evaluate-preview",
		`{"permissionCode":"member.read","scopeMode":"self"}`, token)
	if status != http.StatusOK {
		t.Fatalf("preview2 状态码 = %d（响应 %v）", status, doc)
	}
	data, _ = doc["data"].(map[string]any)
	if allowed, _ := data["allowed"].(bool); allowed {
		t.Fatalf("scopeMode 不匹配仍 allowed = true: %v", data)
	}

	// 未绑定权限 → 默认拒绝。
	status, _, doc = call(t, srv, http.MethodPost, "/api/v1/access/evaluate-preview",
		`{"permissionCode":"org.delete"}`, token)
	data, _ = doc["data"].(map[string]any)
	if allowed, _ := data["allowed"].(bool); allowed {
		t.Fatalf("未绑定权限 allowed = true: %v", data)
	}
	if data["reason"] != "默认拒绝：未命中权限或数据范围" {
		t.Fatalf("默认拒绝 reason = %v", data["reason"])
	}

	// 临时授权增量：给成员授 org.read:org_unit 后 preview 命中。
	validUntil := time.Now().UTC().AddDate(0, 0, 7).Format(time.RFC3339)
	// 目录里 org.read 允许 org_unit 范围；先确认目录里该 code 存在。
	status, _, _ = call(t, srv, http.MethodPost,
		"/api/v1/members/"+mbrID+"/temporary-grants",
		fmt.Sprintf(`{"permissionCode":"org.read","scopeMode":"org_unit","validUntil":%q,"reason":"x"}`, validUntil), token)
	if status != http.StatusOK {
		t.Fatalf("给成员建授权失败（目录可能无 org.read，响应 %v）", status)
	}
	// admin 重新指派自己为该成员身份不可行——改为把授权授给 admin 的 membership。
	// 上面那笔已授给 mbr-zhang；这里直接给 mbr-admin 再授一笔。
	status, _, _ = call(t, srv, http.MethodPost,
		"/api/v1/members/mbr-admin/temporary-grants",
		fmt.Sprintf(`{"permissionCode":"org.read","scopeMode":"org_unit","validUntil":%q,"reason":"x"}`, validUntil), token)
	if status != http.StatusOK {
		t.Fatalf("给 admin 建授权状态码 = %d", status)
	}
	status, _, doc = call(t, srv, http.MethodPost, "/api/v1/access/evaluate-preview",
		`{"permissionCode":"org.read","scopeMode":"org_unit"}`, token)
	data, _ = doc["data"].(map[string]any)
	if allowed, _ := data["allowed"].(bool); !allowed {
		t.Fatalf("临时授权增量 preview allowed != true: %v", data)
	}
	if matched, _ := data["matchedScopes"].([]any); len(matched) == 0 || matched[0] != "org_unit" {
		t.Fatalf("临时授权 matchedScopes 不含 org_unit: %v", matched)
	}
}
