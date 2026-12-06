// Package bridge 是插件与宿主的调用协议：动作注册表、ctx.call 桥接、按 runtime 分派。
//
// 规则（plugins.md 第 6 节）：
//   - payload 与结果只能是 JSON 可序列化的值，过桥一律 JSON 字符串，宿主侧限 1MB；
//   - 未知动作返回 unknown action: <name>（部署配置错误，映射 500）；
//   - 只有 requires 声明过且权限允许的动作可被调用，越权 403 并记 warn；
//   - 内嵌引擎的 Promise 需要宿主泵：resolve 后必须再进一次执行才 drain 微任务；
//   - 动作在同一执行体内串行：一个执行体一把锁。
//
// 动作注册表由 bootstrap 构建，运行期只读。plugin 包不 import service：
// 动作体由外部以 ActionFunc 注入。
package bridge

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"example.com/app/internal/plugin/sandbox"
)

// ActionFunc 是宿主登记的一个动作：payload 是 JSON，返回 JSON 结果。
type ActionFunc func(ctx context.Context, payload json.RawMessage) (json.RawMessage, error)

// Registry 是只读动作注册表（bootstrap 构建，加载后不再改）。
type Registry struct {
	mu      sync.RWMutex
	actions map[string]ActionFunc
}

// New 构造空注册表。
func New() *Registry { return &Registry{actions: map[string]ActionFunc{}} }

// Register 登记一个动作；同名重复直接 panic（装配期错误要早暴露）。
func (r *Registry) Register(name string, fn ActionFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, dup := r.actions[name]; dup {
		panic(fmt.Sprintf("bridge: 动作 %q 重复注册", name))
	}
	r.actions[name] = fn
}

// Lookup 查一个动作。
func (r *Registry) Lookup(name string) (ActionFunc, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	fn, ok := r.actions[name]
	return fn, ok
}

// Caller 是插件侧的动作调用入口：校验权限与 requires，再派发到注册表。
type Caller struct {
	reg   *Registry
	log   *slog.Logger
	mu    sync.Mutex // 同一执行体串行（这里以宿主侧派发锁实现）
	callT time.Duration
}

// NewCaller 构造派发器。
func NewCaller(reg *Registry, log *slog.Logger, callTimeout time.Duration) *Caller {
	if callTimeout <= 0 {
		callTimeout = 5 * time.Second // 文档：动作默认 5s
	}
	if log == nil {
		log = slog.Default()
	}
	return &Caller{reg: reg, log: log, callT: callTimeout}
}

// Call 执行一次动作调用（插件代码经 ctx.call 到这里）。
//
// payload / 结果都是 JSON 字符串；超限、越权、未知动作、超时的错误文案写进
// 返回的 error，插件侧拿到的就是这段前缀。
func (c *Caller) Call(ctx context.Context, perms, requires []string, action string, payload json.RawMessage) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if len(payload) > sandbox.MaxPayload {
		return nil, fmt.Errorf("payload 超过 %d 字节上限", sandbox.MaxPayload)
	}
	if _, ok := c.reg.Lookup(action); !ok {
		return nil, fmt.Errorf("unknown action: %s", action)
	}
	if !sandbox.AllowsCall(perms, action) {
		c.log.Warn("插件动作越权", "action", action)
		return nil, fmt.Errorf("forbidden action: %s", action)
	}
	if !contains(requires, action) {
		c.log.Warn("插件动作未在 requires 声明", "action", action)
		return nil, fmt.Errorf("forbidden action: %s (not in requires)", action)
	}

	tctx, cancel := context.WithTimeout(ctx, c.callT)
	defer cancel()
	fn, _ := c.reg.Lookup(action)
	out, err := fn(tctx, payload)
	if err != nil {
		return nil, err
	}
	if len(out) > sandbox.MaxPayload {
		return nil, fmt.Errorf("结果超过 %d 字节上限", sandbox.MaxPayload)
	}
	return out, nil
}

// LookupHostAction 查宿主登记的动作（不经插件侧 requires 校验，供静态插件
// 直调宿主动作）。调用方自行做权限判定。
func (c *Caller) LookupHostAction(name string) (ActionFunc, bool) {
	return c.reg.Lookup(name)
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

// Runtime 与 Invoke 已下沉到 engine 包（engine.InitRuntime / Runtime.Invoke）：
// goja 的 VM、ctx 注入与 Promise 泵都离不开具体引擎类型，留在 engine 才能守住
// 「goja 类型不出 engine 包」的边界。本包只保留动作注册表与派发守门。

// Bridge 实现了 engine.RuntimeOptions 的 Call 回调形态：把插件侧的
// (action, payloadJSON) 字符串桥接回宿主的注册表，并带上权限与 requires。
type Bridge struct {
	Caller *Caller
	Perms  []string
	Reqs   []string
}

// Call 是 engine.RuntimeOptions.Call 的适配器：字符串进出。
func (b *Bridge) Call(action, payloadJSON string) (string, error) {
	out, err := b.Caller.Call(context.Background(), b.Perms, b.Reqs, action, json.RawMessage(payloadJSON))
	if err != nil {
		return "", err
	}
	return string(out), nil
}
