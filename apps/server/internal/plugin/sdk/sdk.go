// Package sdk 是宿主内置的插件侧 SDK（@edwinhuish/gowork-plugin-sdk）。
//
// 正本在 packages/sdk（monorepo 包，ES + TypeScript 单文件）；本目录的 sdk.ts 是
// 它的副本，由 apps/server 的 install 任务从那里同步（副本随包提交，缺失即
// 降级）。插件源码 `import { createRouter, jsonResponse } from "@edwinhuish/gowork-plugin-sdk"`
// 在构建期由 BuildPlugin 的 esbuild 插件解析到该副本——插件作者不需要 npm
// 安装，SDK 随宿主二进制分发、随宿主升级；default 与 nodejs 两种 runtime
// 的预构建产物都由这一份源码产出（单实现）。
package sdk

import (
	"embed"

	"github.com/evanw/esbuild/pkg/api"
)

//go:embed sdk.ts
var files embed.FS

// SDKModulePath 是插件源码里 import 的模块名。
const SDKModulePath = "@edwinhuish/gowork-plugin-sdk"

// BuildPlugin 返回解析 @edwinhuish/gowork-plugin-sdk 的 esbuild 插件。
func BuildPlugin() api.Plugin {
	return api.Plugin{
		Name: "gowork-plugin-sdk",
		Setup: func(build api.PluginBuild) {
			build.OnResolve(api.OnResolveOptions{Filter: `^@edwinhuish/gowork-plugin-sdk$`},
				func(api.OnResolveArgs) (api.OnResolveResult, error) {
					return api.OnResolveResult{
						Path:      SDKModulePath,
						Namespace: "gowork-sdk",
					}, nil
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
