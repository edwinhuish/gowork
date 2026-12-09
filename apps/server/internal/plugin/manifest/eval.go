package manifest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/dop251/goja"
	"github.com/evanw/esbuild/pkg/api"

	"example.com/app/internal/plugin/sdk"
)

// entry 候选文件名：装载期按此顺序探测（plugins.md 第 4 节目录约定——entry
// 对所有插件必填，manifest 不再携带 plugin.json）。
var entryCandidates = []string{"index.ts", "index.js", "index.cjs", "index.mjs"}

// ErrNoEntry 报告插件根目录下没有 entry 约定文件（新包形态下即装载失败）。
var ErrNoEntry = fmt.Errorf("manifest: 缺少 entry 约定文件 index.{ts,js,cjs,mjs}")

// discoverEntry 按约定顺序探测 entry 文件。
func discoverEntry(root string) (string, error) {
	for _, name := range entryCandidates {
		if fi, err := os.Stat(filepath.Join(root, name)); err == nil && !fi.IsDir() {
			return name, nil
		}
	}
	return "", ErrNoEntry
}

// Eval 从插件源码提取并校验 Manifest：manifest 的事实源是 definePlugin 定义
// （default 导出挂在 __manifest 属性上）。
//
// 流程：entry 自动发现（index.{ts,js,cjs,mjs}，必填）→ esbuild 按 default 形态
// bundle（IIFE + require 桩，nodejs 插件也能成功构建且不会运行到 require）→
// goja 求值模块顶层（definePlugin 是零副作用纯工厂，setup 不执行；nodejs
// 插件顶层的 startNodeServer 有 typeof process 守卫，本环境不注入 process）→
// 读 default 导出的 __manifest → 复用 Parse 校验。
func Eval(root string) (*Manifest, error) {
	entry, err := discoverEntry(root)
	if err != nil {
		return nil, err
	}

	bundle, err := evalBundle(filepath.Join(root, entry))
	if err != nil {
		return nil, err
	}

	vm := goja.New()
	// 只注入 SDK 求值所需的最小全局：不注入 process / require / console，
	// 顶层副作用（如 nodejs 外壳）自然跳过。
	if _, err := vm.RunString(bundle); err != nil {
		return nil, fmt.Errorf("求值插件 %s 顶层失败: %w", entry, err)
	}
	raw, err := vm.RunString(`(function () {
  var d = (typeof __plugin_exports === "object" && __plugin_exports !== null && __plugin_exports.default) || null;
  if (!d || !d.__manifest) return null;
  return JSON.stringify(d.__manifest);
})()`)
	if err != nil {
		return nil, fmt.Errorf("提取插件 %s 的 __manifest 失败: %w", entry, err)
	}
	if goja.IsUndefined(raw) || goja.IsNull(raw) {
		return nil, fmt.Errorf("插件 %s 的 default 导出不是 definePlugin 结果（缺少 __manifest）", entry)
	}
	// __manifest 不携带 entry（目录约定字段）：把发现结果注入后再走统一校验。
	var obj map[string]any
	if err := json.Unmarshal([]byte(raw.String()), &obj); err != nil {
		return nil, fmt.Errorf("插件 %s 的 __manifest 不是合法 JSON: %w", entry, err)
	}
	obj["entry"] = entry
	data, err := json.Marshal(obj)
	if err != nil {
		return nil, err
	}
	return Parse(data, root)
}

// evalBundle 用 esbuild 按 default（IIFE/browser）形态 bundle 单个 entry，
// require 全部替换为运行期桩——nodejs 插件的 require('http') 在求值期不被
// 解析也不被执行。
func evalBundle(entryPath string) (string, error) {
	res := api.Build(api.BuildOptions{
		EntryPoints: []string{entryPath},
		Target:      api.ES2020,
		Format:      api.FormatIIFE,
		GlobalName:  "__plugin_exports",
		Bundle:      true,
		Sourcemap:   api.SourceMapNone,
		Platform:    api.PlatformBrowser,
		Write:       false,
		LogLevel:    api.LogLevelSilent,
		Plugins:     []api.Plugin{sdk.BuildPlugin()},
		Define:      map[string]string{"require": "__require_unsupported"},
	})
	if len(res.Errors) > 0 {
		msgs := make([]string, 0, len(res.Errors))
		for _, e := range res.Errors {
			msgs = append(msgs, e.Text)
		}
		return "", fmt.Errorf("求值构建插件失败: %s", joinMsgs(msgs))
	}
	if len(res.OutputFiles) == 0 {
		return "", fmt.Errorf("求值构建插件没有产物")
	}
	return string(res.OutputFiles[0].Contents), nil
}

func joinMsgs(msgs []string) string {
	out := ""
	for i, m := range msgs {
		if i > 0 {
			out += "; "
		}
		out += m
	}
	return out
}
