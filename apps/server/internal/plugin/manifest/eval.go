package manifest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/evanw/esbuild/pkg/api"
	qjs "modernc.org/quickjs"

	"example.com/app/internal/plugin/sdk"
)

// entry 候选文件名：装载期按此顺序探测（plugins.md 第 4 节目录约定——entry
// 对所有插件必填，manifest 不再携带 plugin.json）。
var entryCandidates = []string{"index.ts", "index.js", "index.cjs", "index.mjs"}

// ErrNoEntry 报告插件根目录下没有 entry 约定文件（新包形态下即装载失败）。
var ErrNoEntry = fmt.Errorf("manifest: 缺少 entry 约定文件 index.{ts,js,cjs,mjs}")

// evalMu 串行化求值：每个 Eval 各建一个 QuickJS runtime，但引擎子包对 ccgo
// 运行时的单线程假设加了引擎级兜底锁（quickjs.evalLock），这里对齐同一口径，
// 免得装载期并发求值踩进同一类坑。
var evalMu sync.Mutex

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
// bundle（IIFE）→ quickjs 求值模块顶层（与运行期同引擎）→ 读 default 导出的
// __manifest → 复用 Parse 校验。
//
// 求值环境是最小裸环境：quickjs VM 不注入任何宿主能力——没有 console / ctx /
// __plugin / btoa / atob，也没有 fetch / process / require / Buffer（求值期
// definePlugin 工厂体是零副作用的，SDK sdk.ts 顶层无副作用语句；顶层引用任何
// 未注入全局即求值失败，本来就该装载失败）。setup 不在求值期执行。
func Eval(root string) (*Manifest, error) {
	entry, err := discoverEntry(root)
	if err != nil {
		return nil, err
	}

	bundle, err := evalBundle(filepath.Join(root, entry))
	if err != nil {
		return nil, err
	}

	evalMu.Lock()
	defer evalMu.Unlock()

	vm, err := qjs.NewVM()
	if err != nil {
		return nil, fmt.Errorf("求值插件 %s 顶层失败: %w", entry, err)
	}
	defer vm.Close()
	// 关掉 wrapper 的内建 eval 超时（0 = 禁用），与运行期引擎同一口径：
	// 顶层零副作用 + bundle 来自受信构建产物，无 wall-clock 预算。
	if err := vm.SetEvalTimeout(0); err != nil {
		return nil, fmt.Errorf("求值插件 %s 顶层失败: %w", entry, err)
	}

	// 顶层求值：只关心异常，不取返回值。wrapper 的 Eval 在内部把 JS 值转成
	// Go 值并释放，不经 EvalValue 手持引用计数值，无手动生命周期。
	if _, err := vm.Eval(bundle, qjs.EvalGlobal); err != nil {
		return nil, fmt.Errorf("求值插件 %s 顶层失败: %w", entry, err)
	}
	// 提取表达式返回 JSON 字符串（有 __manifest）或 null（没有）。同样经
	// Eval 转换：null → Go nil，字符串 → Go string，均在 wrapper 内释放。
	res, err := vm.Eval(`(function () {
  var d = (typeof __plugin_exports === "object" && __plugin_exports !== null && __plugin_exports.default) || null;
  if (!d || !d.__manifest) return null;
  return JSON.stringify(d.__manifest);
})()`, qjs.EvalGlobal)
	if err != nil {
		return nil, fmt.Errorf("提取插件 %s 的 __manifest 失败: %w", entry, err)
	}
	if res == nil {
		return nil, fmt.Errorf("插件 %s 的 default 导出不是 definePlugin 结果（缺少 __manifest）", entry)
	}
	raw, ok := res.(string)
	if !ok {
		return nil, fmt.Errorf("提取插件 %s 的 __manifest 失败: 结果不是字符串（%T）", entry, res)
	}
	// __manifest 不携带 entry（目录约定字段）：把发现结果注入后再走统一校验。
	var obj map[string]any
	if err := json.Unmarshal([]byte(raw), &obj); err != nil {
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
// 白名单内置模块（buffer/util/url/events/assert，含 node: 前缀）经 SDK 构建
// 插件标 external 原样保留 require 调用——这是构建产物的兼容形态，不是运行期
// 能力：求值环境与内嵌引擎都没有 require，顶层真执行到即失败（顶层副作用本就
// 不该有）。白名单外 require('http') 这类调用：构建期 OnResolve
// 不放行、Define 桩兜底不可达，真执行到同样报清晰错误。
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
