// Package builder 用 esbuild 预构建插件源码：default 插件 bundle 成 IIFE 给
// 内嵌引擎（goja），nodejs 插件 bundle 成 CJS 给 node 子进程。产物统一由宿主
// 写入 runtime/plugins/<plugin>/（装载期构建，.dist 语义），插件源码目录保持
// 纯源码（ES + TS），不落任何 node_modules shim。
//
// 构建目标定在最低公共子集（plugins.md 8.1 节）：target=es2020；default 形态
// bundle: true、format=iife、globalName=__plugin_exports；nodejs 形态
// format=cjs、platform=node。插件入口导出 definePlugin 产物（CompiledPlugin
// 契约：init/start/stop/dispatch），宿主 goja 引擎与 nodejs 外壳（shell_nodejs.go
// 注入）各自对接同一套四方法。default 插件源码出现 node:* 或 require( 在构建期
// 即报错，不留到运行期。
package builder

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/evanw/esbuild/pkg/api"

	"example.com/app/internal/plugin/sdk"
)

// Result 是一次构建的产物。
type Result struct {
	// Bundle 是构建产物源码（default 为 IIFE，nodejs 为 CJS）。
	Bundle []byte
	// EntrySHA256 是 entry 原始源码的摘要；ZipSHA256 由调用方算。
	EntrySHA256 string
}

// build 是两种形态共用的 esbuild 构建：读 entry 源码、算摘要、按 opts bundle。
func build(root, entry string, opts api.BuildOptions) (*Result, error) {
	entryPath := filepath.Join(root, filepath.FromSlash(entry))
	src, err := os.ReadFile(entryPath)
	if err != nil {
		return nil, fmt.Errorf("读取 entry %s: %w", entry, err)
	}
	sum := sha256.Sum256(src)
	opts.EntryPoints = []string{entryPath}
	opts.AbsWorkingDir = root
	opts.Write = false
	opts.LogLevel = api.LogLevelSilent
	opts.Plugins = []api.Plugin{sdk.BuildPlugin()}
	res := api.Build(opts)
	if len(res.Errors) > 0 {
		msgs := make([]string, 0, len(res.Errors))
		for _, e := range res.Errors {
			msgs = append(msgs, e.Text)
		}
		return nil, fmt.Errorf("构建插件 %s 失败: %s", entry, strings.Join(msgs, "; "))
	}
	if len(res.OutputFiles) == 0 {
		return nil, fmt.Errorf("构建插件 %s 没有产物", entry)
	}
	return &Result{Bundle: res.OutputFiles[0].Contents, EntrySHA256: hex.EncodeToString(sum[:])}, nil
}

// Build 在插件根目录内 bundle entry，返回 IIFE 与 entry 摘要（runtime: default）。
//
// IIFE 的 globalName 是 __plugin_exports 而不是 __plugin：宿主在 bundle 执行前
// 注入 __plugin = { call }（宿主动作调用入口）；如果 IIFE 也叫 __plugin，
// `var __plugin = ...` 会在执行后覆盖宿主注入。entry 的 definePlugin 产物挂在
// __plugin_exports.default 上（SDK 是 ES 模块，CJS 转换后 default 即产物），
// init / start / stop / dispatch 由宿主从那里找。
//
// 平台取 browser：插件进程内没有 Node，node:* 与 require 在构建期报错，
// 不留到运行期。SDK 的 nodejs 启动外壳只追加在 nodejs 产物里（BuildNodeBundle）；
// default 形态把 require 替换为运行期抛错桩，避免构建期解析 node 内置模块——
// 插件代码若真调 require 会在运行期立刻暴露。
func Build(root, entry string) (*Result, error) {
	return build(root, entry, api.BuildOptions{
		Outdir:     filepath.Join(root, ".build"),
		Target:     api.ES2020,
		Format:     api.FormatIIFE,
		GlobalName: "__plugin_exports",
		Bundle:     true,
		Sourcemap:  api.SourceMapNone,
		Platform:   api.PlatformBrowser,
		Define:     map[string]string{"require": "__require_unsupported"},
	})
}

// BuildNodeBundle 在插件根目录内 bundle entry，返回 CJS 产物与 entry 摘要
// （runtime: nodejs）。平台取 node，产物由宿主写入 runtime/plugins/<plugin>/
// 后作为 node 子进程的入口执行——插件包内不需要 node_modules，SDK 由
// esbuild 插件在构建期解析。产物尾部追加 nodejs 启动外壳（shell_nodejs.go）：
// 插件源码只写 definePlugin，init/start/起服务/通知宿主/信号处理全在外壳里
// （正本 plugin-dev.md 9.1 节——启动样板由 builder 注入）。
func BuildNodeBundle(root, entry string) (*Result, error) {
	res, err := build(root, entry, api.BuildOptions{
		Outdir:    filepath.Join(root, ".build"),
		Target:    api.ES2020,
		Format:    api.FormatCommonJS,
		Bundle:    true,
		Sourcemap: api.SourceMapNone,
		Platform:  api.PlatformNode,
	})
	if err != nil {
		return nil, err
	}
	bundle := make([]byte, 0, len(res.Bundle)+len(nodeShellJS)+1)
	bundle = append(bundle, res.Bundle...)
	bundle = append(bundle, '\n')
	bundle = append(bundle, nodeShellJS...)
	res.Bundle = bundle
	return res, nil
}

// SHA256 计算 ZIP（或任意字节）的摘要。
func SHA256(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
