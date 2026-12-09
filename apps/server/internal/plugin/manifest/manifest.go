// Package manifest 负责插件 manifest 的提取与校验。
//
// 设计正本是 apps/server/docs/plugins.md：manifest 的事实源是插件 entry
// （index.{ts,js,cjs,mjs}）的 definePlugin 定义，经 Eval 求值提取——不存在
// plugin.json。「有没有代码」只由 entry 决定（entry 对所有插件必填），
// runtime 只有两个取值（default / nodejs）。下列写法一律拒绝加载，不猜意图
// （文档第 4 节）。
package manifest

import (
	"encoding/json"
	"fmt"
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
	nameRe = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z][a-z0-9]*)*$`)
	verRe  = regexp.MustCompile(`^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$`)
)

// Manifest 是宿主视角的插件元数据（由 Eval 从 definePlugin 定义提取）。
type Manifest struct {
	Name           string   `json:"name"`
	Version        string   `json:"version"`
	Runtime        string   `json:"runtime"`
	Entry          string   `json:"entry"`
	Permissions    []string `json:"permissions"`
	MinHostVersion string   `json:"minHostVersion"`

	// PublicDir 记录包内 public/ 目录（相对插件根）；加载时按目录是否存在填入。
	PublicDir string `json:"-"`
}

// raw 是解码时的宽松形状，用于区分「字段缺失」与「字段非法」。
// Actions / Routes / Requires 已废除（routes 原用于静态插件映射宿主动作，
// ctx 模型下由 coded 插件经路由 + ctx.call 替代）：三者保留在
// rawManifest 里，只为在 validate 阶段检测「字段出现即拒绝」——防手写
// __manifest 绕过 definePlugin 携带废弃字段。
type rawManifest struct {
	Name           *string  `json:"name"`
	Version        *string  `json:"version"`
	Runtime        *string  `json:"runtime"`
	Entry          *string  `json:"entry"` // Eval 注入目录约定发现结果
	MinHostVersion *string  `json:"minHostVersion"`
	Actions        []string `json:"actions"`
	Routes         []Route  `json:"routes"`
	Requires       []string `json:"requires"` // 已废除，出现即拒绝
	Permissions    []string `json:"permissions"`
}

// Route 仅供 rawManifest 检测已废除字段；不再有合法形状。
type Route struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	Action string `json:"action"`
}

// Parse 解析并校验 manifest 内容；root 用于探测 public/ 与 entry 存在性。
// 数据来源是 Eval 求值出的 __manifest（entry 由 Eval 注入发现结果）。
func Parse(data []byte, root string) (*Manifest, error) {
	var raw rawManifest
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("manifest 不是合法 JSON: %w", err)
	}

	m := &Manifest{
		Runtime:   RuntimeDefault,
		PublicDir: "",
	}
	if raw.Name == nil || *raw.Name == "" {
		return nil, fmt.Errorf("manifest 缺少 name")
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
	if raw.MinHostVersion != nil {
		m.MinHostVersion = *raw.MinHostVersion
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

	if err := m.validate(root); err != nil {
		return nil, err
	}
	return m, nil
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

	// entry 必填：Eval 注入目录约定发现结果；手写 __manifest 也必须给出包内
	// 存在的 entry。
	if m.Entry == "" {
		return fmt.Errorf("插件 %s 缺少 entry（index.{ts,js,cjs,mjs} 对所有插件必填）", m.Name)
	}
	clean := filepath.Clean(m.Entry)
	if filepath.IsAbs(m.Entry) || strings.HasPrefix(clean, "..") || clean == ".." {
		return fmt.Errorf("插件 %s 的 entry %q 逃出包根", m.Name, m.Entry)
	}
	if _, err := os.Stat(filepath.Join(root, clean)); err != nil {
		return fmt.Errorf("插件 %s 的 entry %q 在包内不存在", m.Name, m.Entry)
	}

	// public/ 探测：目录存在即记录，供 static 路由使用。
	if st, err := os.Stat(filepath.Join(root, "public")); err == nil && st.IsDir() {
		m.PublicDir = "public"
	}

	for _, p := range m.Permissions {
		if strings.TrimSpace(p) == "" {
			return fmt.Errorf("插件 %s 含空权限串", m.Name)
		}
	}
	return nil
}
