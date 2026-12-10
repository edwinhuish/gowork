// Package nodemod 把 goja_nodejs 的 Node 基础能力装配成一个可对任意
// goja.Runtime 启用的叶子包：require 白名单（buffer/util/url/events/assert/console）
// + 全局 Buffer + 完整 console。engine（运行期）与 manifest（求值期）共用这同一份
// 装配——两个环境对插件暴露的能力面一致，插件顶层 `import { Buffer } from "buffer"`
// 这类写法在装载期求值与运行期行为相同。
//
// 白名单只收**纯计算型**模块：文件系统 / 网络 / 子进程 / OS / process 全局一律不进
// （plugins.md 8.1 节沙箱守门），插件代码引用即失败（require 报错、import 在构建期
// 被 SDK OnResolve 拦下）。计时器不在此处——它们是宿主运行期注入的全局（ctx.go），
// 与 require 白名单无关，求值环境也没有。
//
// registry 按 Runtime 独立构建（newRegistry()），console 的 printer 绑定各 Runtime
// 的插件名——不共享 registry 实例，避免并发装载时的 map 竞争与 printer 串号。
package nodemod

import (
	_ "embed"
	"fmt"
	"log/slog"
	"strings"

	"github.com/dop251/goja"
	"github.com/dop251/goja_nodejs/buffer"
	gojaconsole "github.com/dop251/goja_nodejs/console"
	gojarequire "github.com/dop251/goja_nodejs/require"
	gojaurl "github.com/dop251/goja_nodejs/url"
	goutil "github.com/dop251/goja_nodejs/util"
)

// eventsJS 是 require('events') 的源：EventEmitter 最小实现（本仓库手写，
// Node events 语义裁剪版，覆盖 on/once/off/emit/listeners 等），见 vendor/events.js
// 文件头注释。assertJS 复制自上游 goja_nodejs 仓库根的 assert.js（上游无 Go
// 实现模块；升级依赖时同步刷新）。embed 进二进制，经 SourceLoader 供源。
//
//go:embed vendor/events.js
var eventsJS []byte

//go:embed vendor/assert.js
var assertJS []byte

// Logger 是 console printer 的落点（与 engine.RuntimeOptions.Log 同形状）。
type Logger interface {
	Debug(msg string, args ...any)
	Info(msg string, args ...any)
	Warn(msg string, args ...any)
	Error(msg string, args ...any)
}

// printer 把 goja_nodejs console 的 Printer 适配到宿主日志器，与运行期 console
// 桥接同一格式（[plugin:<name>] 前缀、slog 落点）。
type printer struct {
	log  Logger
	name string
}

func (p printer) Log(s string)   { p.entry().Info(fmt.Sprintf("[plugin:%s] %s", p.name, s)) }
func (p printer) Warn(s string)  { p.entry().Warn(fmt.Sprintf("[plugin:%s] %s", p.name, s)) }
func (p printer) Error(s string) { p.entry().Error(fmt.Sprintf("[plugin:%s] %s", p.name, s)) }

// entry 求值环境（manifest.Eval）没有宿主日志器，落 slog.Default。
func (p printer) entry() Logger {
	if p.log == nil {
		return slog.Default()
	}
	return p.log
}

// Options 是启用 Node 能力时的环境参数：Name 进 console 前缀，Log 是落点。
type Options struct {
	Name string
	Log  Logger
}

// requireLoader 供源 embed 的纯 JS 模块。goja_nodejs 的 Node 模块搜索算法把
// 裸模块名解析成 node_modules/<name>（含全局文件夹变体）再传给 loader，
// 按最后一段归一化匹配。
func requireLoader(path string) ([]byte, error) {
	name := path
	if i := strings.LastIndex(name, "node_modules/"); i >= 0 {
		name = name[i+len("node_modules/"):]
	}
	name = strings.TrimSuffix(name, ".js")
	switch name {
	case "events":
		return eventsJS, nil
	case "assert":
		return assertJS, nil
	}
	return nil, fmt.Errorf("require: 模块 %q 不在白名单（可用：buffer/util/url/events/assert/console）", path)
}

// newRegistry 构建一个独立 registry：buffer / util / url（Go 实现）+
// events / assert（embed 纯 JS）+ console（printer 绑定本 Options）。
// 每个 Runtime 一份，不共享——上游 RegisterNativeModule 写的是 registry 内部
// map，共享实例 + per-Runtime 注册 console 会竞争且串号。
func newRegistry(opts Options) *gojarequire.Registry {
	reg := gojarequire.NewRegistry(gojarequire.WithLoader(requireLoader))
	reg.RegisterNativeModule("buffer", buffer.Require)
	reg.RegisterNativeModule("util", goutil.Require)
	reg.RegisterNativeModule("url", gojaurl.Require)
	reg.RegisterNativeModule("console", gojaconsole.RequireWithPrinter(printer{log: opts.Log, name: opts.Name}))
	return reg
}

// Enable 对一个 goja.Runtime 启用 Node 基础能力：require（白名单模块，
// 支持 node: 前缀别名）、全局 Buffer、全局 console 覆盖为 goja_nodejs 实现
// （带宿主 printer）。求值环境与运行期都走这一个入口，能力面一致。
func Enable(rt *goja.Runtime, opts Options) {
	reg := newRegistry(opts)
	req := reg.Enable(rt)
	// Enable 只注入 require 全局；全局 console 在这里显式覆盖。
	if cons, err := req.Require("console"); err == nil && cons != nil {
		_ = rt.Set("console", cons)
	}
	buffer.Enable(rt) // 全局 Buffer（require('buffer') 同源）
}
