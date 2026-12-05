package server_test

import (
	"net/http"
	"testing"
	"time"

	"example.com/app/internal/model"
)

// TestProductsEndpoint 验证产品列表：{products, categories} 形状、canSeeOwner 可见性、
// updated_at 倒序、分类合并去重排序、未填数值列缺键、tags 解析。
func TestProductsEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-products"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	if err := app.DB.Create(&model.User{
		ID: "sales-pd", Name: "赵六", Email: "salespd@example.com", PasswordHash: "x", Role: "sales", TeamID: teamID, Status: "active",
	}).Error; err != nil {
		t.Fatalf("写入同事: %v", err)
	}

	base := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	tags := `["工业","防水"]`
	net := 1.5
	products := []model.Product{
		{ID: "pr-old", NameZh: "旧", Category: "  LED  灯 ", Unit: "", Currency: "", Price: 10,
			TagsJSON: &tags, OwnerID: userID, TeamID: teamID, UpdatedAt: timePtr(base)},
		{ID: "pr-new", NameZh: "新", Category: "LED 灯", Unit: "set", Currency: "EUR", Price: 20,
			NetWeight: &net, HasBattery: 1, OwnerID: userID, TeamID: teamID, UpdatedAt: timePtr(base.Add(2 * time.Hour))},
		// 同团队同事名下：admin 可见，分类进 categories。
		{ID: "pr-colleague", NameZh: "同事", Category: "阀门", OwnerID: "sales-pd", TeamID: teamID, UpdatedAt: timePtr(base.Add(time.Hour))},
		// 外部团队：不可见。
		{ID: "pr-other", NameZh: "外部", Category: "机密", OwnerID: userID, TeamID: "team-other", UpdatedAt: timePtr(base.Add(9 * time.Hour))},
	}
	for i := range products {
		if err := app.DB.Create(&products[i]).Error; err != nil {
			t.Fatalf("写入产品: %v", err)
		}
	}
	catsJSON := `["阀门","配件"]`
	if err := app.DB.Create(&model.TeamSystemSettings{TeamID: teamID, ProductCategoriesJSON: &catsJSON}).Error; err != nil {
		t.Fatalf("写入团队设置: %v", err)
	}

	status, _, doc := call(t, srv, http.MethodGet, "/api/tools/products", "", token)
	if status != http.StatusOK {
		t.Fatalf("状态码 = %d，响应 %v", status, doc)
	}
	list, _ := doc["products"].([]any)
	if len(list) != 3 {
		t.Fatalf("products 应含本团队 3 条，实际 %v", list)
	}
	first, _ := list[0].(map[string]any)
	if first["id"] != "pr-new" {
		t.Errorf("products[0].id = %v，期望最新更新的排前", first["id"])
	}
	// unit/currency 默认值；netWeight 有值；hasBattery 布尔化。
	if first["unit"] != "set" || first["currency"] != "EUR" || first["hasBattery"] != true {
		t.Errorf("pr-new 字段 = %v", first)
	}
	if first["netWeight"] != 1.5 {
		t.Errorf("netWeight = %v，期望 1.5", first["netWeight"])
	}

	old := findProduct(list, "pr-old")
	if old == nil {
		t.Fatal("未找到 pr-old")
	}
	if old["unit"] != "pcs" || old["currency"] != "USD" {
		t.Errorf("空 unit/currency 应回落 pcs/USD，实际 %v/%v", old["unit"], old["currency"])
	}
	// 未填重量：键应缺失（omitempty），而不是 0。
	if _, ok := old["netWeight"]; ok {
		t.Errorf("未填 netWeight 不应出现该键，实际 %v", old["netWeight"])
	}
	tagsOut, _ := old["tags"].([]any)
	if len(tagsOut) != 2 || tagsOut[0] != "工业" {
		t.Errorf("tags 解析错误: %v", old["tags"])
	}

	// categories = 配置(阀门,配件) ∪ 产品(旧产品 "  LED  灯 "→"LED 灯", 新产品 "LED 灯", 同事 "阀门")，
	// 去重后：阀门、配件、LED 灯，按字节序排序。
	cats, _ := doc["categories"].([]any)
	got := map[string]bool{}
	for _, c := range cats {
		got[c.(string)] = true
	}
	for _, want := range []string{"LED 灯", "配件", "阀门"} {
		if !got[want] {
			t.Errorf("categories 缺少 %q，实际 %v", want, cats)
		}
	}
	if got["机密"] {
		t.Errorf("不可见产品的分类不应出现: %v", cats)
	}

	status, _, _ = call(t, srv, http.MethodGet, "/api/tools/products", "", "")
	if status != http.StatusUnauthorized {
		t.Errorf("未登录状态码 = %d", status)
	}
}

func findProduct(list []any, id string) map[string]any {
	for _, item := range list {
		m, _ := item.(map[string]any)
		if m["id"] == id {
			return m
		}
	}
	return nil
}
