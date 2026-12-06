package server_test

// 角色与权限端点（TODO C2）的验收测试：5 个场景，覆盖 7 条 IAM 端点。
//
// 测试库是全新 SQLite（AutoMigrate）：permissions 目录由 bootstrap 播种，
// 租户 / 角色由 seedIamRoles 自己插；admin 账号由 newTestApp 建好。

import (
	"fmt"
	"net/http"
	"testing"

	"example.com/app/internal/bootstrap"
	"example.com/app/internal/model"
)

// seedIamRoles 种下租户、一个普通角色与一个系统保护角色（legacy_admin 模板），
// 返回 (tenantID, 普通角色ID, 保护角色ID)。
func seedIamRoles(t *testing.T, app *bootstrap.App) (string, string, string) {
	t.Helper()

	tenantID := "tenant-1"
	roleID := "role-sales"
	protectedID := "role-legacy-admin"

	if err := app.DB.Create(&model.Tenant{ID: tenantID, Name: "测试公司", Status: "active"}).Error; err != nil {
		t.Fatalf("种租户: %v", err)
	}
	if err := app.DB.Model(&model.User{}).
		Where("email = ?", "admin@example.com").
		Update("team_id", tenantID).Error; err != nil {
		t.Fatalf("设置 admin team_id: %v", err)
	}
	if err := app.DB.Create(&model.Role{
		ID: roleID, TenantID: tenantID, Code: "sales", Name: "销售",
		Source: "custom", Status: "active", VersionNo: 1,
	}).Error; err != nil {
		t.Fatalf("种普通角色: %v", err)
	}
	if err := app.DB.Create(&model.Role{
		ID: protectedID, TenantID: tenantID, Code: "legacy_admin", Name: "超级管理员",
		Source: "system", Status: "active", IsProtected: true, VersionNo: 1,
	}).Error; err != nil {
		t.Fatalf("种保护角色: %v", err)
	}
	return tenantID, roleID, protectedID
}

// findRoleOverview 在 GET /api/v1/roles 的 data 里按 id 找角色项。
func findRoleOverview(t *testing.T, doc map[string]any, id string) map[string]any {
	t.Helper()
	data, _ := doc["data"].([]any)
	for _, it := range data {
		m, _ := it.(map[string]any)
		if m["id"] == id {
			return m
		}
	}
	t.Fatalf("总览里找不到角色 %s: %v", id, doc["data"])
	return nil
}

// findPermissionItem 在 GET /api/v1/roles 的 permissions 里按 code 找权限项。
func findPermissionItem(t *testing.T, doc map[string]any, code string) map[string]any {
	t.Helper()
	perms, _ := doc["permissions"].([]any)
	for _, it := range perms {
		m, _ := it.(map[string]any)
		if m["code"] == code {
			return m
		}
	}
	t.Fatalf("permissions 里找不到 %s", code)
	return nil
}

// grantRole 把权限 (code, scope) 绑到角色上，测试造数用。
func grantRole(t *testing.T, app *bootstrap.App, tenantID, roleID, code, scope string) {
	t.Helper()
	if err := app.DB.Create(&model.RolePermissionBinding{
		ID: "rpb-" + roleID + "-" + code, TenantID: tenantID, RoleID: roleID,
		PermissionCode: code, ScopeMode: scope,
	}).Error; err != nil {
		t.Fatalf("种绑定 %s: %v", code, err)
	}
}

// 场景 1：GET /api/v1/roles 返回 {data, permissions}，字段齐全；
// permissions 含 grants / protectedScopes（保护角色放 baseline）。
func TestIamRoleOverview(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	tenantID, roleID, protectedID := seedIamRoles(t, app)
	token, _ := login(t, srv, "admin@example.com", "admin123")

	// 给普通角色绑两条权限（不同 module），给保护角色绑一条 tenant。
	grantRole(t, app, tenantID, roleID, "lead.read", "org_unit")
	grantRole(t, app, tenantID, roleID, "customer.read", "self")
	grantRole(t, app, tenantID, protectedID, "role.manage", "tenant")

	status, _, doc := call(t, srv, http.MethodGet,
		"/api/v1/roles?tenantId="+tenantID, "", token)
	if status != http.StatusOK {
		t.Fatalf("角色总览状态码 = %d（响应 %v）", status, doc)
	}

	sales := findRoleOverview(t, doc, roleID)
	if sales["isProtected"] != false || sales["versionNo"].(float64) != 1 {
		t.Fatalf("普通角色字段不对: %v", sales)
	}
	if sales["memberCount"].(float64) != 0 || sales["permissionCount"].(float64) != 2 {
		t.Fatalf("普通角色计数不对: %v", sales)
	}
	if sales["moduleCount"].(float64) != 2 {
		t.Fatalf("moduleCount = %v，期望 2（lead + customer）", sales["moduleCount"])
	}

	admin := findRoleOverview(t, doc, protectedID)
	if admin["isProtected"] != true {
		t.Fatalf("保护角色 isProtected != true: %v", admin)
	}

	perm := findPermissionItem(t, doc, "lead.read")
	if perm["module"] != "lead" || perm["name"] == "" {
		t.Fatalf("权限项字段不对: %v", perm)
	}
	scopes, _ := perm["scopeModes"].([]any)
	if len(scopes) == 0 {
		t.Fatalf("scopeModes 为空: %v", perm)
	}
	grants, _ := perm["grants"].(map[string]any)
	if grants[roleID] != "org_unit" {
		t.Fatalf("grants[%s] = %v，期望 org_unit", roleID, grants[roleID])
	}
	if grants[protectedID] != "none" {
		t.Fatalf("保护角色 grants = %v，期望 none", grants[protectedID])
	}

	// protectedScopes：保护角色对 role.manage 有 tenant 基线。
	manage := findPermissionItem(t, doc, "role.manage")
	ps, _ := manage["protectedScopes"].(map[string]any)
	if ps[protectedID] != "tenant" {
		t.Fatalf("protectedScopes[%s] = %v，期望 tenant", protectedID, ps)
	}
	if _, ok := ps[roleID]; ok {
		t.Fatalf("普通角色不应有 protectedScopes: %v", ps)
	}
}

// 场景 2：创建 / 更新 / 停用角色；保护角色禁停、有成员的角色停用 409。
func TestIamRoleLifecycle(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	tenantID, roleID, protectedID := seedIamRoles(t, app)
	token, _ := login(t, srv, "admin@example.com", "admin123")

	// 创建：name 缺省 code 生成。
	status, _, doc := call(t, srv, http.MethodPost, "/api/v1/roles",
		`{"name":"客服","description":"处理售后"}`, token)
	if status != http.StatusOK {
		t.Fatalf("创建角色状态码 = %d（响应 %v）", status, doc)
	}
	if ok, _ := doc["ok"].(bool); !ok {
		t.Fatalf("创建角色响应 ok != true: %v", doc)
	}
	if _, ok := doc["auditId"].(string); !ok {
		t.Fatalf("创建角色响应缺 auditId: %v", doc)
	}
	newID, _ := doc["data"].(map[string]any)["id"].(string)
	if newID == "" {
		t.Fatalf("创建角色响应缺 data.id: %v", doc)
	}

	// PATCH 改名 + 置 draft。
	status, _, doc = call(t, srv, http.MethodPatch, "/api/v1/roles/"+newID,
		`{"name":"客服专员","status":"draft"}`, token)
	if status != http.StatusOK {
		t.Fatalf("更新角色状态码 = %d（响应 %v）", status, doc)
	}
	status, _, doc = call(t, srv, http.MethodGet, "/api/v1/roles?tenantId="+tenantID, "", token)
	updated := findRoleOverview(t, doc, newID)
	if updated["name"] != "客服专员" || updated["status"] != "draft" {
		t.Fatalf("更新后字段不对: %v", updated)
	}

	// 无绑定角色停用成功。
	status, _, doc = call(t, srv, http.MethodPost, "/api/v1/roles/"+newID+"/disable", "", token)
	if status != http.StatusOK {
		t.Fatalf("停用角色状态码 = %d（响应 %v）", status, doc)
	}

	// 保护角色停用 → 400。
	status, _, doc = call(t, srv, http.MethodPost, "/api/v1/roles/"+protectedID+"/disable", "", token)
	if status != http.StatusBadRequest {
		t.Fatalf("停用保护角色状态码 = %d，期望 400（响应 %v）", status, doc)
	}

	// 有成员的角色停用 → 409：先给 sales 挂一个成员。
	status, _, _ = call(t, srv, http.MethodPost, "/api/v1/members", fmt.Sprintf(
		`{"name":"张三","email":"zhang@example.com","password":"password123","roleId":%q}`, roleID), token)
	if status != http.StatusOK {
		t.Fatalf("创建成员失败")
	}
	status, _, doc = call(t, srv, http.MethodPost, "/api/v1/roles/"+roleID+"/disable", "", token)
	if status != http.StatusConflict {
		t.Fatalf("停用有成员角色状态码 = %d，期望 409（响应 %v）", status, doc)
	}
}

// 场景 3：克隆角色复制权限绑定；源角色不存在 404。
func TestIamRoleClone(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	tenantID, roleID, _ := seedIamRoles(t, app)
	token, _ := login(t, srv, "admin@example.com", "admin123")

	grantRole(t, app, tenantID, roleID, "lead.read", "org_unit")
	grantRole(t, app, tenantID, roleID, "deal.read", "self")

	status, _, doc := call(t, srv, http.MethodPost, "/api/v1/roles/"+roleID+"/clone",
		`{"name":"销售二号"}`, token)
	if status != http.StatusOK {
		t.Fatalf("克隆角色状态码 = %d（响应 %v）", status, doc)
	}
	cloneID, _ := doc["data"].(map[string]any)["id"].(string)

	status, _, doc = call(t, srv, http.MethodGet, "/api/v1/roles?tenantId="+tenantID, "", token)
	clone := findRoleOverview(t, doc, cloneID)
	if clone["name"] != "销售二号" || clone["permissionCount"].(float64) != 2 {
		t.Fatalf("克隆角色绑定数不对: %v", clone)
	}

	// 源角色不存在 → 404。
	status, _, doc = call(t, srv, http.MethodPost, "/api/v1/roles/role-none/clone", "", token)
	if status != http.StatusNotFound {
		t.Fatalf("克隆不存在角色状态码 = %d，期望 404（响应 %v）", status, doc)
	}
}

// 场景 4：PUT permissions 正常替换、无效 scope 400、保护角色去掉基线权限 400。
func TestIamRolePermissionsReplace(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	tenantID, roleID, protectedID := seedIamRoles(t, app)
	token, _ := login(t, srv, "admin@example.com", "admin123")

	// 正常替换。
	status, _, doc := call(t, srv, http.MethodPut, "/api/v1/roles/"+roleID+"/permissions",
		`{"bindings":[{"permissionCode":"lead.read","scopeMode":"tenant"},{"permissionCode":"deal.read","scopeMode":"self"}]}`, token)
	if status != http.StatusOK {
		t.Fatalf("替换权限状态码 = %d（响应 %v）", status, doc)
	}
	if n, _ := doc["data"].(map[string]any)["bindingCount"].(float64); n != 2 {
		t.Fatalf("bindingCount = %v，期望 2", doc["data"])
	}
	status, _, doc = call(t, srv, http.MethodGet, "/api/v1/roles?tenantId="+tenantID, "", token)
	if pc := findRoleOverview(t, doc, roleID)["permissionCount"].(float64); pc != 2 {
		t.Fatalf("替换后 permissionCount = %v，期望 2", pc)
	}

	// 无效 scopeMode（lead.read 不允许 public_pool）→ 400。
	status, _, doc = call(t, srv, http.MethodPut, "/api/v1/roles/"+roleID+"/permissions",
		`{"bindings":[{"permissionCode":"lead.read","scopeMode":"public_pool"}]}`, token)
	if status != http.StatusBadRequest {
		t.Fatalf("无效范围状态码 = %d，期望 400（响应 %v）", status, doc)
	}

	// 保护角色去掉基线权限（role.manage 是 admin 模板基线）→ 400 且文案含「不能取消或缩小」。
	status, _, doc = call(t, srv, http.MethodPut, "/api/v1/roles/"+protectedID+"/permissions",
		`{"bindings":[{"permissionCode":"lead.read","scopeMode":"tenant"}]}`, token)
	if status != http.StatusBadRequest {
		t.Fatalf("去掉基线权限状态码 = %d，期望 400（响应 %v）", status, doc)
	}
	if msg, _ := doc["message"].(string); !containsStr(msg, "不能取消或缩小") {
		t.Fatalf("基线文案不对: %v", doc)
	}

	// 保护角色保留全部基线权限（对目录里每个权限按其允许的最高可用范围放行）→ 200。
	status, _, doc = call(t, srv, http.MethodGet, "/api/v1/roles?tenantId="+tenantID, "", token)
	perms, _ := doc["permissions"].([]any)
	bindings := ""
	for i, it := range perms {
		p, _ := it.(map[string]any)
		scopes, _ := p["scopeModes"].([]any)
		scope := ""
		for _, sc := range scopes {
			// admin 模板基线优先 tenant，其次 public_pool，否则任意（含 self）都覆盖最低范围。
			if sc == "tenant" || sc == "public_pool" {
				scope = sc.(string)
				break
			}
			if scope == "" {
				scope = sc.(string)
			}
		}
		if scope == "" {
			continue
		}
		if i > 0 {
			bindings += ","
		}
		bindings += fmt.Sprintf(`{"permissionCode":%q,"scopeMode":%q}`, p["code"], scope)
	}
	status, _, doc = call(t, srv, http.MethodPut, "/api/v1/roles/"+protectedID+"/permissions",
		`{"bindings":[`+bindings+`]}`, token)
	if status != http.StatusOK {
		t.Fatalf("保护角色全量基线状态码 = %d（响应 %v）", status, doc)
	}
}

func containsStr(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}

// 场景 5：PUT role-assignments 成功后成员总览 roleCode 更新；空 roleIds 400、
// 不存在的角色 400。
func TestIamMemberRolesReplace(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	tenantID, roleID, protectedID := seedIamRoles(t, app)
	token, _ := login(t, srv, "admin@example.com", "admin123")

	// 再建一个角色，用于角色切换断言。
	status, _, doc := call(t, srv, http.MethodPost, "/api/v1/roles",
		`{"name":"客服"}`, token)
	if status != http.StatusOK {
		t.Fatalf("创建客服角色状态码 = %d（响应 %v）", status, doc)
	}
	careID, _ := doc["data"].(map[string]any)["id"].(string)

	status, _, doc = call(t, srv, http.MethodPost, "/api/v1/members", fmt.Sprintf(
		`{"name":"李四","email":"li@example.com","password":"password123","roleId":%q}`, roleID), token)
	if status != http.StatusOK {
		t.Fatalf("创建成员状态码 = %d（响应 %v）", status, doc)
	}
	userID, _ := doc["data"].(map[string]any)["userId"].(string)

	// 换成客服 + 超级管理员两个角色。
	status, _, doc = call(t, srv, http.MethodPut, "/api/v1/members/"+userID+"/role-assignments",
		fmt.Sprintf(`{"roleIds":[%q,%q]}`, careID, protectedID), token)
	if status != http.StatusOK {
		t.Fatalf("调整成员角色状态码 = %d（响应 %v）", status, doc)
	}

	status, _, doc = call(t, srv, http.MethodGet, "/api/v1/members?tenantId="+tenantID, "", token)
	data, _ := doc["data"].([]any)
	var member map[string]any
	for _, it := range data {
		m, _ := it.(map[string]any)
		if m["id"] == userID {
			member = m
		}
	}
	if member == nil {
		t.Fatalf("成员总览缺李四: %v", data)
	}
	if member["roleCode"] != "客服" && member["roleCode"] != "legacy_admin" {
		t.Fatalf("成员 roleCode 未更新: %v", member["roleCode"])
	}
	roleIDs, _ := member["roleIds"].([]any)
	if len(roleIDs) != 2 {
		t.Fatalf("成员 roleIds = %v，期望 2 项", member["roleIds"])
	}

	// 空 roleIds → 400。
	status, _, doc = call(t, srv, http.MethodPut, "/api/v1/members/"+userID+"/role-assignments",
		`{"roleIds":[]}`, token)
	if status != http.StatusBadRequest {
		t.Fatalf("空 roleIds 状态码 = %d，期望 400（响应 %v）", status, doc)
	}

	// 不存在的角色 → 400。
	status, _, doc = call(t, srv, http.MethodPut, "/api/v1/members/"+userID+"/role-assignments",
		`{"roleIds":["role-ghost"]}`, token)
	if status != http.StatusBadRequest {
		t.Fatalf("不存在角色状态码 = %d，期望 400（响应 %v）", status, doc)
	}
}
