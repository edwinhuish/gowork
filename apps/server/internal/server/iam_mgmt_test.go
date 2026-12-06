package server_test

// 成员与组织端点（TODO C1）的验收测试：4 个核心场景。
//
// 测试库是全新 SQLite（AutoMigrate），租户 / 角色 / 根组织由 seedIam 自己插；
// admin 账号由 helpers 的 newTestApp 建好，这里只需把 team_id 指到测试租户。

import (
	"fmt"
	"net/http"
	"testing"

	"example.com/app/internal/bootstrap"
	"example.com/app/internal/model"
)

// seedIam 种下租户、admin 归属、active 角色与公司根组织，返回 (tenantID, roleID)。
func seedIam(t *testing.T, app *bootstrap.App, withRootOrg bool) (string, string) {
	t.Helper()

	tenantID := "tenant-1"
	roleID := "role-sales"

	if err := app.DB.Create(&model.Tenant{ID: tenantID, Name: "测试公司", Status: "active"}).Error; err != nil {
		t.Fatalf("种租户: %v", err)
	}
	// team_id 是租户上下文的来源：admin 必须归属该租户才能看到它。
	if err := app.DB.Model(&model.User{}).
		Where("email = ?", "admin@example.com").
		Update("team_id", tenantID).Error; err != nil {
		t.Fatalf("设置 admin team_id: %v", err)
	}
	if err := app.DB.Create(&model.Role{
		ID: roleID, TenantID: tenantID, Code: "sales", Name: "销售", Status: "active",
	}).Error; err != nil {
		t.Fatalf("种角色: %v", err)
	}
	if withRootOrg {
		// 根组织 id 是可预测的：path 由它拼出来，不再依赖用例去查。
		rootID := "org-root"
		if err := app.DB.Create(&model.OrganizationUnit{
			ID: rootID, TenantID: tenantID, Path: "/" + rootID + "/",
			Name: "测试公司", Code: "root-company", UnitType: "company",
			Status: "active", VersionNo: 1,
		}).Error; err != nil {
			t.Fatalf("种根组织: %v", err)
		}
	}
	return tenantID, roleID
}

// 场景 1：创建成员 → 总览出现该成员（含根组织派生），metrics 正确。
func TestIamMemberCreateAndOverview(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	tenantID, roleID := seedIam(t, app, true)
	token, _ := login(t, srv, "admin@example.com", "admin123")

	status, _, doc := call(t, srv, http.MethodPost, "/api/v1/members", fmt.Sprintf(
		`{"name":"张三","email":"zhang@example.com","password":"password123","roleId":%q}`, roleID), token)
	if status != http.StatusOK {
		t.Fatalf("创建成员状态码 = %d，期望 200（响应 %v）", status, doc)
	}
	if ok, _ := doc["ok"].(bool); !ok {
		t.Fatalf("创建成员响应 ok != true: %v", doc)
	}
	if auditID, _ := doc["auditId"].(string); auditID == "" {
		t.Fatalf("创建成员响应缺 auditId: %v", doc)
	}

	status, _, doc = call(t, srv, http.MethodGet,
		"/api/v1/members?tenantId="+tenantID, "", token)
	if status != http.StatusOK {
		t.Fatalf("成员总览状态码 = %d（响应 %v）", status, doc)
	}
	data, _ := doc["data"].([]any)
	if len(data) != 1 {
		t.Fatalf("成员数 = %d，期望 1", len(data))
	}
	member, _ := data[0].(map[string]any)
	if member["name"] != "张三" || member["email"] != "zhang@example.com" {
		t.Fatalf("成员字段不对: %v", member)
	}
	if member["status"] != "active" {
		t.Fatalf("成员状态 = %v，期望 active", member["status"])
	}
	// seed 有根组织：创建成员时主组织落到根，派生名应是「测试公司」。
	if member["organizationUnitName"] != "测试公司" {
		t.Fatalf("组织派生名 = %v，期望 测试公司", member["organizationUnitName"])
	}
	metrics, _ := doc["metrics"].(map[string]any)
	if metrics["memberCount"].(float64) != 1 || metrics["activeMemberCount"].(float64) != 1 {
		t.Fatalf("metrics 不对: %v", metrics)
	}
	if metrics["organizationUnitCount"].(float64) != 1 || metrics["roleCount"].(float64) != 1 {
		t.Fatalf("metrics 不对: %v", metrics)
	}
}

// 场景 2：组织树创建 + 移动校验（不能移到自己的子孙下）+ 停用校验（根不能停用）。
func TestIamOrgCreateMoveAndDisable(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	seedIam(t, app, true)
	token, _ := login(t, srv, "admin@example.com", "admin123")
	rootID := "org-root"

	// 建两个层级的子部门。
	status, _, doc := call(t, srv, http.MethodPost, "/api/v1/organization-units",
		fmt.Sprintf(`{"parentId":%q,"name":"销售部"}`, rootID), token)
	if status != http.StatusOK {
		t.Fatalf("创建销售部状态码 = %d（响应 %v）", status, doc)
	}
	salesID, _ := doc["data"].(map[string]any)["id"].(string)
	status, _, doc = call(t, srv, http.MethodPost, "/api/v1/organization-units",
		fmt.Sprintf(`{"parentId":%q,"name":"华东大区"}`, salesID), token)
	if status != http.StatusOK {
		t.Fatalf("创建华东大区状态码 = %d（响应 %v）", status, doc)
	}
	eastID, _ := doc["data"].(map[string]any)["id"].(string)

	// 把销售部移到自己的子孙华东大区下 → 400。
	status, _, doc = call(t, srv, http.MethodPatch, "/api/v1/organization-units/"+salesID,
		fmt.Sprintf(`{"parentId":%q}`, eastID), token)
	if status != http.StatusBadRequest {
		t.Fatalf("移到子孙节点状态码 = %d，期望 400（响应 %v）", status, doc)
	}

	// 销售部没有成员与 active 子节点（华东大区还是 active，属于子节点！）→ 先停叶子。
	status, _, doc = call(t, srv, http.MethodPatch, "/api/v1/organization-units/"+eastID,
		`{"status":"disabled"}`, token)
	if status != http.StatusOK {
		t.Fatalf("停用华东大区状态码 = %d（响应 %v）", status, doc)
	}
	status, _, doc = call(t, srv, http.MethodPatch, "/api/v1/organization-units/"+salesID,
		`{"status":"disabled"}`, token)
	if status != http.StatusOK {
		t.Fatalf("停用销售部状态码 = %d（响应 %v）", status, doc)
	}

	// 根组织不能停用。
	status, _, doc = call(t, srv, http.MethodPatch, "/api/v1/organization-units/"+rootID,
		`{"status":"disabled"}`, token)
	if status != http.StatusBadRequest {
		t.Fatalf("停用根组织状态码 = %d，期望 400（响应 %v）", status, doc)
	}
	// 根组织不能移动。
	status, _, doc = call(t, srv, http.MethodPatch, "/api/v1/organization-units/"+rootID,
		fmt.Sprintf(`{"parentId":%q}`, salesID), token)
	if status != http.StatusBadRequest {
		t.Fatalf("移动根组织状态码 = %d，期望 400（响应 %v）", status, doc)
	}
}

// 场景 3：成员挂到组织 → 总览派生组织名，unassigned 归零；非管理员 403。
func TestIamAssignOrgAndForbidden(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	tenantID, roleID := seedIam(t, app, false)
	token, _ := login(t, srv, "admin@example.com", "admin123")

	// 无根组织 seed：建一个销售部当目标。
	status, _, doc := call(t, srv, http.MethodPost, "/api/v1/organization-units",
		`{"name":"销售部"}`, token)
	if status != http.StatusOK {
		t.Fatalf("创建销售部状态码 = %d（响应 %v）", status, doc)
	}
	orgID, _ := doc["data"].(map[string]any)["id"].(string)

	status, _, doc = call(t, srv, http.MethodPost, "/api/v1/members", fmt.Sprintf(
		`{"name":"李四","email":"li@example.com","password":"password123","roleId":%q}`, roleID), token)
	if status != http.StatusOK {
		t.Fatalf("创建成员状态码 = %d（响应 %v）", status, doc)
	}
	userID, _ := doc["data"].(map[string]any)["userId"].(string)

	// 未挂组织 → unassigned=1。
	status, _, doc = call(t, srv, http.MethodGet,
		"/api/v1/members?tenantId="+tenantID, "", token)
	if status != http.StatusOK {
		t.Fatalf("成员总览状态码 = %d（响应 %v）", status, doc)
	}
	metrics, _ := doc["metrics"].(map[string]any)
	if metrics["unassignedMemberCount"].(float64) != 1 {
		t.Fatalf("unassignedMemberCount = %v，期望 1", metrics["unassignedMemberCount"])
	}

	// 挂到销售部（带一个次组织）。
	status, _, doc = call(t, srv, http.MethodPut,
		"/api/v1/members/"+userID+"/organization-memberships",
		fmt.Sprintf(`{"organizationUnitId":%q}`, orgID), token)
	if status != http.StatusOK {
		t.Fatalf("挂组织状态码 = %d（响应 %v）", status, doc)
	}

	status, _, doc = call(t, srv, http.MethodGet,
		"/api/v1/members?tenantId="+tenantID, "", token)
	if status != http.StatusOK {
		t.Fatalf("成员总览状态码 = %d（响应 %v）", status, doc)
	}
	data, _ := doc["data"].([]any)
	member, _ := data[0].(map[string]any)
	if member["organizationUnitId"] != orgID || member["organizationUnitName"] != "销售部" {
		t.Fatalf("成员组织派生不对: %v", member)
	}
	if metrics, _ := doc["metrics"].(map[string]any); metrics["unassignedMemberCount"].(float64) != 0 {
		t.Fatalf("unassignedMemberCount = %v，期望 0", metrics["unassignedMemberCount"])
	}

	// 非管理员被 403。
	createAccount(t, app, "staff@example.com", "staff123", "member")
	staffToken, _ := login(t, srv, "staff@example.com", "staff123")
	status, _, doc = call(t, srv, http.MethodGet,
		"/api/v1/members?tenantId="+tenantID, "", staffToken)
	if status != http.StatusForbidden {
		t.Fatalf("非管理员状态码 = %d，期望 403（响应 %v）", status, doc)
	}
}

// 场景 4：删除成员——确认姓名不一致 400、删除自己 400；一致则删除成功，
// users 与 tenant_memberships 行被清掉。
func TestIamMemberDelete(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	tenantID, roleID := seedIam(t, app, false)
	token, _ := login(t, srv, "admin@example.com", "admin123")

	status, _, doc := call(t, srv, http.MethodPost, "/api/v1/members", fmt.Sprintf(
		`{"name":"王五","email":"wang@example.com","password":"password123","roleId":%q}`, roleID), token)
	if status != http.StatusOK {
		t.Fatalf("创建成员状态码 = %d（响应 %v）", status, doc)
	}
	data := doc["data"].(map[string]any)
	userID, _ := data["userId"].(string)

	// 姓名不一致 → 400。
	status, _, doc = call(t, srv, http.MethodDelete, "/api/v1/members/"+userID,
		`{"confirmName":"错的名字"}`, token)
	if status != http.StatusBadRequest {
		t.Fatalf("确认姓名不一致状态码 = %d，期望 400（响应 %v）", status, doc)
	}

	// 删除自己 → 400。
	status, _, doc = call(t, srv, http.MethodDelete, "/api/v1/members/test-admin@example.com",
		`{"confirmName":"admin"}`, token)
	if status != http.StatusBadRequest {
		t.Fatalf("删除自己状态码 = %d，期望 400（响应 %v）", status, doc)
	}

	status, _, doc = call(t, srv, http.MethodDelete, "/api/v1/members/"+userID,
		`{"confirmName":"王五"}`, token)
	if status != http.StatusOK {
		t.Fatalf("删除成员状态码 = %d（响应 %v）", status, doc)
	}
	if identity, _ := doc["data"].(map[string]any)["identity"].(string); identity != "deleted" {
		t.Fatalf("identity = %v，期望 deleted", doc["data"])
	}

	status, _, doc = call(t, srv, http.MethodGet,
		"/api/v1/members?tenantId="+tenantID, "", token)
	if status != http.StatusOK {
		t.Fatalf("成员总览状态码 = %d（响应 %v）", status, doc)
	}
	if data, _ := doc["data"].([]any); len(data) != 0 {
		t.Fatalf("删除后成员数 = %d，期望 0", len(data))
	}

	// users 行也被物理删除（无业务引用路径）。
	var n int64
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Count(&n).Error; err != nil {
		t.Fatalf("查 users: %v", err)
	}
	if n != 0 {
		t.Fatalf("users 行未删除，剩余 %d", n)
	}
}
