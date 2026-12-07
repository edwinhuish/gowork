package server_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"example.com/app/internal/bootstrap"
	"example.com/app/internal/config"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/role"
	"example.com/app/internal/service"
)

// sqliteDSN 给每个用例一份独立的库文件，用例之间不会互相看到对方的数据。
func sqliteDSN(t *testing.T) string {
	t.Helper()
	return fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)",
		filepath.Join(t.TempDir(), "app.db"))
}

// devConfigYAML 是开发环境的等价配置：SQLite + 内存缓存。种子逻辑已删除，
// 测试账号由 createAccount 直接写库（见 newTestApp）。
func devConfigYAML(t *testing.T) string {
	t.Helper()
	return fmt.Sprintf(`
app:
  name: app
  env: dev
http:
  addr: ":0"
  mode: debug
database:
  driver: sqlite
  dsn: %q
  log_level: silent
  auto_migrate: true
cache:
  driver: memory
  prefix: "test:"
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
`, sqliteDSN(t), t.TempDir())
}

// prodConfigYAML 是生产环境的等价配置：隐藏文档路由。
func prodConfigYAML(t *testing.T) string {
	t.Helper()
	return fmt.Sprintf(`
app:
  name: app
  env: prod
http:
  addr: ":0"
  mode: release
  cors_origins:
    - https://app.example.com
database:
  driver: sqlite
  dsn: %q
  log_level: silent
  auto_migrate: true
cache:
  driver: memory
  prefix: "test:"
  fallback_to_memory: false
  memory:
    persist: false
log:
  level: error
  format: text
jwt:
  secret: "prod-only-secret-0123456789abcdef"
  expire: 1
file:
  storageDir: %q
`, sqliteDSN(t), t.TempDir())
}

// createAccount 直接写库造一个账号。
//
// 本服务没有开放注册，种子逻辑也已删除：测试要账号就在装配后插一行，
// 密码摘要走与生产相同的 scrypt 路径（见 passwordHash）。
func createAccount(t *testing.T, app *bootstrap.App, email, password, role string) {
	t.Helper()

	u := &model.User{
		ID:           "test-" + email,
		Name:         "admin",
		Email:        email,
		PasswordHash: passwordHash(t, password),
		Role:         role,
		Status:       model.UserStatusActive,
		AuthVersion:  1,
	}
	if err := app.DB.Create(u).Error; err != nil {
		t.Fatalf("创建测试账号 %s: %v", email, err)
	}
}

// newTestApp 装配一个真实应用（SQLite + 内存缓存）并把 *bootstrap.App 交出来，
// 给需要直接改库的用例用（造普通账号、停用账号）。
func newTestApp(t *testing.T, cfgYAML string) (*httptest.Server, *bootstrap.App) {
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

	// 每个用例标配一个管理员：大多数用例都要登录态，直接给。
	createAccount(t, app, "admin@example.com", "admin123", role.Admin)

	srv := httptest.NewServer(app.Server.Handler())
	t.Cleanup(srv.Close)
	return srv, app
}

// newTestServer 只要 HTTP 服务本身。
func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv, _ := newTestApp(t, devConfigYAML(t))
	return srv
}

// login 登录并返回令牌与账号 id。
//
// 登录标识是邮箱（users.email），不是用户名：库里没有 username 列。
func login(t *testing.T, srv *httptest.Server, email, password string) (string, string) {
	t.Helper()

	status, _, doc := call(t, srv, http.MethodPost, "/api/auth/login",
		fmt.Sprintf(`{"email":%q,"password":%q}`, email, password), "")
	if status != http.StatusOK {
		t.Fatalf("登录 %s 的状态码 = %d，期望 200（响应 %v）", email, status, doc)
	}

	// 裸 JSON：token 与 user 直接在顶层，没有 data 信封。
	token, _ := doc["token"].(string)
	if token == "" {
		t.Fatalf("登录 %s 没有拿到 token", email)
	}
	user, _ := doc["user"].(map[string]any)
	id, _ := user["id"].(string)
	return token, id
}

// passwordHash 造一个与生产同格式的密码摘要（scrypt），供用例直接写库造账号。
//
// 不复用 bcrypt：存量库里的摘要全是 scrypt$salt$hash，用别的前缀写的账号在登录时
// 会走 sha256 回退分支，测的就不是真实路径了。
func passwordHash(t *testing.T, plain string) string {
	t.Helper()

	svc := service.NewAuthService(nil, nil, service.AuthConfig{Secret: "test-only", Expire: time.Hour})
	h, err := svc.HashPassword(plain)
	if err != nil {
		t.Fatalf("生成密码摘要: %v", err)
	}
	return h
}
