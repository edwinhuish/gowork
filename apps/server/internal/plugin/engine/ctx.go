package engine

import (
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/dop251/goja"
) // injectCtx 在 goja 全局注入插件侧的宿主能力（plugins.md 第 6 节）：
//	ctx.name / ctx.version / ctx.call(action, payload) -> Promise<string>
//	__plugin.call —— 与 ctx.call 同一函数；模块级入口（onRequest）经它调宿主动作
//	console.debug/info/warn/error -> 宿主 slog，带 [plugin:<name>] 前缀
//	setTimeout / setInterval / clearTimeout / clearInterval -> 桩（句柄自增，回调不执行；
//	    内嵌引擎没有计时器泵，长驻任务也不该出现在请求路径里）。
//
// **没有注入的全局就是不存在**（plugins.md 8.1 节）：fetch / process / require
// 都不注入，插件代码引用即 ReferenceError。
//
// ctx.call 返回 Promise 由宿主 resolve：resolve() 在本 goroutine 内同步调用
// （goja 不是线程安全的，resolve 也必须在 VM 的 goroutine 上调用），随后宿主
// Drain 一次微任务把插件侧的 then 回调跑完。
func (Goja) injectCtx(vm VM, opts RuntimeOptions) error {
	g, ok := vm.(gojaVM)
	if !ok {
		return errors.New("engine: VM 类型不匹配")
	}
	rt := g.r
	name := opts.Name
	log := opts.Log
	if log == nil {
		log = slog.Default()
	}

	console := rt.NewObject()
	for _, lvl := range []struct {
		fn   string
		slog func(string, ...any)
	}{{"debug", log.Debug}, {"info", log.Info}, {"warn", log.Warn}, {"error", log.Error}} {
		l := lvl
		_ = console.Set(l.fn, func(call goja.FunctionCall) goja.Value {
			args := make([]any, 0, len(call.Arguments))
			for _, a := range call.Arguments {
				args = append(args, a.String())
			}
			l.slog(fmt.Sprintf("[plugin:%s] %s", name, fmt.Sprint(args...)))
			return goja.Undefined()
		})
	}
	_ = rt.Set("console", console)

	// setTimeout / setInterval 桩：首次触发 no-op，之后拒绝（文档 6 节守门）。
	var timerID int
	setTimer := func(call goja.FunctionCall) goja.Value {
		timerID++
		return rt.ToValue(timerID)
	}
	clearTimer := func(call goja.FunctionCall) goja.Value { return goja.Undefined() }
	_ = rt.Set("setTimeout", setTimer)
	_ = rt.Set("setInterval", setTimer)
	_ = rt.Set("clearTimeout", clearTimer)
	_ = rt.Set("clearInterval", clearTimer)

	// btoa / atob：Web 标准全局，SDK（jsonResponse / 请求体解码）与插件都依赖；
	// goja 自带 base64 实现（goja-compitable 部分）：直接用 Go 侧编码走 rt.New...
	// 为避免引入宿主 API 面，纯 JS 用字符累积 + goja 内置 TextDecoder 没有，
	// 这里经宿主 Go 函数桥接。
	if _, err := rt.RunString(`
(function () {
  var CHARS = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
  globalThis.btoa = function (s) {
    s = String(s);
    var out = [];
    for (var i = 0; i < s.length; i += 3) {
      var b0 = s.charCodeAt(i), b1 = s.charCodeAt(i + 1), b2 = s.charCodeAt(i + 2);
      if (b0 > 255 || b1 > 255 || b2 > 255) throw new RangeError("btoa 只支持 latin1 字符串");
      var has1 = !isNaN(b1), has2 = !isNaN(b2);
      out.push(CHARS[b0 >> 2]);
      out.push(CHARS[((b0 & 3) << 4) | (has1 ? b1 >> 4 : 0)]);
      out.push(has1 ? CHARS[((b1 & 15) << 2) | (has2 ? b2 >> 6 : 0)] : "=");
      out.push(has2 ? CHARS[b2 & 63] : "=");
    }
    return out.join("");
  };
  var LOOKUP = (function () {
    var t = {};
    for (var i = 0; i < CHARS.length; i++) t[CHARS[i]] = i;
    return t;
  })();
  globalThis.atob = function (s) {
    s = String(s).replace(/=+$/, "");
    if (s.length % 4 === 1) throw new Error("atob: 非法 base64");
    var out = [];
    for (var i = 0; i < s.length; i += 4) {
      var n = (LOOKUP[s[i]] << 18) | (LOOKUP[s[i + 1]] << 12) | ((LOOKUP[s[i + 2]] || 0) << 6) | (LOOKUP[s[i + 3]] || 0);
      out.push(String.fromCharCode((n >> 16) & 255));
      if (s.length - i > 2) out.push(String.fromCharCode((n >> 8) & 255));
      if (s.length - i > 3) out.push(String.fromCharCode(n & 255));
    }
    return out.join("");
  };
})();
`); err != nil {
		return fmt.Errorf("注入 btoa/atob: %w", err)
	}

	ctxObj := rt.NewObject()
	_ = ctxObj.Set("name", name)
	_ = ctxObj.Set("version", opts.Version)
	_ = ctxObj.Set("permissions", rt.ToValue(opts.Permissions))
	callFn := opts.Call
	_ = ctxObj.Set("call", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) < 2 {
			panic(rt.NewGoError(errors.New("ctx.call 需要 (action, payload) 两个参数")))
		}
		action := call.Arguments[0].String()
		payload := call.Arguments[1].String()
		promise, resolve, reject := rt.NewPromise()
		// resolve / reject 在本 goroutine（VM 的 goroutine）上同步调用：
		// 宿主动作体是纯 Go 侧注册的函数，没有再入 VM 的路径。
		if callFn == nil {
			// 宿主没有动作注册表（如纯 HTTP 插件场景）：按未知动作拒绝。
			_ = reject(errors.New("unknown action: " + action))
			return rt.ToValue(promise)
		}
		res, err := callFn(action, payload)
		if err != nil {
			_ = reject(err)
		} else {
			_ = resolve(rt.ToValue(res))
		}
		return rt.ToValue(promise)
	})
	_ = rt.Set("ctx", ctxObj)

	// __plugin：模块级入口（onRequest 等）调用宿主动作的入口。esbuild 的
	// globalName=__plugin_exports 不会覆盖它；这里显式注入，bundle 执行前就存在。
	pluginObj := rt.NewObject()
	_ = pluginObj.Set("call", ctxObj.Get("call"))
	_ = rt.Set("__plugin", pluginObj)

	// __require_unsupported：default 形态构建时 require 被替换成这个桩
	//（builder.Build 的 Define）——插件进程内没有 Node，误用立刻报清晰错误。
	_ = rt.Set("__require_unsupported", func(name string) (map[string]any, error) {
		return nil, fmt.Errorf("内嵌引擎不支持 require(%q)：插件进程内没有 Node", name)
	})

	// __plugin.httpProxy：nodejs 的动态通知已改为 SDK 导出 notifyHTTPProxy
	//（@edwinhuish/gowork-plugin-sdk 落盘 node_modules）；内嵌引擎里该能力不存在，注入
	// 显式拒绝的函数而非留空，让误用得到清晰的错误而不是 ReferenceError。
	if _, err := rt.RunString(`(function () {
  if (typeof __plugin === "object" && __plugin !== null && typeof __plugin.httpProxy !== "function") {
    __plugin.httpProxy = function () {
      throw new Error("内嵌引擎不支持 httpProxy：只有 runtime: nodejs 的插件能自起 HTTP 服务（用 SDK 的 notifyHTTPProxy 通知）");
    };
  }
})();`); err != nil {
		return fmt.Errorf("注入 __plugin.httpProxy 拒绝桩: %w", err)
	}
	return nil
}

// callOnInit 调用插件导出的 onStart(ctx)，带超时；返回后插件即初始化完成。
// 顶层 await 由构建器包掉，onStart 是同步返回（可以是 async 函数——then 回调
// 在 Drain 里跑）。
func (g Goja) callOnInit(vm VM, timeout time.Duration) error {
	if _, ok := vm.(gojaVM); !ok {
		return errors.New("engine: VM 类型不匹配")
	}
	g.ClearInterrupt(vm)
	done := make(chan error, 1)
	go func() {
		// CompiledPlugin（definePlugin 的 default 导出，形如 {init,start,stop,dispatch}）
		// 是一级查找：存在则走 plugin.init(ctx) + plugin.start()——宿主不感知插件内部
		// 的路由/中间件/生命周期结构，只对接四方法契约。否则回落到约定导出链：
		// onStart 可以是 __plugin_exports.onStart（entry 导出）、__plugin.onStart
		//（顶层直接登记）或全局 onStart；都没有视为无初始化。
		// ctx 的形状映射为 PluginContextInfo（basePath/pluginDir/logger）。
		expr := `(function () {
  function findPlugin() {
    if (typeof __plugin_exports !== "undefined") {
      var d = (__plugin_exports && typeof __plugin_exports.default === "object") ? __plugin_exports.default : __plugin_exports;
      if (d && typeof d.init === "function" && typeof d.dispatch === "function") return d;
    }
    return null;
  }
  var p = findPlugin();
  if (p === null) {
    return (typeof __plugin_exports !== "undefined" && typeof __plugin_exports.onStart === "function")
      ? __plugin_exports.onStart(ctx)
      : (typeof __plugin.onStart === "function") ? __plugin.onStart(ctx)
      : (typeof onStart === "function") ? onStart(ctx) : undefined;
  }
  __plugin.compiled = p;
  var r = p.init({ basePath: ctx.basePath, pluginDir: ctx.pluginDir, logger: console });
  var s = p.start();
  return (r && typeof r.then === "function") ? Promise.all([r, s]) : s;
})()`
		res, err := Goja{}.eval(vm, expr)
		if err == nil {
			err = Goja{}.Drain(vm) // async init/start 的微任务在这里跑完
		}
		if err == nil {
			_, err = Goja{}.evalJSONStringLoose(vm, res)
		}
		done <- err
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("onStart 失败: %w", err)
		}
		return nil
	case <-timer.C:
		g.Interrupt(vm)
		<-done
		return fmt.Errorf("onStart 超时（%s）", timeout)
	}
}

// callOnStop 调用插件导出的 onStop()（销毁前的清理），带超时。
// 无导出视为无清理，no-op。
func (g Goja) callOnStop(vm VM, timeout time.Duration) error {
	if _, ok := vm.(gojaVM); !ok {
		return errors.New("engine: VM 类型不匹配")
	}
	g.ClearInterrupt(vm)
	done := make(chan error, 1)
	go func() {
		// CompiledPlugin 一级查找（与 callOnInit 对称）：plugin.stop()（逆序 onStop）。
		// 否则回落约定导出链：__plugin_exports / __plugin / 全局。
		expr := `(function () {
  function findPlugin() {
    if (typeof __plugin_exports !== "undefined") {
      var d = (__plugin_exports && typeof __plugin_exports.default === "object") ? __plugin_exports.default : __plugin_exports;
      if (d && typeof d.init === "function" && typeof d.dispatch === "function") return d;
    }
    return null;
  }
  var p = (typeof __plugin !== "undefined" && __plugin.compiled) || findPlugin();
  if (p !== null) return p.stop();
  return (typeof __plugin_exports !== "undefined" && typeof __plugin_exports.onStop === "function")
    ? __plugin_exports.onStop()
    : (typeof __plugin.onStop === "function") ? __plugin.onStop()
    : (typeof onStop === "function") ? onStop() : undefined;
})()`
		res, err := Goja{}.eval(vm, expr)
		if err == nil {
			err = Goja{}.Drain(vm)
		}
		if err == nil {
			_, err = Goja{}.evalJSONStringLoose(vm, res)
		}
		done <- err
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("onStop 失败: %w", err)
		}
		return nil
	case <-timer.C:
		g.Interrupt(vm)
		<-done
		return fmt.Errorf("onStop 超时（%s）", timeout)
	}
}

// evalJSONStringLoose 取值但接受 undefined / null（onInit 可以不返回东西）。
func (Goja) evalJSONStringLoose(vm VM, res EvalResult) (string, error) {
	s, err := Goja{}.evalJSONString(vm, res)
	if err != nil && err.Error() == errNotString {
		return "", nil
	}
	return s, err
}

var _ = slog.Default // 引用保持
