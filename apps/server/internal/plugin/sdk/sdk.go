// Package sdk 是宿主内置的插件侧 SDK（@edwinhuish/gowork-plugin-sdk）。
//
// 正本就是本目录的 sdk.ts（ES + TypeScript 单文件，go:embed 内嵌进二进制）。
// 插件源码 `import { definePlugin } from "@edwinhuish/gowork-plugin-sdk"`
// 由宿主装载期的 esbuild 插件解析到该文件——插件作者不需要 npm 安装，SDK 随
// 宿主二进制分发、随宿主升级；default 与 nodejs 两种 runtime 的预构建产物都由
// 这一份源码产出（单实现）。插件源码的编辑器类型解析靠 apps/server 根目录的 sdk.d.ts
// （scripts/sync-sdk.mjs 从本文件生成）。
package sdk

import (
	"embed"

	"github.com/evanw/esbuild/pkg/api"
)

//go:embed sdk.ts
var files embed.FS

// SDKModulePath 是插件源码里 import 的模块名。
const SDKModulePath = "@edwinhuish/gowork-plugin-sdk"

// BuildPlugin 返回解析 @edwinhuish/gowork-plugin-sdk 与 Node 内置模块白名单的
// esbuild 插件。内置模块（buffer/util/url/events/assert/errors）在 default 形态
// 由内嵌引擎的 require 白名单提供（engine/nodejs.go），构建期标记 external 原样
// 保留 require 调用；nodejs 形态 platform=node 天然解析，不需要这里处理。
func BuildPlugin() api.Plugin {
	return api.Plugin{
		Name: "gowork-plugin-sdk",
		Setup: func(build api.PluginBuild) {
			build.OnResolve(api.OnResolveOptions{Filter: `^(@edwinhuish/gowork-plugin-sdk|node:(buffer|util|url|events|assert|errors)|buffer|util|url|events|assert|errors)$`},
				func(args api.OnResolveArgs) (api.OnResolveResult, error) {
					if args.Path == SDKModulePath {
						return api.OnResolveResult{
							Path:      SDKModulePath,
							Namespace: "gowork-sdk",
						}, nil
					}
					// Node 内置模块白名单：external，保留 require 运行期解析。
					return api.OnResolveResult{External: true}, nil
				})
			build.OnLoad(api.OnLoadOptions{Filter: `.*`, Namespace: "gowork-sdk"},
				func(api.OnLoadArgs) (api.OnLoadResult, error) {
					src, err := files.ReadFile("sdk.ts")
					if err != nil {
						return api.OnLoadResult{}, err
					}
					contents := string(src)
					return api.OnLoadResult{
						Contents: &contents,
						Loader:   api.LoaderTS,
					}, nil
				})
		},
	}
}
