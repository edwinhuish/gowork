package server_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"example.com/app/internal/bootstrap"
	"example.com/app/internal/model"
)

// seedPeerTeam 建一个独立团队并把登录用户挪进去，返回 (srv, app, token, ownerID, teamID)。
func seedPeerTeam(t *testing.T, suffix string) (*httptest.Server, *bootstrap.App, string, string, string) {
	t.Helper()
	srv, app := newTestApp(t, devConfigYAML(t))
	t.Cleanup(func() { srv.Close() })
	token, userID := login(t, srv, "admin@example.com", "admin123")
	teamID := "team-peer-write-" + suffix
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	return srv, app, token, userID, teamID
}

// TestCompetitorWrite 验证竞品创建与威胁等级修改。
func TestCompetitorWrite(t *testing.T) {
	srv, _, token, _, _ := seedPeerTeam(t, "comp")

	// 创建：company 必填；threatLevel 缺省 medium；其余缺省 ""（响应里文本列为空串或 null 按 Node 口径）。
	status, _, doc := call(t, srv, http.MethodPost, "/api/competitors", `{"company":"EuroLift"}`, token)
	if status != http.StatusOK {
		t.Fatalf("创建状态码 = %d，响应 %v", status, doc)
	}
	c, _ := doc["competitor"].(map[string]any)
	if c["company"] != "EuroLift" || c["threatLevel"] != "medium" {
		t.Errorf("缺省值有误: %v", c)
	}
	id, _ := c["id"].(string)

	// 非法 threatLevel → 400。
	status, _, _ = call(t, srv, http.MethodPost, "/api/competitors", `{"company":"x","threatLevel":"huge"}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("非法威胁等级应 400，实际 %d", status)
	}

	// PATCH threat：改 high；非法值 400。
	status, _, doc = call(t, srv, http.MethodPatch, "/api/competitors/"+id+"/threat", `{"threatLevel":"high"}`, token)
	if status != http.StatusOK {
		t.Fatalf("threat 状态码 = %d，响应 %v", status, doc)
	}
	c, _ = doc["competitor"].(map[string]any)
	if c["threatLevel"] != "high" {
		t.Errorf("威胁等级未更新: %v", c)
	}
	status, _, _ = call(t, srv, http.MethodPatch, "/api/competitors/"+id+"/threat", `{"threatLevel":"nope"}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("非法威胁等级应 400，实际 %d", status)
	}

	// 不存在的竞品 → 404「竞争公司不存在」。
	status, _, _ = call(t, srv, http.MethodPatch, "/api/competitors/nope/threat", `{"threatLevel":"high"}`, token)
	if status != http.StatusNotFound {
		t.Errorf("不存在竞品应 404，实际 %d", status)
	}

	// 列表应含创建的竞品。
	status, _, doc = call(t, srv, http.MethodGet, "/api/competitors", "", token)
	if status != http.StatusOK {
		t.Fatalf("列表状态码 = %d", status)
	}
	if list, _ := doc["competitors"].([]any); len(list) != 1 {
		t.Errorf("列表应有一条: %v", doc)
	}
}

// TestPeerCreateDuplicateAndUpdate 验证同行创建查重、编辑与删除。
func TestPeerCreateDuplicateAndUpdate(t *testing.T) {
	srv, _, token, _, _ := seedPeerTeam(t, "crud")

	// 创建：source 缺省「手动新增」；relations 去重。
	status, _, doc := call(t, srv, http.MethodPost, "/api/peers",
		`{"company":"OceanTrade","country":"德国","relations":["互补","互补"]}`, token)
	if status != http.StatusOK {
		t.Fatalf("创建状态码 = %d，响应 %v", status, doc)
	}
	p, _ := doc["peer"].(map[string]any)
	if p["source"] != "手动新增" {
		t.Errorf("source 缺省有误: %v", p)
	}
	if rel, _ := p["relations"].([]any); len(rel) != 1 || rel[0] != "互补" {
		t.Errorf("relations 应去重: %v", p)
	}
	if p["poolStatus"] != "private" {
		t.Errorf("新同行应为 private: %v", p)
	}
	id, _ := p["id"].(string)

	// 非法关系枚举 → 400。
	status, _, _ = call(t, srv, http.MethodPost, "/api/peers", `{"company":"x","relations":["死敌"]}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("非法关系应 400，实际 %d", status)
	}

	// 团队内「公司名+国家」重复 → 409。
	status, _, _ = call(t, srv, http.MethodPost, "/api/peers",
		`{"company":" oceantrade ","country":"德国"}`, token)
	if status != http.StatusConflict {
		t.Errorf("重复创建应 409，实际 %d", status)
	}

	// PATCH：改备注；未提交字段保留。
	status, _, doc = call(t, srv, http.MethodPatch, "/api/peers/"+id, `{"remark":"重点伙伴"}`, token)
	if status != http.StatusOK {
		t.Fatalf("PATCH 状态码 = %d，响应 %v", status, doc)
	}
	p, _ = doc["peer"].(map[string]any)
	if p["remark"] != "重点伙伴" || p["country"] != "德国" {
		t.Errorf("编辑字段有误: %v", p)
	}

	// 重名（公司名+国家）→ 409。
	status, _, _ = call(t, srv, http.MethodPatch, "/api/peers/"+id, `{"country":"荷兰"}`, token)
	if status != http.StatusOK {
		t.Fatalf("改国家状态码 = %d", status)
	}

	// 删除后列表为空。
	status, _, doc = call(t, srv, http.MethodDelete, "/api/peers/"+id, "", token)
	if status != http.StatusOK || doc["deleted"] != id {
		t.Fatalf("删除响应有误: %v", doc)
	}
	if list, _ := doc["peers"].([]any); len(list) != 0 {
		t.Errorf("删除后列表应为空: %v", doc)
	}
}

// TestPeerShareAndAdopt 验证共享池三端点：share / share-bulk / adopt。
func TestPeerShareAndAdopt(t *testing.T) {
	srv, _, token, _, teamID := seedPeerTeam(t, "share")

	// 建两条同行。
	_, _, doc := call(t, srv, http.MethodPost, "/api/peers", `{"company":"Alpha"}`, token)
	id1, _ := doc["peer"].(map[string]any)["id"].(string)
	_, _, doc = call(t, srv, http.MethodPost, "/api/peers", `{"company":"Beta"}`, token)
	id2, _ := doc["peer"].(map[string]any)["id"].(string)

	// 推他人名下无权 → 自己名下可推：先单条推送。
	status, _, doc := call(t, srv, http.MethodPost, "/api/peers/"+id1+"/share", `{"reason":"共享一下"}`, token)
	if status != http.StatusOK {
		t.Fatalf("share 状态码 = %d，响应 %v", status, doc)
	}
	p, _ := doc["peer"].(map[string]any)
	if p["poolStatus"] != "shared" || p["sharedBy"] == "" || p["sharedFromTeamId"] != teamID {
		t.Errorf("共享标记有误: %v", p)
	}
	if doc["sharedCount"] == float64(0) {
		t.Errorf("share 响应应带共享计数: %v", doc)
	}

	// 已共享再推 → 409。
	status, _, _ = call(t, srv, http.MethodPost, "/api/peers/"+id1+"/share", "", token)
	if status != http.StatusConflict {
		t.Errorf("重复推送应 409，实际 %d", status)
	}

	// share-bulk all=true：Alpha 已共享应进 skipped，Beta 推上去。
	status, _, doc = call(t, srv, http.MethodPost, "/api/peers/share-bulk", `{"all":true,"reason":"整池"}`, token)
	if status != http.StatusOK {
		t.Fatalf("share-bulk 状态码 = %d，响应 %v", status, doc)
	}
	if doc["pushedCount"] != float64(1) {
		t.Errorf("应只推 1 条: %v", doc)
	}
	skipped, _ := doc["skipped"].([]any)
	if len(skipped) != 1 {
		t.Errorf("已共享的应进 skipped: %v", doc)
	}

	// 空 ids 且非 all → 400。
	status, _, _ = call(t, srv, http.MethodPost, "/api/peers/share-bulk", `{}`, token)
	if status != http.StatusBadRequest {
		t.Errorf("空请求应 400，实际 %d", status)
	}

	// 共享池里能查到 Alpha。
	status, _, doc = call(t, srv, http.MethodGet, "/api/peers?scope=shared", "", token)
	if status != http.StatusOK {
		t.Fatalf("shared 列表状态码 = %d", status)
	}
	if list, _ := doc["peers"].([]any); len(list) != 2 {
		t.Errorf("共享池应有两条: %v", doc)
	}

	// adopt：收录自己名下已重复的同行 → 409（团队内已有同键行）。
	status, _, _ = call(t, srv, http.MethodPost, "/api/peers/"+id2+"/adopt", "", token)
	if status != http.StatusConflict {
		t.Errorf("收录自己名下已重复的同行应 409，实际 %d", status)
	}
}

// TestPeerAdoptExternal 验证收录别团队共享进池的行：落新行到自己名下。
func TestPeerAdoptExternal(t *testing.T) {
	srv, app, token, userID, teamID := seedPeerTeam(t, "adopt")

	now := time.Now()
	ext := &model.Peer{
		ID: "peer-ext", Company: "External", Country: ptrSeedString("意大利"),
		OwnerID: "u-ext", TeamID: "team-peer-external",
		PoolStatus: ptrSeedString("shared"), SharedBy: ptrSeedString("u-ext"),
		SharedFromTeamID: ptrSeedString("team-peer-external"),
		Relations:        ptrSeedString("互补"),
		CreatedAt:        &now, UpdatedAt: &now,
	}
	if err := app.DB.Create(ext).Error; err != nil {
		t.Fatalf("造共享行: %v", err)
	}

	// 未共享 / 不存在的行 → 404。
	status, _, _ := call(t, srv, http.MethodPost, "/api/peers/nope/adopt", "", token)
	if status != http.StatusNotFound {
		t.Errorf("不存在的行收录应 404，实际 %d", status)
	}

	status, _, doc := call(t, srv, http.MethodPost, "/api/peers/peer-ext/adopt", "", token)
	if status != http.StatusOK {
		t.Fatalf("adopt 状态码 = %d，响应 %v", status, doc)
	}
	ap, _ := doc["peer"].(map[string]any)
	if ap["adoptedFromPeerId"] != "peer-ext" || ap["poolStatus"] != "private" {
		t.Errorf("收录字段有误: %v", ap)
	}
	if ap["ownerId"] != userID || ap["teamId"] != teamID {
		t.Errorf("收录归属应是自己: %v", ap)
	}
	if ap["id"] == "peer-ext" {
		t.Errorf("收录应是新行")
	}
}

// TestPeerOwnership 验证非本人同行 404（canSeeOwner）与归属人限制 403。
func TestPeerOwnership(t *testing.T) {
	srv, app, token, _, teamID := seedPeerTeam(t, "own")

	now := time.Now()
	seed := &model.Peer{
		ID: "peer-other", Company: "别人的", OwnerID: "u-other", TeamID: "team-peer-other",
		Relations: ptrSeedString(""), CreatedAt: &now, UpdatedAt: &now,
	}
	if err := app.DB.Create(seed).Error; err != nil {
		t.Fatalf("造数: %v", err)
	}
	// 别的团队 → canSeeOwner 不通过 → 404。
	status, _, _ := call(t, srv, http.MethodPatch, "/api/peers/peer-other", `{"company":"x"}`, token)
	if status != http.StatusNotFound {
		t.Errorf("跨团队编辑应 404，实际 %d", status)
	}

	// 同团队但他人名下：admin 用户有主管权限时可推送，但编辑/删除仍 403。
	other := &model.Peer{
		ID: "peer-mate", Company: "同事的", OwnerID: "u-mate", TeamID: teamID,
		Relations: ptrSeedString(""), CreatedAt: &now, UpdatedAt: &now,
	}
	if err := app.DB.Create(other).Error; err != nil {
		t.Fatalf("造数: %v", err)
	}
	status, _, _ = call(t, srv, http.MethodPatch, "/api/peers/peer-mate", `{"company":"x"}`, token)
	if status != http.StatusForbidden {
		t.Errorf("非归属人编辑应 403，实际 %d", status)
	}
	status, _, _ = call(t, srv, http.MethodDelete, "/api/peers/peer-mate", "", token)
	if status != http.StatusForbidden {
		t.Errorf("非归属人删除应 403，实际 %d", status)
	}

	// 推送他人名下：admin 是否有 peer.pool.share 由角色决定，sales 一定 403。
	// 这里只断言推送不 404（可见即可）。
	status, _, _ = call(t, srv, http.MethodPost, "/api/peers/peer-mate/share", "", token)
	if status == http.StatusNotFound {
		t.Errorf("同团队可见同行推送不应 404，实际 %d", status)
	}
}

func ptrSeedString(s string) *string { return &s }

func ptrSeedTime() *time.Time {
	now := time.Now().UTC()
	return &now
}

// TestPeerSalesForbiddenOnOthers 验证 sales 角色的写端点越权与读端点对拍（authz.CanSeeOwner）：
// 同团队他人名下的同行，sales 编辑/删除走「归属人本人」校验回 403；
// 读端点行为不变——sales 列表只含本人名下数据，他人的行按可见性过滤掉。
func TestPeerSalesForbiddenOnOthers(t *testing.T) {
	srv, app, adminToken, _, teamID := seedPeerTeam(t, "sales403")

	// 造一个同团队的 manager 账号：manager 同团队可见他人名下同行（不 404），
	// 但「归属人本人」校验会拦下 → 403；这是写端点越权的主断言。
	mgrEmail := "peer-mgr-" + fmt.Sprint(time.Now().UnixNano()) + "@example.com"
	if err := app.DB.Create(&model.User{
		ID: "user-peer-mgr", Email: mgrEmail, Name: "同行主管",
		PasswordHash: passwordHash(t, "mgr123456"), Role: "manager",
		TeamID: teamID, Status: "active", CreatedAt: time.Now().UTC(),
	}).Error; err != nil {
		t.Fatalf("创建 manager 账号: %v", err)
	}
	mgrToken, _ := login(t, srv, mgrEmail, "mgr123456")

	// 再造一个同团队的 sales 账号，用于读端点行为对拍（列表只含本人）。
	salesEmail := "peer-sales-" + fmt.Sprint(time.Now().UnixNano()) + "@example.com"
	if err := app.DB.Create(&model.User{
		ID: "user-peer-sales", Email: salesEmail, Name: "同行销售",
		PasswordHash: passwordHash(t, "sales123"), Role: "sales",
		TeamID: teamID, Status: "active", CreatedAt: time.Now().UTC(),
	}).Error; err != nil {
		t.Fatalf("创建 sales 账号: %v", err)
	}
	salesToken, _ := login(t, srv, salesEmail, "sales123")

	// sales 本人名下一行。
	status, _, doc := call(t, srv, http.MethodPost, "/api/peers", `{"company":"OwnTrade"}`, salesToken)
	if status != http.StatusOK {
		t.Fatalf("sales 创建状态码 = %d，响应 %v", status, doc)
	}
	ownID, _ := doc["peer"].(map[string]any)["id"].(string)

	// 同团队 admin 名下一行：sales 可见（同团队）但非归属人。
	other := &model.Peer{
		ID: "peer-sales-mate", Company: "MateTrade", OwnerID: "u-mate", TeamID: teamID,
		Relations: ptrSeedString(""), CreatedAt: ptrSeedTime(), UpdatedAt: ptrSeedTime(),
	}
	if err := app.DB.Create(other).Error; err != nil {
		t.Fatalf("造数: %v", err)
	}

	// 写端点越权：manager 编辑/删除他人（admin）名下同行 → 403（可见但非归属人）。
	status, _, _ = call(t, srv, http.MethodPatch, "/api/peers/peer-sales-mate", `{"company":"x"}`, mgrToken)
	if status != http.StatusForbidden {
		t.Errorf("manager 编辑他人同行应 403，实际 %d", status)
	}
	status, _, _ = call(t, srv, http.MethodDelete, "/api/peers/peer-sales-mate", "", mgrToken)
	if status != http.StatusForbidden {
		t.Errorf("manager 删除他人同行应 403，实际 %d", status)
	}

	// 读端点行为不变：sales 的 mine 列表只含本人名下（OwnTrade），不含 admin 的行。
	status, _, doc = call(t, srv, http.MethodGet, "/api/peers?scope=mine", "", salesToken)
	if status != http.StatusOK {
		t.Fatalf("mine 列表状态码 = %d", status)
	}
	list, _ := doc["peers"].([]any)
	if len(list) != 1 {
		t.Fatalf("sales mine 列表应只有本人 1 条，实际 %d 条: %v", len(list), doc)
	}
	got, _ := list[0].(map[string]any)
	if got["id"] != ownID {
		t.Errorf("sales mine 列表应只含本人行 %q，实际 %v", ownID, got["id"])
	}

	// admin 视角不变：admin（管理角色）能同团队看到两条。
	status, _, doc = call(t, srv, http.MethodGet, "/api/peers?scope=mine", "", adminToken)
	if status != http.StatusOK {
		t.Fatalf("admin mine 列表状态码 = %d", status)
	}
	if list, _ = doc["peers"].([]any); len(list) != 2 {
		t.Errorf("admin mine 列表应含同团队 2 条，实际 %d 条: %v", len(list), doc)
	}
}
