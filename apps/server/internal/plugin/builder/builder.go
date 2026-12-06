// Package builder 用 esbuild 把 default 插件的 entry bundle 成单文件 IIFE。
//
// 构建目标定在最低公共子集（plugins.md 8.1 节）：bundle: true、format=iife、
// globalName=__plugin、target=es2020；入口导出 onInit(ctx)。磁盘只缓存 bundle 源码
// （key = sha256），编译产物只在进程内缓存。
// 插件源码出现 node:* 或 require( 在构建期即报错，不留到运行期。
package builder

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/evanw/esbuild/pkg/api"
)

// Result 是一次构建的产物。
type Result struct {
	// Bundle 是 IIFE 源码。
	Bundle []byte
	// EntrySHA256 是 entry 原始源码的摘要；ZipSHA256 由调用方算。
	EntrySHA256 string
}

// Build 在插件根目录内 bundle entry，返回 IIFE 与 entry 摘要。
//
// IIFE 的 globalName 是 __plugin_exports 而不是 __plugin：宿主在 bundle 执行前
// 注入 __plugin = { actions: {} } 作为动作注册表，插件顶层往 __plugin.actions
// 上登记动作；如果 IIFE 也叫 __plugin，`var __plugin = ...` 会在执行后覆盖
// 注册表、丢掉全部登记。entry 的导出仍可用（挂在 __plugin_exports 上），
// onInit 导出由宿主从那里找。
//
// 插件源码出现 node:* 或 require( 在构建期即报错，不留到运行期。
func Build(root, entry string) (*Result, error) {
	entryPath := filepath.Join(root, filepath.FromSlash(entry))
	src, err := os.ReadFile(entryPath)
	if err != nil {
		return nil, fmt.Errorf("读取 entry %s: %w", entry, err)
	}
	sum := sha256.Sum256(src)
	res := api.Build(api.BuildOptions{
		EntryPoints: []string{entryPath},
		Outdir:      filepath.Join(root, ".build"),
		// 最低公共子集：换引擎（quickjs 等）也能跑这份产物。
		Target:     api.ES2020,
		Format:     api.FormatIIFE,
		GlobalName: "__plugin_exports",
		Bundle:     true,
		Sourcemap:  api.SourceMapNone,
		// 插件进程内没有 Node：node:* 与 require 在构建期报错，不留到运行期。
		Platform: api.PlatformBrowser,
		// entry 是源码（可带 import），由 esbuild 在包内解析相对路径。
		AbsWorkingDir: root,
		Write:         false,
		LogLevel:      api.LogLevelSilent,
		External:      nil,
	})
	if len(res.Errors) > 0 {
		msgs := make([]string, 0, len(res.Errors))
		for _, e := range res.Errors {
			msgs = append(msgs, e.Text)
		}
		return nil, fmt.Errorf("构建插件 %s 失败: %s", entry, strings.Join(msgs, "; "))
	}
	for _, w := range res.Warnings {
		_ = w
	}
	if len(res.OutputFiles) == 0 {
		return nil, fmt.Errorf("构建插件 %s 没有产物", entry)
	}
	return &Result{Bundle: res.OutputFiles[0].Contents, EntrySHA256: hex.EncodeToString(sum[:])}, nil
}

// SHA256 计算 ZIP（或任意字节）的摘要。
func SHA256(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
