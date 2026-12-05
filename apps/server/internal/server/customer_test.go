package server_test

import (
	"net/http"
	"testing"
	"time"

	"example.com/app/internal/model"
	"example.com/app/internal/pkg/role"
)

// TestCustomersEndpoint 走真实 HTTP 链路验证客户列表：鉴权、scope 缺省、非法 scope、响应形状。
//
// 这里刻意用库表里真实的客户数据（而不是 mock service），因为这条用例要守住的是
// 「路由挂在哪、响应被序列化成什么形状、错误码是什么」这三件事。
func TestCustomersEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	// 给默认管理员补一个团队，并把两条客户写进同一个团队。
	teamID := "team-e2e"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	mine := model.Customer{
		ID: "c-mine", Company: "测试公司", OwnerID: userID, TeamID: teamID,
		PoolStatus: "owned", Amount: 100, Health: 30, CreatedAt: time.Now().UTC(),
	}
	pool := model.Customer{
		ID: "c-pool", Company: "公池公司", OwnerID: "", TeamID: teamID,
		PoolStatus: "public", CreatedAt: time.Now().UTC(),
	}
	if err := app.DB.Create(&mine).Error; err != nil {
		t.Fatalf("写入客户: %v", err)
	}
	if err := app.DB.Create(&pool).Error; err != nil {
		t.Fatalf("写入公池客户: %v", err)
	}

	// 缺省 scope = mine。
	status, _, doc := call(t, srv, http.MethodGet, "/api/customers", "", token)
	if status != http.StatusOK {
		t.Fatalf("缺省 scope 状态码 = %d，响应 %v", status, doc)
	}
	customers, _ := doc["customers"].([]any)
	if len(customers) != 1 {
		t.Fatalf("默认列表 = %v", customers)
	}
	first, _ := customers[0].(map[string]any)
	if first["id"] != "c-mine" {
		t.Errorf("默认列表第一条 = %v", first["id"])
	}
	if _, ok := first["ownerName"]; !ok {
		t.Errorf("响应缺少 ownerName: %v", first)
	}
	if _, ok := first["grade"]; !ok {
		t.Errorf("响应缺少派生字段 grade: %v", first)
	}
	if doc["mineCount"] != float64(1) || doc["publicCount"] != float64(1) {
		t.Errorf("计数 = %v/%v", doc["mineCount"], doc["publicCount"])
	}

	// scope=public 取公池。
	status, _, doc = call(t, srv, http.MethodGet, "/api/customers?scope=public", "", token)
	if status != http.StatusOK {
		t.Fatalf("public 状态码 = %d", status)
	}
	customers, _ = doc["customers"].([]any)
	if len(customers) != 1 {
		t.Fatalf("公池列表 = %v", customers)
	}
	first, _ = customers[0].(map[string]any)
	if first["id"] != "c-pool" || first["poolStatus"] != "public" {
		t.Errorf("公池第一条 = %v", first)
	}

	// 非法 scope 回 400，文案与 Node 一致。
	status, _, doc = call(t, srv, http.MethodGet, "/api/customers?scope=everyone", "", token)
	if status != http.StatusBadRequest {
		t.Fatalf("非法 scope 状态码 = %d，响应 %v", status, doc)
	}
	if doc["message"] != "客户范围参数无效" {
		t.Errorf("非法 scope 文案 = %v", doc["message"])
	}

	// 未登录 401。
	status, _, _ = call(t, srv, http.MethodGet, "/api/customers", "", "")
	if status != http.StatusUnauthorized {
		t.Errorf("未登录状态码 = %d", status)
	}
}

// TestCustomersEndpointAdminSeesTeamCustomers：管理员在 mine 口径下能看到同团队的客户。
func TestCustomersEndpointAdminSeesTeamCustomers(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-role"
	createAccount(t, app, "sales@example.com", "sales123", role.Sales)
	if err := app.DB.Model(&model.User{}).Where("email = ?", "sales@example.com").
		Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	sales := model.User{}
	if err := app.DB.Where("email = ?", "sales@example.com").First(&sales).Error; err != nil {
		t.Fatalf("读销售账号: %v", err)
	}
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置管理员团队: %v", err)
	}
	if err := app.DB.Create(&model.Customer{
		ID: "c-sales", Company: "销售客户", OwnerID: sales.ID, TeamID: teamID,
		PoolStatus: "owned", CreatedAt: time.Now().UTC(),
	}).Error; err != nil {
		t.Fatalf("写入客户: %v", err)
	}

	status, _, doc := call(t, srv, http.MethodGet, "/api/customers?scope=mine", "", token)
	if status != http.StatusOK {
		t.Fatalf("状态码 = %d，响应 %v", status, doc)
	}
	customers, _ := doc["customers"].([]any)
	if len(customers) != 1 {
		t.Fatalf("管理员应看到同团队客户，实际 %v", customers)
	}
	first, _ := customers[0].(map[string]any)
	if first["id"] != "c-sales" {
		t.Errorf("客户 id = %v", first["id"])
	}
	if first["ownerName"] == "" {
		t.Errorf("ownerName 未补上: %v", first)
	}
}
