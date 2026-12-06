// Package registry 维护插件生命周期状态与并发安全的安装/启用/禁用操作。
//
// 状态机见 plugins.md 第 5 节：installed → verified → built → loaded →
// initialized → ready，失败分支 degraded / stopped / quarantined。
// 读写全部加锁（scheduler 修过一轮竞态，这里从第一版就锁）。
package registry

import (
	"sort"
	"sync"
)

// State 是插件生命周期状态。
type State string

const (
	StateInstalled   State = "installed"
	StateVerified    State = "verified"
	StateBuildFailed State = "build_failed"
	StateReady       State = "ready"
	StateDegraded    State = "degraded"
	StateDisabled    State = "disabled"
	StateQuarantined State = "quarantined"
)

// Plugin 是 registry 里的一条记录。
type Plugin struct {
	Name        string
	Version     string
	Runtime     string
	HasCode     bool
	Engine      string // 仅 default 且有 entry 时有值
	State       State
	Dir         string // 插件包目录
	ZipSHA256   string
	EntrySHA256 string
	PublicDir   string
	Actions     []string
	Requires    []string
	Permissions []string
	Routes      []RouteSpec
	// HTTPProxy 为 manifest httpProxy 的静态值（URL 或 dynamic）；运行期实际反代
	// 目标由 host 维护（dynamic 时等插件通知，URL 时即为该地址）。
	HTTPProxy string
}

// RouteSpec 是从 manifest 带过来的一条路由声明。
type RouteSpec struct {
	Method string
	Path   string
	Action string
}

// Registry 是线程安全的插件集合。
type Registry struct {
	mu      sync.RWMutex
	plugins map[string]*Plugin
}

// New 构造空 registry。
func New() *Registry {
	return &Registry{plugins: map[string]*Plugin{}}
}

// Get 取一条记录的副本；不存在返回 nil。
func (r *Registry) Get(name string) Plugin {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.plugins[name]
	if !ok {
		return Plugin{}
	}
	return *p
}

// Has 报告插件是否已登记。
func (r *Registry) Has(name string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.plugins[name]
	return ok
}

// Upsert 写入或替换记录。
func (r *Registry) Upsert(p Plugin) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.plugins[p.Name] = &p
}

// Remove 删除记录，返回是否真的删了。
func (r *Registry) Remove(name string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.plugins[name]; !ok {
		return false
	}
	delete(r.plugins, name)
	return true
}

// SetState 更新状态；插件不存在返回 false。
func (r *Registry) SetState(name string, st State) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.plugins[name]
	if !ok {
		return false
	}
	p.State = st
	return true
}

// List 返回按名称排序的全部记录副本。
func (r *Registry) List() []Plugin {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Plugin, 0, len(r.plugins))
	for _, p := range r.plugins {
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
