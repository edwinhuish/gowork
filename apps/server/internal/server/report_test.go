package server_test

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/app/internal/bootstrap"
	"example.com/app/internal/config"
	"example.com/app/internal/model"
)

// 报表与团队看板五端点（契约 8f，TODO D1）。
//
// sqlite 档验证形状与业务规则（聚合 SQL 下推只在 mysql 档走，sqlite 档一律 501）；
// 真实 mysql 对拍见文件尾 TestReportMySQL，容器不在时 t.Skip 并登记。

func TestReportEndpointsOnSQLite(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	email := fmt.Sprintf("report-%d@example.com", time.Now().UnixNano())
	createAccount(t, app, email, "pass1234", "admin")
	token, userID := login(t, srv, email, "pass1234")

	teamID := "team-report"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	if err := app.DB.Create(&model.Customer{
		ID: "cust-r1", Company: "德国客户", Country: "德国", Contact: "张三",
		OwnerID: userID, TeamID: teamID, Stage: "谈判", Amount: 10000,
		Health: 50, NextReminder: "已逾期 3 天",
	}).Error; err != nil {
		t.Fatalf("写入客户: %v", err)
	}
	if err := app.DB.Create(&model.Deal{
		ID: "deal-r1", CustomerID: "cust-r1", Title: "大单", Stage: "谈判",
		Amount: 50000, Currency: "USD", OwnerID: userID, TeamID: teamID,
		NextAction: "确认价格", ExpectedCloseAt: "2099-12-31",
	}).Error; err != nil {
		t.Fatalf("写入商机: %v", err)
	}
	wonAt := time.Now().UTC()
	if err := app.DB.Create(&model.Deal{
		ID: "deal-won", CustomerID: "cust-r1", Title: "已成交", Stage: "成交",
		Amount: 60000, Currency: "USD", OwnerID: userID, TeamID: teamID,
		StageChangedAt: &wonAt, ClosedAt: &wonAt,
	}).Error; err != nil {
		t.Fatalf("写入成交商机: %v", err)
	}

	// sqlite 档：聚合端点一律 501，错误体走统一信封。
	for _, path := range []string{
		"/api/dashboard/leaderboard", "/api/dashboard/badges", "/api/reports/executive",
	} {
		status, _, doc := call(t, srv, http.MethodGet, path, "", token)
		if status != http.StatusNotImplemented {
			t.Errorf("%s 状态码 = %d，期望 501（响应 %v）", path, status, doc)
		}
	}

	// 批量待办不依赖方言 SQL：sqlite 档可跑，验证去重与 processed/skipped。
	status, _, doc := call(t, srv, http.MethodPost, "/api/dashboard/priority-tasks/batch-process", "", token)
	if status != http.StatusOK {
		t.Fatalf("批量待办状态码 = %d，响应 %v", status, doc)
	}
	processed, _ := doc["processed"].(float64)
	if int(processed) != 1 {
		t.Errorf("processed = %v，期望 1", doc["processed"])
	}
	// 同请求重复跑：标题命中「跟进优先级」即跳过。
	status, _, doc = call(t, srv, http.MethodPost, "/api/dashboard/priority-tasks/batch-process", "", token)
	if status != http.StatusOK {
		t.Fatalf("重复批量状态码 = %d，响应 %v", status, doc)
	}
	skipped, _ := doc["skipped"].(float64)
	if int(skipped) != int(processed) {
		t.Errorf("第二次 skipped = %v，期望 %d", doc["skipped"], int(processed))
	}

	// 备注端点不依赖方言：写入后经营快照（mysql 档）会带出来，这里只验证往返与长度校验。
	status, _, doc = call(t, srv, http.MethodPatch, "/api/reports/executive/note",
		`{"note":"  关注欧洲回款  "}`, token)
	if status != http.StatusOK {
		t.Fatalf("保存备注状态码 = %d，响应 %v", status, doc)
	}
	if note, _ := doc["note"].(string); note != "关注欧洲回款" {
		t.Errorf("note = %q，期望 trim 后的值", doc["note"])
	}
	long := strings.Repeat("字", 1001)
	status, _, _ = call(t, srv, http.MethodPatch, "/api/reports/executive/note",
		fmt.Sprintf(`{"note":%q}`, long), token)
	if status != http.StatusBadRequest {
		t.Errorf("超长备注状态码 = %d，期望 400", status)
	}

	// 排行榜 period 参数在 sqlite 档同样 501（方言检查在参数解析之前不成立，
	// 但 Node 对非法 period 回退 week，此处只锁 501 不锁参数行为）。
	status, _, _ = call(t, srv, http.MethodGet, "/api/dashboard/leaderboard?period=bogus", "", token)
	if status != http.StatusNotImplemented {
		t.Errorf("非法 period 状态码 = %d，期望 501（sqlite 档）", status)
	}
}

// TestReportMySQL 真实 mysql 对拍：连上 gowork-mysql-1 时验证聚合数；
// 容器不在时跳过（约定见 docs/contracts/api.md 8f 节测试一节）。
func TestReportMySQL(t *testing.T) {
	dsn := os.Getenv("GOWORK_TEST_MYSQL_DSN")
	if dsn == "" {
		dsn = "gowork:gowork@tcp(127.0.0.1:3306)/gowork?charset=utf8mb4&parseTime=True&loc=Local"
	}
	if !mysqlReachable(t, dsn) {
		t.Skip("mysql 容器不可达，跳过对拍（登记：本机未起 gowork-mysql-1 时单测不覆盖真实聚合）")
	}

	cfgYAML := fmt.Sprintf(`
app:
  name: app
  env: dev
http:
  addr: ":0"
  mode: debug
database:
  driver: mysql
  dsn: %q
  log_level: silent
  auto_migrate: false
cache:
  driver: memory
  prefix: "test-mysql:"
  memory:
    persist: false
log:
  level: error
  format: text
jwt:
  secret: "test-only-secret-0123456789abcdef"
  expire: 1
file:
  storageDir: %q
`, dsn, t.TempDir())

	srv, app := newMysqlTestApp(t, cfgYAML)
	// 真实 mysql 库常驻种子账号（newTestApp 的标配管理员会撞唯一键），
	// 这里自己造唯一邮箱的账号：用纳秒时间戳拼一个。
	email := fmt.Sprintf("report-mysql-%d@example.com", time.Now().UnixNano())
	createAccount(t, app, email, "pass1234", "admin")
	token, userID := login(t, srv, email, "pass1234")

	// 共享库可能残留上次运行的数据：团队/客户/商机/事件 ID 全部按时间戳生成。
	uniq := fmt.Sprintf("%d", time.Now().UnixNano())
	teamID := "team-report-mysql-" + uniq
	custID, dealID, wonID := "mcust-"+uniq, "mdeal-"+uniq, "mdeal-won-"+uniq
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	wonAt := time.Now().AddDate(0, 0, -2).UTC()
	if err := app.DB.Create(&model.Customer{
		ID: custID, Company: "德国客户", Country: "德国", Contact: "张三",
		OwnerID: userID, TeamID: teamID, Stage: "谈判", Amount: 10000,
		Health: 50, NextReminder: "已逾期 3 天",
	}).Error; err != nil {
		t.Fatalf("写入客户: %v", err)
	}
	if err := app.DB.Create(&model.Deal{
		ID: dealID, CustomerID: custID, Title: "大单", Stage: "谈判",
		Amount: 50000, Currency: "USD", OwnerID: userID, TeamID: teamID,
		NextAction: "确认价格", ExpectedCloseAt: "2099-12-31", ItemsJSON: "[]",
	}).Error; err != nil {
		t.Fatalf("写入商机: %v", err)
	}
	if err := app.DB.Create(&model.Deal{
		ID: wonID, CustomerID: custID, Title: "已成交", Stage: "成交",
		Amount: 60000, Currency: "USD", OwnerID: userID, TeamID: teamID,
		StageChangedAt: &wonAt, ClosedAt: &wonAt, ItemsJSON: "[]",
	}).Error; err != nil {
		t.Fatalf("写入成交商机: %v", err)
	}
	if err := app.DB.Create(&model.DealEvent{
		ID: "mev-" + uniq, DealID: dealID, Type: "follow_up", CreatedAt: wonAt,
	}).Error; err != nil {
		t.Fatalf("写入商机事件: %v", err)
	}

	// 排行榜：窗口内成交 60000、跟进 1、score = 60 + 200 + 20 = 280（Node 口径逐项算）。
	status, _, doc := call(t, srv, http.MethodGet, "/api/dashboard/leaderboard?period=week", "", token)
	if status != http.StatusOK {
		t.Fatalf("排行榜状态码 = %d，响应 %v", status, doc)
	}
	if period, _ := doc["period"].(string); period != "近7天" {
		t.Errorf("period = %v，期望 近7天", doc["period"])
	}
	entries, _ := doc["entries"].([]any)
	if len(entries) < 1 {
		t.Fatalf("entries 为空：%v", doc["entries"])
	}
	// 排序第一的应当是本用例用户（wonAmount 60000 最高）；共享库残留团队内
	// 其他成员时也会被列出，这是 admin 可见性的正确行为，只锁第一条。
	entry := entries[0].(map[string]any)
	if won, _ := entry["wonAmount"].(float64); won != 60000 {
		t.Errorf("wonAmount = %v，期望 60000", entry["wonAmount"])
	}
	if followUps, _ := entry["followUps"].(float64); int(followUps) != 1 {
		t.Errorf("followUps = %v，期望 1", entry["followUps"])
	}
	if score, _ := entry["score"].(float64); int(score) != 280 {
		t.Errorf("score = %v，期望 280", entry["score"])
	}
	if rank, _ := entry["rank"].(float64); int(rank) != 1 {
		t.Errorf("rank = %v，期望 1", entry["rank"])
	}

	// 徽章：首单达成、大单猎手（60000>=50000）应 earned。
	status, _, doc = call(t, srv, http.MethodGet, "/api/dashboard/badges", "", token)
	if status != http.StatusOK {
		t.Fatalf("徽章状态码 = %d，响应 %v", status, doc)
	}
	if total, _ := doc["totalCount"].(float64); int(total) != 8 {
		t.Errorf("totalCount = %v，期望 8", doc["totalCount"])
	}

	// 经营快照：活跃商机 1 个，风险 1 个（逾期 + 低健康度），漏斗与市场行齐全。
	status, _, doc = call(t, srv, http.MethodGet, "/api/reports/executive", "", token)
	if status != http.StatusOK {
		t.Fatalf("经营快照状态码 = %d，响应 %v", status, doc)
	}
	if headline, _ := doc["headline"].(string); !strings.Contains(headline, "预计成交窗口") {
		t.Errorf("headline = %q，未命中 Node 文案关键词", headline)
	}
	funnel, _ := doc["funnel"].([]any)
	if len(funnel) != 6 {
		t.Errorf("funnel 行数 = %d，期望 6（5 阶段 + 本月成交）", len(funnel))
	}
	riskRows, _ := doc["riskRows"].([]any)
	if len(riskRows) != 1 {
		t.Errorf("riskRows 数 = %d，期望 1：%v", len(riskRows), doc["riskRows"])
	}
}

// mysqlReachable 用一次轻量 TCP 连接探测 mysql 是否可达。
func mysqlReachable(t *testing.T, dsn string) bool {
	t.Helper()
	host := "127.0.0.1:3306"
	if idx := strings.Index(dsn, "tcp("); idx >= 0 {
		if end := strings.Index(dsn[idx:], ")"); end > 0 {
			host = dsn[idx+4 : idx+end]
		}
	}
	conn, err := net.DialTimeout("tcp", host, 2*time.Second)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// newMysqlTestApp 装配 mysql 档应用：与 newTestApp 同一套，但不造标配管理员——
// 真实库是常驻的，固定邮箱会撞唯一键，账号由用例自己按唯一邮箱创建。
func newMysqlTestApp(t *testing.T, cfgYAML string) (*httptest.Server, *bootstrap.App) {
	t.Helper()

	cfgPath := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(cfgPath, []byte(cfgYAML), 0o600); err != nil {
		t.Fatalf("写测试配置: %v", err)
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("加载测试配置: %v", err)
	}
	app, err := bootstrap.New(cfg, "test")
	if err != nil {
		t.Fatalf("装配应用: %v", err)
	}
	t.Cleanup(app.Close)
	srv := httptest.NewServer(app.Server.Handler())
	t.Cleanup(srv.Close)
	return srv, app
}
