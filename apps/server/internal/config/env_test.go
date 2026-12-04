package config

import (
	"strings"
	"testing"
)

// 本文件守住「环境变量能覆盖任意配置项」这条承诺。
//
// 变量名由 yaml 路径推导（层级换下划线，无前缀；app 段自然带出 APP_ 前缀），
// 这里的用例逐类型钉住转换结果。新加的字段（database.port、
// cache.memory.save_interval…）不配环境变量没有意义，配了就必须生效。

const envFixture = `
app:
  env: dev
http:
  addr: ":9000"
  shutdown_timeout: 10
database:
  driver: sqlite
  seed: true
  params:
    sslmode: disable
cache:
  driver: memory
  memory:
    persist: true
jwt:
  secret: from-file
`

func TestEnvOverridesEveryType(t *testing.T) {
	path := writeConfig(t, envFixture)

	t.Setenv("HTTP_ADDR", ":18080")                                      // string
	t.Setenv("HTTP_SHUTDOWN_TIMEOUT", "30")                              // int
	t.Setenv("DATABASE_SEED", "false")                                   // bool
	t.Setenv("CACHE_MEMORY_PERSIST", "false")                            // *bool（三态开关）
	t.Setenv("DATABASE_PORT", "5433")                                    // 配置文件里没有的键
	t.Setenv("HTTP_CORS_ORIGINS", " https://a.test , https://b.test , ") // []string

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("加载配置: %v", err)
	}

	if cfg.HTTP.Addr != ":18080" {
		t.Errorf("http.addr = %q，期望 :18080", cfg.HTTP.Addr)
	}
	if cfg.HTTP.ShutdownTimeout != 30 {
		t.Errorf("http.shutdown_timeout = %d，期望 30", cfg.HTTP.ShutdownTimeout)
	}
	if cfg.Database.Seed {
		t.Error("database.seed 仍为 true，期望被 DATABASE_SEED=false 覆盖")
	}
	if cfg.Cache.Memory.Persist == nil || *cfg.Cache.Memory.Persist {
		t.Errorf("cache.memory.persist = %v，期望被覆盖成 false", cfg.Cache.Memory.Persist)
	}
	if cfg.Database.Port != 5433 {
		t.Errorf("database.port = %d，期望 5433（文件里没有这个键也要能覆盖）", cfg.Database.Port)
	}
	// 跨域白名单是精确匹配：带空格或者整串当一个元素，都会静默失效。
	if want := []string{"https://a.test", "https://b.test"}; len(cfg.HTTP.CORSOrigins) != 2 ||
		cfg.HTTP.CORSOrigins[0] != want[0] || cfg.HTTP.CORSOrigins[1] != want[1] {
		t.Errorf("cors_origins = %v，期望 %v", cfg.HTTP.CORSOrigins, want)
	}
	// 配置文件的其余键不受影响。
	if cfg.JWT.Secret != "from-file" {
		t.Errorf("jwt.secret = %q，期望仍为文件里的 from-file", cfg.JWT.Secret)
	}
}

// TestEnvExpireAcceptsDuration：jwt.expire 在文件里写小时数，在环境变量里
// 更自然的写法是时长（JWT_EXPIRE=24h），两种都必须落地。
func TestEnvExpireAcceptsDuration(t *testing.T) {
	t.Run("时长写法", func(t *testing.T) {
		path := writeConfig(t, envFixture)
		t.Setenv("JWT_EXPIRE", "24h")

		cfg, err := Load(path)
		if err != nil {
			t.Fatalf("加载配置: %v", err)
		}
		if cfg.JWT.ExpireDuration().Hours() != 24 {
			t.Errorf("jwt.expire = %v，期望 24h", cfg.JWT.ExpireDuration())
		}
	})

	t.Run("小时数写法", func(t *testing.T) {
		path := writeConfig(t, envFixture)
		t.Setenv("JWT_EXPIRE", "12")

		cfg, err := Load(path)
		if err != nil {
			t.Fatalf("加载配置: %v", err)
		}
		if cfg.JWT.ExpireDuration().Hours() != 12 {
			t.Errorf("jwt.expire = %v，期望 12h", cfg.JWT.ExpireDuration())
		}
	})

	t.Run("非整小时拒绝启动", func(t *testing.T) {
		path := writeConfig(t, envFixture)
		t.Setenv("JWT_EXPIRE", "90m")

		_, err := Load(path)
		if err == nil || !strings.Contains(err.Error(), "JWT_EXPIRE") {
			t.Fatalf("err = %v，期望点名 JWT_EXPIRE 并拒绝启动", err)
		}
	})
}

// TestEnvEmptyValueKeepsFileValue：容器编排里 `VAR=${VAR}` 展开成空串很常见，
// 那种情况必须保持配置文件的值，不能把生产密钥清成空。
func TestEnvEmptyValueKeepsFileValue(t *testing.T) {
	path := writeConfig(t, envFixture)
	t.Setenv("HTTP_ADDR", "")
	t.Setenv("JWT_SECRET", "")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("加载配置: %v", err)
	}
	if cfg.HTTP.Addr != ":9000" {
		t.Errorf("http.addr = %q，期望保持文件里的 :9000", cfg.HTTP.Addr)
	}
	if cfg.JWT.Secret != "from-file" {
		t.Errorf("jwt.secret = %q，期望保持文件里的 from-file", cfg.JWT.Secret)
	}
}

// TestEnvInvalidValueFailsFast：取值非法要拒绝启动并点名是哪个变量。
//
// 旧实现遇到非法数字会当成「没设置」直接跳过，于是 DATABASE_PORT=abc 这种
// 手滑会安静地留在默认值上；换成拒绝启动是刻意的行为改变。
func TestEnvInvalidValueFailsFast(t *testing.T) {
	path := writeConfig(t, envFixture)
	t.Setenv("HTTP_SHUTDOWN_TIMEOUT", "abc")

	_, err := Load(path)
	if err == nil {
		t.Fatal("非法取值仍然加载成功，期望报错")
	}
	if !strings.Contains(err.Error(), "HTTP_SHUTDOWN_TIMEOUT") {
		t.Errorf("err = %v，期望点名出错的变量", err)
	}
}

// TestEnvSkipsMapFields：map 类型的键（database.params）没有环境变量出口，
// 传进来也应当被忽略，而不是拼出半个连接串。
func TestEnvSkipsMapFields(t *testing.T) {
	path := writeConfig(t, envFixture)
	t.Setenv("DATABASE_PARAMS_SSLMODE", "require")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("加载配置: %v", err)
	}
	if got := cfg.Database.Params["sslmode"]; got != "disable" {
		t.Errorf("params.sslmode = %q，期望仍为文件里的 disable", got)
	}
}

// TestEnvAppEnvSwitchesToProd：APP_ENV 必须真的能切到生产校验。
//
// 这条线路决定「环境变量有没有生效」这件事本身：env 没切过去，后面每一条生产
// 校验都会静默跳过，看起来一切正常。
func TestEnvAppEnvSwitchesToProd(t *testing.T) {
	path := writeConfig(t, envFixture) // jwt.secret 只有 10 字符，生产校验会拒绝
	t.Setenv("APP_ENV", "prod")

	_, err := Load(path)
	if err == nil || !strings.Contains(err.Error(), "jwt.secret") {
		t.Fatalf("err = %v，期望按生产校验拒绝（jwt.secret 太短）", err)
	}
}

// TestEnvName 钉住命名规则：yaml 路径的层级与键名统一换成下划线、全大写。
func TestEnvName(t *testing.T) {
	cases := map[string]string{
		"app.env":                    "APP_ENV",
		"app.name":                   "APP_NAME",
		"http.addr":                  "HTTP_ADDR",
		"database.dsn":               "DATABASE_DSN",
		"cache.redis.addr":           "CACHE_REDIS_ADDR",
		"cache.memory.save_interval": "CACHE_MEMORY_SAVE_INTERVAL",
	}
	for key, want := range cases {
		if got := envName(key); got != want {
			t.Errorf("envName(%q) = %q，期望 %q", key, got, want)
		}
	}
}

// TestEnvAppNameNotOverridable：app.name 不能用环境变量改。
//
// 它决定变量命名空间的归属与默认缓存前缀；再让它走环境变量，已部署环境里按
// 旧名注入的变量会随一次改名全部失效。这里把行为钉住，免得以后有人「顺手支持一下」。
func TestEnvAppNameNotOverridable(t *testing.T) {
	path := writeConfig(t, envFixture) // app.name 没写，落默认 app
	t.Setenv("APP_NAME", "hijack")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("加载配置: %v", err)
	}
	if cfg.App.Name != "app" {
		t.Errorf("app.name = %q，期望仍是默认的 app（该值不可被环境变量覆盖）", cfg.App.Name)
	}
}
