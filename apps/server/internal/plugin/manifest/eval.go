package manifest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/dop251/goja"
	"github.com/evanw/esbuild/pkg/api"

	"example.com/app/internal/plugin/nodemod"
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
// bundle（IIFE；白名单内置模块经 SDK 构建插件标 external，require 调用保留）→
// goja 求值模块顶层（definePlugin 是零副作用纯工厂，setup 不执行；求值环境注入
// 与运行期同一套 Node 基础能力——nodemod.Enable，见下——因此插件顶层
// `import { Buffer } from "buffer"` 这类写法在求值期与运行期行为一致）→
// 读 default 导出的 __manifest → 复用 Parse 校验。
//
// 与运行期 InitRuntime 的差异只有两点：计时器桩不注入（求值期不该有异步调度，
// 顶层副作用仍不应执行），ctx / __plugin / btoa / atob 不注入（SDK definePlugin
// 工厂体不引用它们——引用了说明副作用，本来就该装载失败）。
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
	// 注入与运行期同一套 Node 基础能力（require 白名单 + Buffer + console）。
	// process / require 白名单外模块 / fs 等仍然不可用——能力面一致，不是放开。
	nodemod.Enable(vm, nodemod.Options{})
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

// evalBundle 用 esbuild 按 default（IIFE/browser）形态 bundle 单个 entry。
// 白名单内置模块（buffer/util/url/events/assert，含 node: 前缀）经 SDK 构建插件
// 标 external 原样保留 require 调用，由求值环境注入的 nodemod require 解析——
// 与运行期同一链路。nodejs 插件的 require('http') 这类白名单外调用：构建期
// OnResolve 不放行、Define 桩兜底不可达，求值期真执行到即报清晰错误（顶层
// 副作用本就不该有）。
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
