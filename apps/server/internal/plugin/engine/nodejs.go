package engine

// goja_nodejs 接入的接线层：Node 基础能力的装配正本在 internal/plugin/nodemod
// （engine 与 manifest 求值共用同一份，保证装载期与运行期能力面一致），这里只把
// engine.RuntimeOptions 适配过去。白名单、console printer、全局 Buffer 的语义
// 见 nodemod 包注释与 plugins.md 8.1 节。

import (
	"github.com/dop251/goja"

	"example.com/app/internal/plugin/nodemod"
)

// enableNodeJS 对一个 goja Runtime 启用 Node 基础能力：require 白名单模块
// （buffer/util/url/events/assert/console，支持 node: 前缀别名）、全局 Buffer、
// 全局 console 覆盖为 goja_nodejs 完整实现（printer 桥接宿主 slog，带
// [plugin:<name>] 前缀——覆盖 injectCtx 先注入的简化 console）。
// registry 按 Runtime 独立构建，多插件并发装载不串号。
func enableNodeJS(rt *goja.Runtime, opts RuntimeOptions) {
	nodemod.Enable(rt, nodemod.Options{Name: opts.Name, Log: opts.Log})
}
