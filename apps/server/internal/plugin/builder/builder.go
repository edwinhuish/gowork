// Package builder 用 esbuild 预构建插件源码：插件 bundle 成 IIFE 给内嵌引擎
// （quickjs）。产物统一由宿主写入 runtime/plugins/<plugin>/（装载期构建，
// .dist 语义），插件源码目录保持纯源码（ES + TS），不落任何 node_modules shim。
//
// 构建目标定在最低公共子集（plugins.md 8.1 节）：target=es2020；bundle: true、
// format=iife、globalName=__plugin_exports。插件入口导出 definePlugin 产物
// （CompiledPlugin 契约：init/start/stop/dispatch），宿主内嵌引擎对接这套四
// 方法。插件源码 require 白名单外模块在构建期即报错，不留到运行期。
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
	// Bundle 是构建产物源码（IIFE）。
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

// Build 在插件根目录内 bundle entry，返回 IIFE 与 entry 摘要。
//
// IIFE 的 globalName 是 __plugin_exports 而不是 __plugin：宿主在 bundle 执行前
// 注入 __plugin = { call }（宿主动作调用入口）；如果 IIFE 也叫 __plugin，
// `var __plugin = ...` 会在执行后覆盖宿主注入。entry 的 definePlugin 产物挂在
// __plugin_exports.default 上（SDK 是 ES 模块，CJS 转换后 default 即产物），
// init / start / stop / dispatch 由宿主从那里找。
//
// 平台取 browser：插件运行在进程内嵌引擎里，没有真实 Node 进程。Node 内置模块
// 白名单（buffer/util/url/events/assert/errors，引擎子包运行期提供）经 SDK
// 构建插件的 OnResolve 标记 external 原样保留，由内嵌 require 白名单解析；
// 白名单外的 bare import 在构建期即报错，不留到运行期。计时器是桩、process /
// fetch 不注入（守门不变，见 plugins.md 8.1 节）。
func Build(root, entry string) (*Result, error) {
	return build(root, entry, api.BuildOptions{
		Outdir:     filepath.Join(root, ".build"),
		Target:     api.ES2020,
		Format:     api.FormatIIFE,
		GlobalName: "__plugin_exports",
		Bundle:     true,
		Sourcemap:  api.SourceMapNone,
		Platform:   api.PlatformBrowser,
	})
}

// SHA256 计算 ZIP（或任意字节）的摘要。
func SHA256(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
