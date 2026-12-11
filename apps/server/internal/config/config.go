// Package config 负责加载与校验应用配置。
//
// 优先级：配置文件 < .env < 进程环境变量。配置文件由 -config 指定（默认
// configs/config.yaml），.env 由 godotenv 从工作目录读取（不存在则跳过）；
// godotenv 不覆盖已有变量，所以容器/Docker 注入的环境变量优先级最高。
// 生产环境的密码、连接串一律走环境变量，不进仓库。
//
// 变量名由字段的 yaml 路径推导（大写 + 层级换下划线）：
//
//	app.env                    -> APP_ENV
//	http.addr                  -> HTTP_ADDR
//	database.dsn               -> DATABASE_DSN
//	cache.memory.save_interval -> CACHE_MEMORY_SAVE_INTERVAL
//
// 加一个字段就自动多了对应的环境变量；取值非法（DATABASE_PORT=abc）会拒绝启动，
// 而不是像以前那样当作没设置——那种静默忽略最贵的后果是「生产的密码没生效」。
//
// 存储相关的配置都遵循同一个思路：**用配置项切换实现，而不是改代码**。
// 数据库靠 database.driver（postgres | mysql | sqlite），
// 缓存靠 cache.driver（redis | memory），两者互不牵连，可以任意组合。
package config

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-viper/mapstructure/v2"
	"github.com/joho/godotenv"
	"github.com/spf13/viper"

	"example.com/app/internal/pkg/dialect"
)

// 支持的数据库驱动。取值定义在 pkg/dialect，配置校验与连接装配共用同一组字面量。
const (
	DriverPostgres = dialect.Postgres
	DriverMySQL    = dialect.MySQL
	DriverSQLite   = dialect.SQLite
)

// 支持的缓存驱动。
const (
	CacheRedis  = "redis"
	CacheMemory = "memory"
)

// defaultPorts 是各驱动的默认端口，未显式配置时使用。
var defaultPorts = map[string]int{
	DriverPostgres: 5432,
	DriverMySQL:    3306,
}

// Config 是应用配置的根。
type Config struct {
	App      App      `yaml:"app"`
	HTTP     HTTP     `yaml:"http"`
	Database Database `yaml:"database"`
	Cache    Cache    `yaml:"cache"`
	JWT      JWT      `yaml:"jwt"`
	Log      Log      `yaml:"log"`
	Plugin   Plugin   `yaml:"plugin"`
	File     File     `yaml:"file"`
	Mail     Mail     `yaml:"mail"`
}

// File 是文件中心的存储配置（TODO D3）。
type File struct {
	// StorageDir 是文件存储根目录；缺省 data/files。
	StorageDir string `yaml:"storageDir"`
}

// Mail 是邮件中心（TODO D5）的连接配置。
//
// 邮件中心按团队配置各自的 IMAP / SMTP 账号（mail_center_accounts），这里的
// 全局段只是「进程级默认值」：未在账号上显式给连接参数时用它兜底。
// IMAP / SMTP 任一段未配置不算启动错误——邮件中心对未配置的账号返回
// 503「邮件服务未配置」，服务其余部分照常运行。
type Mail struct {
	// SyncInterval 是定时同步的间隔秒数；0 用默认 300（5 分钟）。
	SyncInterval int `yaml:"sync_interval"`
	// SyncEnabled 关掉定时同步（手动触发端点不受影响），默认开。
	SyncEnabled bool `yaml:"sync_enabled"`
	// IMAP 是默认 IMAP 连接参数；账号自身未给 host 时使用。
	IMAP MailIMAP `yaml:"imap"`
	// SMTP 是默认 SMTP 连接参数；账号自身未给 host 时使用。
	SMTP MailSMTP `yaml:"smtp"`
}

// MailIMAP 是 IMAP 连接参数（TLS 恒开：993 端口明文 IMAP 已不可接受）。
type MailIMAP struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	Username string `yaml:"username"`
	Password string `yaml:"password"`
	Mailbox  string `yaml:"mailbox"` // 起始信箱名，缺省 INBOX
}

// MailSMTP 是 SMTP 连接参数（TLS 恒开：STARTTLS 可用时自动升级，端口 465 隐式 TLS）。
type MailSMTP struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	Username string `yaml:"username"`
	Password string `yaml:"password"`
	From     string `yaml:"from"` // 信封 From 缺省值
}

// Plugin 是插件宿主配置（详见 docs/plugins.md）。
type Plugin struct {
	// Dir 是插件根目录，每个启用插件一个子目录；为空时禁用插件宿主。
	Dir string `yaml:"dir"`
	// Enabled 是启用插件的名单（目录名，kebab-case）。空名单 = 一个都不启用。
	// 单个插件装载失败进 degraded，由宿主定时重试，不阻断启动。
	Enabled []string `yaml:"enabled"`
	// MemLimit 是每个插件执行体（内嵌引擎 runtime）的内存硬上限（MB）；
	// 0 用宿主默认（64MB）。也可经环境变量 GOWORK_PLUGIN_MEM_LIMIT 覆盖。
	MemLimitMB int `yaml:"mem_limit_mb"`
	// IdleTimeout 是插件执行体空闲多久后被驱逐（Close 含 onStop）并回退
	// 到未装载态，下次请求重新装载。nil（未配置）默认 10m；配置为 0 显式禁用。
	IdleTimeout *time.Duration `yaml:"idle_timeout"`
	// AllowedHTTPHosts 是 http.request 能力的宿主级出站域名白名单：裸域名清单
	// （如 api.example.com，不带 scheme/端口），子域名按段边界放行。空 = 全部
	// 拒绝。也可经环境变量 GOWORK_PLUGIN_HTTP_HOSTS（逗号分隔）覆盖。
	AllowedHTTPHosts []string `yaml:"allowed_http_hosts"`
	// Secrets 是宿主密钥表（secret.get 的取数源）：key → 值。manifest 声明了
	// secret:<key> 的插件只能读到这张表里存在的 key，缺失按 NotFound 报错。
	// 单个 key 也可经环境变量 GOWORK_PLUGIN_SECRET_<KEY 大写> 覆盖（map 字段
	// 不走通用环境变量推导，按 key 逐个透出）。
	Secrets map[string]string `yaml:"secrets"`
}

// AllowedHTTPHostList 返回 http.request 的出站域名白名单。
// 环境变量 GOWORK_PLUGIN_HTTP_HOSTS（逗号分隔裸域名）优先于 YAML 配置。
func (p Plugin) AllowedHTTPHostList() []string {
	if v := os.Getenv("GOWORK_PLUGIN_HTTP_HOSTS"); v != "" {
		return strings.Split(v, ",")
	}
	return p.AllowedHTTPHosts
}

// SecretValue 返回一个宿主密钥的值（ok=false = 表里没有这个 key）。
// 环境变量 GOWORK_PLUGIN_SECRET_<KEY>（KEY 转大写、非字母数字转下划线）优先
// 于 YAML 密钥表。
func (p Plugin) SecretValue(key string) (string, bool) {
	if v := os.Getenv("GOWORK_PLUGIN_SECRET_" + secretEnvKey(key)); v != "" {
		return v, true
	}
	v, ok := p.Secrets[key]
	return v, ok
}

// secretEnvKey 把密钥 key 规范成环境变量名段：大写，非字母数字转下划线。
func secretEnvKey(key string) string {
	up := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z':
			return r - 'a' + 'A'
		case (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9'):
			return r
		default:
			return '_'
		}
	}, key)
	return up
}

// PluginIdleTimeout 返回插件空闲驱逐时限（未配置默认 10m，0=禁用）。
func (p Plugin) PluginIdleTimeout() time.Duration {
	if p.IdleTimeout == nil {
		return 10 * time.Minute
	}
	return *p.IdleTimeout
}

// MemLimitBytes 返回执行体内存上限（字节）；0 = 未配置（宿主给默认 64MB）。
// 环境变量 GOWORK_PLUGIN_MEM_LIMIT（MB 数值）优先于 YAML 配置。
func (p Plugin) MemLimitBytes() int64 {
	if v := os.Getenv("GOWORK_PLUGIN_MEM_LIMIT"); v != "" {
		if mb, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && mb > 0 {
			return int64(mb) << 20
		}
	}
	if p.MemLimitMB > 0 {
		return int64(p.MemLimitMB) << 20
	}
	return 0
}

// PluginEnabled 返回启用插件的集合。
func (p Plugin) PluginEnabled() map[string]bool {
	m := make(map[string]bool, len(p.Enabled))
	for _, n := range p.Enabled {
		m[n] = true
	}
	return m
}

// App 是应用级元信息。
type App struct {
	// Name 用于日志、缓存前缀等处的标识，换成自己的项目名即可。
	Name string `yaml:"name"`
	// Env 取 dev | prod，影响若干启动期安全校验。
	Env string `yaml:"env"`
}

// HTTP 是 HTTP 服务配置。
type HTTP struct {
	Addr string `yaml:"addr"`
	// Mode 取 debug | release。release（或 app.env=prod）时不注册 /openapi.json
	// 与 /docs 这两条文档路由，生产对外接口集合因此与不带文档时一致。
	Mode        string   `yaml:"mode"`
	CORSOrigins []string `yaml:"cors_origins"`
	// ShutdownTimeout 是优雅退出的等待秒数。
	ShutdownTimeout int `yaml:"shutdown_timeout"`
	// IdempotencyTTL 是幂等结果的保留时长（小时），默认 24。
	// 带幂等键的写请求在 TTL 内重放会拿到第一次的响应；0 表示关闭幂等
	// 中间件（带键也照常执行，不校验键格式）。
	IdempotencyTTL int `yaml:"idempotency_ttl"`
}

// Database 描述数据库连接。
//
// 两种写法二选一：
//  1. 直接给 dsn —— 完全掌控连接串，适合云厂商托管的特殊参数；
//  2. 拆成 host/port/user/password/name + params —— 换驱动时只改 driver 一个字段，
//     其余键名不变（postgres 与 mysql 共用同一组键），避免换库就得重写连接串。
type Database struct {
	Driver   string `yaml:"driver"` // postgres | mysql | sqlite
	DSN      string `yaml:"dsn"`    // 显式连接串，非空时忽略下面的拆分字段
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	User     string `yaml:"user"`
	Password string `yaml:"password"`
	Name     string `yaml:"name"`
	// Params 是附加连接参数，语义按驱动解释：
	// postgres 拼成 key=value（sslmode、search_path…），mysql 拼成 query（charset、loc…）。
	Params map[string]string `yaml:"params"`

	MaxOpen     int  `yaml:"max_open"`
	MaxIdle     int  `yaml:"max_idle"`
	MaxLifetime int  `yaml:"max_lifetime"` // 秒
	AutoMigrate bool `yaml:"auto_migrate"`

	// LogLevel 取 silent | error | warn | info，默认 warn（只打慢查询与错误）。
	LogLevel string `yaml:"log_level"`

	// prod 由 Load 按 app.env 填入，不来自配置文件：它决定连接串里的安全默认值
	// （见 ResolvedDSN），不能交给使用方随手覆盖。
	prod bool
}

// Cache 描述缓存实现。
type Cache struct {
	Driver string `yaml:"driver"` // redis | memory
	// Prefix 统一加在业务 key 前，两套实现都生效，切换驱动后 key 语义不变。
	Prefix string `yaml:"prefix"`
	// FallbackToMemory 仅在 driver=redis 时有意义：连接失败是否退回内存实现。
	// 生产应设为 false —— 带病降级会让人误以为多实例共享还在生效。
	FallbackToMemory bool         `yaml:"fallback_to_memory"`
	Redis            RedisConfig  `yaml:"redis"`
	Memory           MemoryConfig `yaml:"memory"`
}

// RedisConfig 是 redis 连接参数。
type RedisConfig struct {
	Addr     string `yaml:"addr"`
	Password string `yaml:"password"`
	DB       int    `yaml:"db"`
	// DialTimeout 是连接与读写超时（秒），默认 2。
	DialTimeout int `yaml:"dial_timeout"`
}

// MemoryConfig 控制进程内缓存的行为。
//
// 内存实现支持落盘：退出时把未过期数据写进快照，下次启动加载回来。
// 这样开发环境不用起 Redis，重启后登录态、限流计数也不会突然清零。
type MemoryConfig struct {
	// Persist 是否落盘，默认 true（仅 driver=memory 生效）。
	Persist *bool `yaml:"persist"`
	// Path 是快照文件路径，默认 ./data/cache.snapshot；目录不存在会自动创建。
	Path string `yaml:"path"`
	// SaveInterval 是定时落盘间隔（秒），默认 30。
	// 每次写操作只置脏标记，真正的磁盘 IO 由这个间隔合并。
	SaveInterval int `yaml:"save_interval"`
}

// JWT 是令牌签发参数。
type JWT struct {
	Secret string `yaml:"secret"`
	Expire int    `yaml:"expire"` // 小时
}

// Log 是日志配置。
type Log struct {
	Level  string `yaml:"level"`  // debug | info | warn | error
	Format string `yaml:"format"` // text | json
}

// Load 读取配置文件并应用默认值与环境变量覆盖。
//
// 顺序是 godotenv 先把 .env 灌进进程环境，再由 viper 读配置文件、最后应用环境变量：
// .env 里的值会覆盖配置文件，而进程里已有的环境变量（容器编排注入的）又高于 .env。
//
// .env 的查找锚定配置文件所在目录，而不是进程工作目录：工作目录随调用方漂移
// （go run 从端根起、task 从 workspace 根起、容器里另有编排），相对读会碰上
// 「谁的目录里有 .env 就读谁的」这种环境泄漏——task 下跑测试曾因此把仓库根的
// 本地 .env 读进了默认值断言。
func Load(path string) (*Config, error) {
	if err := loadDotEnv(filepath.Join(filepath.Dir(path), ".env")); err != nil {
		return nil, err
	}

	v := viper.New()
	v.SetConfigFile(path)
	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("读取配置文件 %s: %w", path, err)
	}

	// 环境变量逐个显式 Set 进 viper（见 applyEnv），返回真正生效的变量名，
	// 报错时能点名线索。
	applied, err := applyEnv(v)
	if err != nil {
		return nil, err
	}

	var cfg Config
	if err := v.Unmarshal(&cfg, func(dc *mapstructure.DecoderConfig) {
		dc.TagName = "yaml"
		// 环境变量一律是字符串，int/bool/指针都要靠弱类型转换落地。
		dc.WeaklyTypedInput = true
		// 列表要单独处理：弱类型转换会把 "a,b" 整体塞成一个元素。
		dc.DecodeHook = stringToSlice
	}); err != nil {
		return nil, fmt.Errorf("解码配置失败（本次应用的环境变量：%s）: %w",
			strings.Join(applied, " "), err)
	}

	cfg.applyDefaults()

	// 环境可能在 APP_ENV 里被改写，安全默认值要等两轮覆盖都结束再定。
	cfg.Database.prod = cfg.IsProd()

	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// loadDotEnv 读工作目录下的 .env；文件不存在不算错误（生产用编排注入的环境变量），
// 其余读取错误要报出来——语法写错却静默忽略的结果是「配置全靠 yaml，.env 白写了」。
//
// godotenv 只补空缺、不覆盖已有变量：进程里注入的环境变量优先级始终更高。
func loadDotEnv(path string) error {
	err := godotenv.Load(path)
	if err == nil || os.IsNotExist(err) {
		return nil
	}
	return fmt.Errorf("读取 %s: %w", path, err)
}

func (c *Config) applyDefaults() {
	if c.App.Name == "" {
		c.App.Name = "app"
	}
	if c.App.Env == "" {
		c.App.Env = "dev"
	}
	// 归一化后再判断：写成 "Prod" / " prod" 会绕过全部生产校验（fail-open），
	// 而那种写法在环境变量里太容易出现了。
	c.App.Env = strings.ToLower(strings.TrimSpace(c.App.Env))
	if c.HTTP.Addr == "" {
		c.HTTP.Addr = ":8080"
	}
	if c.HTTP.Mode == "" {
		c.HTTP.Mode = "debug"
	}
	if c.HTTP.ShutdownTimeout == 0 {
		c.HTTP.ShutdownTimeout = 10
	}
	if c.HTTP.IdempotencyTTL == 0 {
		c.HTTP.IdempotencyTTL = 24
	}
	c.HTTP.CORSOrigins = normalizeList(c.HTTP.CORSOrigins)

	if c.Database.Driver == "" {
		c.Database.Driver = DriverSQLite
	}
	if c.Database.Port == 0 {
		c.Database.Port = defaultPorts[c.Database.Driver]
	}
	if c.Database.MaxOpen == 0 {
		c.Database.MaxOpen = 50
	}
	if c.Database.MaxIdle == 0 {
		c.Database.MaxIdle = 10
	}
	if c.Database.MaxLifetime == 0 {
		c.Database.MaxLifetime = 3600
	}
	if c.Database.LogLevel == "" {
		c.Database.LogLevel = "warn"
	}

	if c.Cache.Driver == "" {
		c.Cache.Driver = CacheMemory
	}
	if c.Cache.Prefix == "" {
		c.Cache.Prefix = c.App.Name + ":"
	}
	if c.Cache.Redis.DialTimeout == 0 {
		c.Cache.Redis.DialTimeout = 2
	}
	if c.Cache.Memory.Persist == nil {
		c.Cache.Memory.Persist = boolPtr(true)
	}
	if c.Cache.Memory.Path == "" {
		c.Cache.Memory.Path = "data/cache.snapshot"
	}
	if c.Cache.Memory.SaveInterval == 0 {
		c.Cache.Memory.SaveInterval = 30
	}

	if c.JWT.Expire == 0 {
		c.JWT.Expire = 24
	}
	if c.Log.Level == "" {
		c.Log.Level = "info"
	}
	if c.Log.Format == "" {
		c.Log.Format = "text"
	}

	if c.Plugin.Dir == "" {
		c.Plugin.Dir = "plugins"
	}
	c.Plugin.Enabled = normalizeList(c.Plugin.Enabled)

	if c.File.StorageDir == "" {
		c.File.StorageDir = "data/files"
	}

	if c.Mail.SyncInterval == 0 {
		c.Mail.SyncInterval = 300
	}
	if c.Mail.IMAP.Port == 0 {
		c.Mail.IMAP.Port = 993
	}
	if c.Mail.IMAP.Mailbox == "" {
		c.Mail.IMAP.Mailbox = "INBOX"
	}
	if c.Mail.SMTP.Port == 0 {
		c.Mail.SMTP.Port = 587
	}
}

// applyEnv 把环境变量写进 viper，返回本次真正生效的变量名（用于报错时给线索）。
//
// 变量名不是手写的清单，而是从结构体推导：加一个字段就自动多一个环境变量，
// 不会出现「配置文件加了键、环境变量忘了加」这种只有部署时才发现的不一致。
//
// 用显式 Set 而不是 viper.AutomaticEnv：后者只对「配置文件里已有的键」生效，
// 换成 sqlite 模板（没有 database.host）时 .env 里的 DATABASE_HOST 会被静默丢弃；
// 显式写入对任意键都成立，还能在解码失败时点名是哪些变量参与过覆盖。
//
// 空字符串当作「没有设置」：容器编排里 `VAR=${VAR}` 展开成空串很常见，那种情况
// 应当保持配置文件的值，而不是把生产密钥清成空。
//
// map 类型的键（database.params）不提供环境变量出口：它按驱动解释，硬塞一个字符串
// 会拼出非法连接串，需要改这类参数的场景请直接改配置文件的 params 段。
func applyEnv(v *viper.Viper) ([]string, error) {
	keys := envKeys()
	sort.Strings(keys)

	seen := make(map[string]string, len(keys))
	applied := make([]string, 0, len(keys))

	for _, key := range keys {
		// app.name 决定变量命名空间……它自己就别走环境变量了：改了名字，已部署
		// 环境里按旧名注入的变量全部失效，等于一次静默的配置漂移。重命名请直接改配置文件。
		if key == "app.name" {
			continue
		}

		name := envName(key)
		if prev, dup := seen[name]; dup {
			return nil, fmt.Errorf("配置项 %s 与 %s 推导出同一个环境变量名 %s，请改名",
				prev, key, name)
		}
		seen[name] = key

		val, ok := os.LookupEnv(name)
		if !ok || val == "" {
			continue
		}
		if key == "jwt.expire" {
			hours, err := expireHours(name, val)
			if err != nil {
				return nil, err
			}
			val = hours
		}
		v.Set(key, val)
		applied = append(applied, name)
	}
	return applied, nil
}

// expireHours 归一化 jwt.expire 的取值：配置文件里写小时数（24），环境变量里更自然
// 的写法是时长（"24h"），两种都接受。只对这一个键生效，避免「PORT=90s 被静默换算
// 成 90 小时」这类跨字段的隐式转换；带单位的必须能整除为整小时，90m 这种取值报错。
func expireHours(name, val string) (string, error) {
	if _, err := strconv.Atoi(val); err == nil {
		return val, nil
	}
	d, err := time.ParseDuration(val)
	if err != nil || d <= 0 {
		return "", fmt.Errorf("%s 取值 %q 不是合法的小时数或时长", name, val)
	}
	hours := d.Hours()
	if hours != float64(int64(hours)) {
		return "", fmt.Errorf("%s 取值 %q 必须是正的整小时数", name, val)
	}
	return strconv.Itoa(int(hours)), nil
}

// envKeys 用反射遍历配置结构体的 yaml tag，列出每个叶子字段的配置路径。
//
// 只认 yaml tag：它是配置文件里真实存在的键，也是文档表格里那一列。
// 未导出字段（database.prod 这类由程序填入的状态）跳过。
func envKeys() []string {
	var out []string

	var walk func(t reflect.Type, path string)
	walk = func(t reflect.Type, path string) {
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			if !f.IsExported() {
				continue
			}
			tag, ok := f.Tag.Lookup("yaml")
			if !ok || tag == "" || tag == "-" {
				continue
			}

			key := tag
			if path != "" {
				key = path + "." + tag
			}

			typ := f.Type
			if typ.Kind() == reflect.Ptr {
				typ = typ.Elem()
			}
			switch typ.Kind() {
			case reflect.Struct:
				walk(typ, key)
			case reflect.Map:
				// 见 applyEnv 的说明：map 不做环境变量覆盖。
			default:
				out = append(out, key)
			}
		}
	}
	walk(reflect.TypeOf(Config{}), "")

	return out
}

// envName 把配置路径翻成环境变量名：层级与键名统一用下划线、全大写，无前缀。
//
//	app.env                    -> APP_ENV（app 段自然带出 APP_ 前缀）
//	http.addr                  -> HTTP_ADDR
//	database.dsn               -> DATABASE_DSN
//	cache.memory.save_interval -> CACHE_MEMORY_SAVE_INTERVAL
//
// 名字是从路径「生成」的，不再反向解析回来，所以键名里的下划线（save_interval）
// 不会被误当成层级分隔。
func envName(key string) string {
	return strings.ToUpper(strings.ReplaceAll(key, ".", "_"))
}

// stringToSlice 让 `HTTP_CORS_ORIGINS=https://a,https://b` 覆盖成两项。
//
// 弱类型转换只会把整串塞进一个元素（于是跨域全部失效且不报错），必须显式按逗号拆，
// 并顺手去掉首尾空格与空项——环境变量里带空格是最常见的手滑。
func stringToSlice(from, to reflect.Type, data any) (any, error) {
	if from.Kind() != reflect.String || to.Kind() != reflect.Slice {
		return data, nil
	}
	raw, ok := data.(string)
	if !ok {
		return data, nil
	}

	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out, nil
}

// Validate 校验启动必需项，把配置问题暴露在启动阶段而不是首次请求。
func (c *Config) Validate() error {
	if err := c.Database.Validate(); err != nil {
		return err
	}
	if err := c.Cache.Validate(); err != nil {
		return err
	}

	if c.JWT.Secret == "" {
		return fmt.Errorf("jwt.secret 不能为空")
	}
	if c.JWT.Expire <= 0 {
		return fmt.Errorf("jwt.expire 必须大于 0（单位小时）")
	}
	if c.HTTP.ShutdownTimeout <= 0 {
		return fmt.Errorf("http.shutdown_timeout 必须大于 0（单位秒）")
	}
	// 负数是笔误、0 是「用默认值」。放过去会在别处炸：负数交给 time.NewTicker
	// 是 panic，而报错信息里根本看不出是哪个配置项引起的。
	if c.Database.MaxLifetime < 0 {
		return fmt.Errorf("database.max_lifetime 不能为负（0 表示取默认值）")
	}
	if c.Cache.Memory.SaveInterval < 0 {
		return fmt.Errorf("cache.memory.save_interval 不能为负（0 表示取默认值）")
	}
	if c.Cache.Redis.DialTimeout < 0 {
		return fmt.Errorf("cache.redis.dial_timeout 不能为负（0 表示取默认值）")
	}
	if c.Mail.SyncInterval < 0 {
		return fmt.Errorf("mail.sync_interval 不能为负（0 表示取默认值）")
	}
	if c.Mail.IMAP.Port < 0 || c.Mail.SMTP.Port < 0 {
		return fmt.Errorf("mail.imap.port / mail.smtp.port 不能为负")
	}

	// 只认两个值：未知取值意味着下面所有生产校验都不会执行，
	// 而「env 写错了所以生产校验没生效」是最不该靠运气的事。
	switch c.App.Env {
	case "dev", "prod":
	default:
		return fmt.Errorf("app.env 只支持 dev / prod，实际 %q", c.App.Env)
	}

	if c.IsProd() {
		if len(c.JWT.Secret) < 32 {
			return fmt.Errorf("生产环境 jwt.secret 至少 32 位")
		}
		if c.Cache.FallbackToMemory {
			return fmt.Errorf("生产环境必须关闭 cache.fallback_to_memory：" +
				"静默退回进程内缓存会让多实例之间的会话与计数立刻不一致")
		}
		// 空名单在 CORS 中间件里的语义是「允许任意来源」——那是开发环境的顺手，
		// 不该成为生产的默认值。这里直接拒绝启动，而不是等某天发现任何站点都能读响应。
		if len(c.HTTP.CORSOrigins) == 0 {
			return fmt.Errorf("生产环境必须显式配置 http.cors_origins：" +
				"空列表会退化成允许任意来源")
		}
		// 生产不允许「连库时不加密」这种事悄悄发生：本地容器默认 disable 是合理的，
		// 但到了生产必须有人显式做这个决定，而不是继承开发环境的兜底。
		if c.Database.Driver == DriverPostgres && c.Database.DSN == "" {
			if _, ok := c.Database.Params["sslmode"]; !ok {
				return fmt.Errorf("生产环境必须显式配置 database.params.sslmode（如 require）")
			}
		}
	}
	return nil
}

// Validate 校验数据库配置是否足以建立连接。
func (d Database) Validate() error {
	switch d.Driver {
	case DriverSQLite:
		// sqlite 允许 dsn 与 name 都为空，此时走默认文件路径。
	case DriverPostgres, DriverMySQL:
		if d.DSN != "" {
			// 排除最常见的串档事故：sqlite 模板里的 file: 连接串配上了 mysql/pg 驱动，
			// 驱动会把 "file:./data" 当主机名去解析，报错信息完全对不上号。启动期点名。
			if strings.HasPrefix(d.DSN, "file:") {
				return fmt.Errorf("database.driver=%s 时 dsn 不能是 sqlite 连接串（file:...）："+
					"请清掉 dsn 改配 host/user/name，或把驱动换回 sqlite", d.Driver)
			}
			return nil
		}
		if d.Host == "" || d.Name == "" || d.User == "" {
			return fmt.Errorf("database.driver=%s 时需要 dsn，或同时配置 host / name / user", d.Driver)
		}
	default:
		return fmt.Errorf("不支持的 database.driver: %s（可选 %s / %s / %s）",
			d.Driver, DriverPostgres, DriverMySQL, DriverSQLite)
	}
	return nil
}

// Validate 校验缓存配置。
func (c Cache) Validate() error {
	switch c.Driver {
	case CacheMemory:
		if c.Memory.Persist != nil && *c.Memory.Persist && c.Memory.Path == "" {
			return fmt.Errorf("cache.driver=memory 且开启持久化时必须配置 cache.memory.path")
		}
	case CacheRedis:
		if c.Redis.Addr == "" {
			return fmt.Errorf("cache.driver=redis 时必须配置 cache.redis.addr")
		}
	default:
		return fmt.Errorf("不支持的 cache.driver: %s（可选 %s / %s）", c.Driver, CacheRedis, CacheMemory)
	}
	return nil
}

// ResolvedDSN 返回实际使用的连接串。
// 显式配置了 dsn 就用它；否则按驱动把拆分字段拼成该驱动认可的格式。
func (d Database) ResolvedDSN() string {
	if d.DSN != "" {
		return d.DSN
	}

	switch d.Driver {
	case DriverPostgres:
		kv := map[string]string{
			"host":   d.Host,
			"port":   strconv.Itoa(d.Port),
			"user":   d.User,
			"dbname": d.Name,
		}
		if d.Password != "" {
			kv["password"] = d.Password
		}
		// 只在非生产环境兜底成 disable：本地容器没有证书，不这样连不上。
		// 生产必须由配置显式声明（Validate 会强制），不在这里替人做「悄悄不加密」的决定。
		if _, ok := d.Params["sslmode"]; !ok && !d.prod {
			kv["sslmode"] = "disable"
		}
		for k, v := range d.Params {
			kv[k] = v
		}
		return postgresDSN(kv)

	case DriverMySQL:
		query := url.Values{}
		query.Set("charset", "utf8mb4")
		query.Set("parseTime", "True")
		query.Set("loc", "Local")
		// 让 UPDATE 返回「命中的行数」而不是「真正改动的行数」：
		// 仓储的乐观锁与 404 判断都建立在 RowsAffected 上，而 MySQL 默认语义
		// 是后者——值没变时返回 0，同一条 SQL 在 SQLite/Postgres 上是 200。
		query.Set("clientFoundRows", "true")
		for k, v := range d.Params {
			query.Set(k, v)
		}
		return fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?%s",
			d.User, d.Password, d.Host, d.Port, d.Name, query.Encode())

	default:
		// sqlite：dsn 已在上方返回；走到这里说明只想给个文件名。
		name := d.Name
		if name == "" {
			name = "data/app.db"
		}
		// WAL 让读不阻塞写，busy_timeout 让并发写等锁而不是直接报错。
		return fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)", name)
	}
}

// postgresDSN 拼 key=value 形式的连接串，含空格或引号的值需要加单引号。
func postgresDSN(kv map[string]string) string {
	keys := make([]string, 0, len(kv))
	for k := range kv {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		v := kv[k]
		if v == "" || strings.ContainsAny(v, " '\\") {
			v = "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(v) + "'"
		}
		parts = append(parts, k+"="+v)
	}
	return strings.Join(parts, " ")
}

// IsProd 判断是否生产环境。
func (c *Config) IsProd() bool { return c.App.Env == "prod" }

// ShutdownDuration 返回优雅退出的等待时长。
func (c *Config) ShutdownDuration() time.Duration {
	return time.Duration(c.HTTP.ShutdownTimeout) * time.Second
}

// ExpireDuration 返回令牌有效期。
func (j JWT) ExpireDuration() time.Duration {
	return time.Duration(j.Expire) * time.Hour
}

// PersistEnabled 判断内存缓存是否落盘。
func (m MemoryConfig) PersistEnabled() bool {
	return m.Persist != nil && *m.Persist && m.Path != ""
}

func boolPtr(b bool) *bool { return &b }

// normalizeList 去掉空项与首尾空格。
//
// 跨域白名单是精确匹配：HTTP_CORS_ORIGINS="https://a, https://b" 按逗号拆出来
// 的第二项带着前导空格，永远命不中，表现为「浏览器里就是 CORS 报错，配置看着没错」。
func normalizeList(in []string) []string {
	out := make([]string, 0, len(in))
	for _, v := range in {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}
