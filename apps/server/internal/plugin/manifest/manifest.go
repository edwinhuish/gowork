// Package manifest 负责 plugin.json 的解析与校验。
//
// 设计正本是 apps/server/docs/plugins.md：manifest 词汇里不出现引擎名，
// 「有没有代码」只由 entry 决定，runtime 只有两个取值（default / nodejs）。
// 下列写法一律拒绝加载，不猜意图（文档第 4 节）。
package manifest

import (
	"encoding/json"
	"fmt"
	neturl "net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// runtime 取值。default 是默认值，nodejs 是显式豁免。
const (
	RuntimeDefault = "default"
	RuntimeNodeJS  = "nodejs"
)

// 拒绝的 runtime 写法：引擎名与被废弃的词都不是 manifest 词汇。
var forbiddenRuntimes = map[string]bool{
	"goja": true, "quickjs": true, "quickjs-go": true,
	"none": true, "embedded": true, "inproc": true, "sandbox": true,
}

var (
	nameRe    = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z][a-z0-9]*)*$`)
	verRe     = regexp.MustCompile(`^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$`)
	actionRe  = regexp.MustCompile(`^[a-z][a-z0-9]*(\.[a-z][a-z0-9]*)+$`)
	segmentRe = regexp.MustCompile(`^([a-z0-9][a-z0-9._-]*|\{[a-z][a-z0-9_]*\})$`)
)

// ProxyDynamic 是 httpProxy 的保留取值：插件自起 HTTP 服务并在启动超时内经
// __plugin 的地址通知已由 SDK 导出的 notifyHTTPProxy(url) 承担；只接受 runtime: nodejs。
const ProxyDynamic = "dynamic"

// Manifest 是 plugin.json 的形状。
type Manifest struct {
	Name           string   `json:"name"`
	Version        string   `json:"version"`
	Runtime        string   `json:"runtime"`
	Entry          string   `json:"entry"`
	Permissions    []string `json:"permissions"`
	MinHostVersion string   `json:"minHostVersion"`
	// HTTPProxy 不为空时插件进入 http proxy 模式：宿主把 /x/<name>/* 全部反代到
	// 插件自起的服务，跳过 public/ 裁决。只接受 `dynamic`：插件自起 HTTP 服务并
	// 在启动超时内经 SDK 的 notifyHTTPProxy(url) 动态通知地址（只接受
	// runtime: nodejs）；其他任何值拒绝加载（静态 URL 模式已废除）。
	HTTPProxy string `json:"httpProxy"`

	// PublicDir 记录包内 public/ 目录（相对插件根）；加载时按目录是否存在填入。
	PublicDir string `json:"-"`
	// HasCode 报告是否有执行体（entry 非空）。
	HasCode bool `json:"-"`
}

// raw 是解码时的宽松形状，用于区分「字段缺失」与「字段非法」。
// Actions / Routes 已废除（routes 原用于静态插件映射宿主动作，SDK 模型下由
// coded 插件经 onRequest + __plugin.call 替代）：两者均保留在 rawManifest 里，
// 只为在 validate 阶段检测「字段出现即拒绝」。
type rawManifest struct {
	Name        *string  `json:"name"`
	Version     *string  `json:"version"`
	Runtime     *string  `json:"runtime"`
	Entry       *string  `json:"entry"`
	Actions     []string `json:"actions"`
	Routes      []Route  `json:"routes"`
	Requires    []string `json:"requires"` // 已废除，出现即拒绝
	Permissions []string `json:"permissions"`
	HTTPProxy   *string  `json:"httpProxy"`
}

// rawManifest 里保留 Requires 只为在 validate 里检测该已废除字段出现即拒绝。

// Route 仅供 rawManifest 检测已废除字段；不再有合法形状。
type Route struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	Action string `json:"action"`
}

// Load 从插件根目录读取并校验 plugin.json。
//
// publicDir 探测也在这里做：它决定「无 entry 却无出口」这条拒绝规则是否成立。
func Load(root string) (*Manifest, error) {
	data, err := os.ReadFile(filepath.Join(root, "plugin.json"))
	if err != nil {
		return nil, fmt.Errorf("读取 plugin.json: %w", err)
	}
	return Parse(data, root)
}

// Parse 解析并校验 manifest 内容；root 用于探测 public/ 与 entry 存在性。
func Parse(data []byte, root string) (*Manifest, error) {
	var raw rawManifest
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("plugin.json 不是合法 JSON: %w", err)
	}

	m := &Manifest{
		Runtime:   RuntimeDefault,
		PublicDir: "",
	}
	if raw.Name == nil || *raw.Name == "" {
		return nil, fmt.Errorf("plugin.json 缺少 name")
	}
	m.Name = *raw.Name
	if raw.Version == nil || *raw.Version == "" {
		return nil, fmt.Errorf("plugin %s 缺少 version", m.Name)
	}
	m.Version = *raw.Version
	if raw.Runtime != nil && *raw.Runtime != "" {
		m.Runtime = *raw.Runtime
	}
	if raw.Entry != nil {
		m.Entry = *raw.Entry
	}
	if raw.Actions != nil {
		return nil, fmt.Errorf("plugin %s: manifest contains deprecated field actions (coded plugins serve onRequest; static plugins map routes to host actions)", m.Name)
	}
	if raw.Routes != nil {
		return nil, fmt.Errorf("plugin %s: manifest contains deprecated field routes (coded plugins serve onRequest and call host actions via __plugin.call)", m.Name)
	}
	if raw.Requires != nil {
		return nil, fmt.Errorf("plugin %s: manifest contains deprecated field requires (merge into permissions, e.g. \"action:call:<action>\")", m.Name)
	}
	m.Permissions = raw.Permissions
	if raw.HTTPProxy != nil {
		m.HTTPProxy = *raw.HTTPProxy
	}

	if err := m.validate(root); err != nil {
		return nil, err
	}
	return m, nil
}

// ValidProxyURL 报告 u 是否是 http proxy 模式接受的目标地址：
// 非空、可解析、scheme 是 http 或 https。空串不算（= 非 proxy 模式）。
func ValidProxyURL(u string) bool {
	if u == "" {
		return false
	}
	pu, err := neturl.Parse(u)
	if err != nil || pu == nil || (pu.Scheme != "http" && pu.Scheme != "https") || pu.Host == "" {
		return false
	}
	return true
}

// validate 落实 plugins.md 第 4 节的全部拒绝规则。
func (m *Manifest) validate(root string) error {
	if !nameRe.MatchString(m.Name) || len(m.Name) > 64 {
		return fmt.Errorf("插件名 %q 不是合法的 kebab-case（且不超过 64 字符）", m.Name)
	}
	if !verRe.MatchString(m.Version) {
		return fmt.Errorf("插件 %s 的 version %q 不是合法 semver", m.Name, m.Version)
	}
	switch m.Runtime {
	case RuntimeDefault, RuntimeNodeJS:
	default:
		if forbiddenRuntimes[m.Runtime] {
			return fmt.Errorf("插件 %s 的 runtime %q 不是 manifest 词汇（只接受 default / nodejs）", m.Name, m.Runtime)
		}
		return fmt.Errorf("插件 %s 的 runtime %q 只接受 default / nodejs", m.Name, m.Runtime)
	}

	m.HasCode = m.Entry != ""
	if m.HasCode {
		clean := filepath.Clean(m.Entry)
		if filepath.IsAbs(m.Entry) || strings.HasPrefix(clean, "..") || clean == ".." {
			return fmt.Errorf("插件 %s 的 entry %q 逃出包根", m.Name, m.Entry)
		}
		if _, err := os.Stat(filepath.Join(root, clean)); err != nil {
			return fmt.Errorf("插件 %s 的 entry %q 在包内不存在", m.Name, m.Entry)
		}
	}

	// public/ 探测：目录存在即记录，供 static 路由与校验使用。
	if st, err := os.Stat(filepath.Join(root, "public")); err == nil && st.IsDir() {
		m.PublicDir = "public"
	}

	if !m.HasCode && m.PublicDir == "" && m.HTTPProxy == "" {
		return fmt.Errorf("插件 %s 没有 entry、public/ 或 httpProxy：没有任何可用出口", m.Name)
	}
	if m.Runtime == RuntimeNodeJS && !m.HasCode {
		return fmt.Errorf("插件 %s 声明 runtime: nodejs 却没有 entry", m.Name)
	}
	if m.HTTPProxy != "" {
		if m.HTTPProxy == ProxyDynamic {
			// dynamic：插件自起 HTTP 服务并动态通知地址，只有 nodejs 能自起服务。
			if m.Runtime != RuntimeNodeJS {
				return fmt.Errorf("插件 %s 声明 httpProxy: dynamic 却不是 runtime: nodejs：内嵌引擎不能自起 HTTP 服务", m.Name)
			}
		} else {
			// nodejs 只允许 dynamic；静态 URL 模式由外部进程承载服务，
			// 插件 entry 永不执行，default+entry 也不允许反代。
			if m.Runtime == RuntimeNodeJS {
				return fmt.Errorf("插件 %s 是 runtime: nodejs，httpProxy 只接受 dynamic（静态 URL 模式不拉起子进程）", m.Name)
			}
			if m.HasCode {
				return fmt.Errorf("插件 %s 有 entry 却声明 httpProxy %q：反代模式下插件代码不参与请求处理，entry 永不执行", m.Name, m.HTTPProxy)
			}
			if !ValidProxyURL(m.HTTPProxy) {
				return fmt.Errorf("插件 %s 的 httpProxy %q 不是合法的 http/https URL 或 dynamic", m.Name, m.HTTPProxy)
			}
		}
	}

	for _, p := range m.Permissions {
		if strings.TrimSpace(p) == "" {
			return fmt.Errorf("插件 %s 含空权限串", m.Name)
		}
	}
	return nil
}
