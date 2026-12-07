package server_test

// IAM 能力快照三态一致性（TODO C5）的验收测试。
//
// 覆盖：platform / iam / legacy_compatibility 三分支的判定与权限聚合、
// GET /api/iam/capabilities 端点回包、以及「表缺失仍降级、不报错」——
// DROP TABLE 制造缺表后快照仍可用（fallback legacy / super_admin 静态平台权限）。

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"example.com/app/internal/bootstrap"
	"example.com/app/internal/model"
)

// capabilitiesDoc 拉快照并把 {snapshot} 拆出来。
func capabilitiesDoc(t *testing.T, srv *httptest.Server, token string) (int, map[string]any) {
	t.Helper()
	status, _, doc := call(t, srv, http.MethodGet, "/api/iam/capabilities", "", token)
	return status, doc
}

// seedSnapshotIam 种租户 + 角色 + 权限绑定，admin 归属租户，返回 tenantID。
func seedSnapshotIam(t *testing.T, app *bootstrap.App) (tenantID, roleID string) {
	t.Helper()
	tenantID, roleID = seedIam(t, app, false)
	if err := app.DB.Create(&model.TenantMembership{
		ID: "mbr-admin", TenantID: tenantID, UserID: "test-admin@example.com", Status: "active",
	}).Error; err != nil {
		t.Fatalf("种成员: %v", err)
	}
	if err := app.DB.Create(&model.MemberRoleAssignment{
		ID: "asg-1", TenantID: tenantID, MembershipID: "mbr-admin",
		RoleID: roleID, Status: "active", GrantedBy: "test-admin@example.com",
		GrantedAt: time.Now().UTC(),
	}).Error; err != nil {
		t.Fatalf("种角色分配: %v", err)
	}
	if err := app.DB.Create(&model.RolePermissionBinding{
		ID: "b-1", TenantID: tenantID, RoleID: roleID,
		PermissionCode: "member.read", ScopeMode: "tenant",
	}).Error; err != nil {
		t.Fatalf("种权限绑定: %v", err)
	}
	return tenantID, roleID
}

// 场景 1：iam 分支——active membership + 角色绑定 → source=iam，
// permissions 走 ResolvePermissionScopes 求值正本（member.read:tenant 命中）。
func TestIamSnapshotIamBranch(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	tenantID, _ := seedSnapshotIam(t, app)
	token, _ := login(t, srv, "admin@example.com", "admin123")

	status, doc := capabilitiesDoc(t, srv, token)
	if status != http.StatusOK {
		t.Fatalf("capabilities 状态码 = %d（响应 %v）", status, doc)
	}
	snap, _ := doc["snapshot"].(map[string]any)
	if snap == nil {
		t.Fatalf("响应缺 snapshot: %v", doc)
	}
	if snap["source"] != "iam" {
		t.Fatalf("source = %v，期望 iam", snap["source"])
	}
	if snap["tenantId"] != tenantID || snap["membershipId"] != "mbr-admin" {
		t.Fatalf("tenantId/membershipId = %v/%v", snap["tenantId"], snap["membershipId"])
	}
	if snap["schemaVersion"] != "iam-foundation-v1" {
		t.Fatalf("schemaVersion = %v", snap["schemaVersion"])
	}
	perms, _ := snap["permissions"].(map[string]any)
	if scopes, _ := perms["member.read"].([]any); len(scopes) == 0 || scopes[0] != "tenant" {
		t.Fatalf("member.read 应有 tenant scope: %v", perms)
	}
}

// 场景 2：legacy_compatibility 分支——没有 membership 的用户按 users.role 展开。
func TestIamSnapshotLegacyBranch(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	createAccount(t, app, "plain@example.com", "password123", "manager")
	token, _ := login(t, srv, "plain@example.com", "password123")

	status, doc := capabilitiesDoc(t, srv, token)
	if status != http.StatusOK {
		t.Fatalf("capabilities 状态码 = %d（响应 %v）", status, doc)
	}
	snap, _ := doc["snapshot"].(map[string]any)
	if snap["source"] != "legacy_compatibility" {
		t.Fatalf("source = %v，期望 legacy_compatibility", snap["source"])
	}
	// 该用户没进任何租户，TeamID 为空 → tenantId 为空字符串（与 Node 一致：带 actor.teamId）。
	if snap["tenantId"] != "" {
		t.Fatalf("tenantId = %v，期望空串", snap["tenantId"])
	}
	if snap["membershipId"] != "legacy:test-plain@example.com" {
		t.Fatalf("membershipId = %v，期望 legacy:<userID>", snap["membershipId"])
	}
	if snap["revision"] != "legacy:1" {
		t.Fatalf("revision = %v，期望 legacy:1", snap["revision"])
	}
	// manager 的 customer.read 应该是 org_subtree（Node legacyPermissionScope 的 manager 规则）。
	perms, _ := snap["permissions"].(map[string]any)
	scopes, _ := perms["customer.read"].([]any)
	if len(scopes) == 0 || scopes[0] != "org_subtree" {
		t.Fatalf("manager 的 customer.read 应为 org_subtree: %v", perms["customer.read"])
	}
	// 平台权限不在租户目录里，legacy 分支不应出现。
	if _, ok := perms["platform.dashboard.read"]; ok {
		t.Fatalf("legacy 分支不应含平台权限 platform.dashboard.read")
	}
}

// 场景 3：platform 分支——platform_operators 有 active 行 + 平台角色绑定
// （platform_roles / platform_role_permissions / platform_operator_role_assignments
// 三张表只有既有库才有，这里手工建并种数据）→ source=platform、scope 全 tenant。
func TestIamSnapshotPlatformBranch(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, _ := login(t, srv, "admin@example.com", "admin123")

	for _, ddl := range []string{
		`CREATE TABLE IF NOT EXISTS platform_roles (id TEXT PRIMARY KEY, code TEXT, name TEXT, status TEXT)`,
		`CREATE TABLE IF NOT EXISTS platform_role_permissions (role_id TEXT, permission_code TEXT)`,
		`CREATE TABLE IF NOT EXISTS platform_operator_role_assignments (operator_id TEXT, role_id TEXT, status TEXT)`,
	} {
		if err := app.DB.Exec(ddl).Error; err != nil {
			t.Fatalf("建平台表: %v", err)
		}
	}
	if err := app.DB.Create(&model.PlatformOperator{ID: "op-1", UserID: "test-admin@example.com", Status: "active"}).Error; err != nil {
		t.Fatalf("种平台运营: %v", err)
	}
	app.DB.Exec(`INSERT INTO platform_roles (id, code, name, status) VALUES ('prole-1','platform_admin','平台管理员','active')`)
	app.DB.Exec(`INSERT INTO platform_role_permissions (role_id, permission_code) VALUES ('prole-1','platform.tenant.suspend'),('prole-1','platform.audit.read')`)
	app.DB.Exec(`INSERT INTO platform_operator_role_assignments (operator_id, role_id, status) VALUES ('op-1','prole-1','active')`)

	status, doc := capabilitiesDoc(t, srv, token)
	if status != http.StatusOK {
		t.Fatalf("capabilities 状态码 = %d（响应 %v）", status, doc)
	}
	snap, _ := doc["snapshot"].(map[string]any)
	if snap["source"] != "platform" {
		t.Fatalf("source = %v，期望 platform", snap["source"])
	}
	if snap["tenantId"] != "" || snap["membershipId"] != "" {
		t.Fatalf("平台分支 tenantId/membershipId 应为空: %v / %v", snap["tenantId"], snap["membershipId"])
	}
	perms, _ := snap["permissions"].(map[string]any)
	for _, code := range []string{"platform.tenant.suspend", "platform.audit.read"} {
		scopes, _ := perms[code].([]any)
		if len(scopes) == 0 || scopes[0] != "tenant" {
			t.Fatalf("%s 应有 tenant scope: %v", code, perms[code])
		}
	}
	roles, _ := snap["roleNames"].([]any)
	if len(roles) == 0 || roles[0] != "平台管理员" {
		t.Fatalf("roleNames 应含平台角色名: %v", snap["roleNames"])
	}
}

// 场景 4：表缺失仍降级——DROP 掉 platform / 授权链上的表后快照不报错，
// 普通用户落 legacy_compatibility；super_admin 落静态平台权限快照（Node 兜底分支）。
func TestIamSnapshotMissingTablesFallback(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	seedIam(t, app, false)
	token, _ := login(t, srv, "admin@example.com", "admin123")

	for _, tbl := range []string{
		"platform_roles", "platform_role_permissions", "platform_operator_role_assignments",
		"member_role_assignments", "role_permission_bindings", "member_permission_grants",
	} {
		if err := app.DB.Exec("DROP TABLE IF EXISTS " + tbl).Error; err != nil {
			t.Fatalf("DROP %s: %v", tbl, err)
		}
	}

	// 普通用户：降级到 legacy，端点仍 200。
	createAccount(t, app, "plain@example.com", "password123", "sales")
	ptoken, _ := login(t, srv, "plain@example.com", "password123")
	status, doc := capabilitiesDoc(t, srv, ptoken)
	if status != http.StatusOK {
		t.Fatalf("缺表时 capabilities 状态码 = %d（响应 %v）", status, doc)
	}
	snap, _ := doc["snapshot"].(map[string]any)
	if snap["source"] != "legacy_compatibility" {
		t.Fatalf("缺表时 source = %v，期望 legacy_compatibility", snap["source"])
	}
	perms, _ := snap["permissions"].(map[string]any)
	if len(perms) == 0 {
		t.Fatalf("缺表时 legacy 权限不应为空")
	}

	// super_admin：普通账号升权后保底拿到静态平台权限（不 5xx）。
	if err := app.DB.Model(&model.User{}).
		Where("email = ?", "plain@example.com").
		Update("role", "super_admin").Error; err != nil {
		t.Fatalf("升权: %v", err)
	}
	ptoken, _ = login(t, srv, "plain@example.com", "password123")
	status, doc = capabilitiesDoc(t, srv, ptoken)
	if status != http.StatusOK {
		t.Fatalf("super_admin capabilities 状态码 = %d（响应 %v）", status, doc)
	}
	snap, _ = doc["snapshot"].(map[string]any)
	if snap["source"] != "platform" {
		t.Fatalf("super_admin source = %v，期望 platform", snap["source"])
	}
	perms, _ = snap["permissions"].(map[string]any)
	scopes, _ := perms["platform.tenant.suspend"].([]any)
	if len(scopes) == 0 || scopes[0] != "tenant" {
		t.Fatalf("super_admin 保底应含 platform.tenant.suspend:tenant: %v", perms["platform.tenant.suspend"])
	}
	_ = token
}

// 场景 5：未登录 401（端点在鉴权之后注册，仍做一次契约锁定）。
func TestIamSnapshotUnauthorized(t *testing.T) {
	srv, _ := newTestApp(t, devConfigYAML(t))
	status, doc := capabilitiesDoc(t, srv, "")
	if status != http.StatusUnauthorized {
		t.Fatalf("未登录状态码 = %d（响应 %v）", status, doc)
	}
}
