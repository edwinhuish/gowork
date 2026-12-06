package engine

import (
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/dop251/goja"
) // injectCtx 在 goja 全局注入插件侧的宿主能力（plugins.md 第 6 节）：
//	ctx.name / ctx.version / ctx.call(action, payload) -> Promise<string>
//	console.debug/info/warn/error -> 宿主 slog，带 [plugin:<name>] 前缀
//	setTimeout / setInterval / clearTimeout / clearInterval -> 桩（句柄自增，回调不执行；
//	    内嵌引擎没有计时器泵，长驻任务也不该出现在动作路径里）。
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

	ctxObj := rt.NewObject()
	_ = ctxObj.Set("name", name)
	_ = ctxObj.Set("version", opts.Version)
	_ = ctxObj.Set("permissions", rt.ToValue(opts.Permissions))
	_ = ctxObj.Set("requires", rt.ToValue(opts.Requires))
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
		res, err := callFn(action, payload)
		if err != nil {
			_ = reject(err)
		} else {
			_ = resolve(rt.ToValue(res))
		}
		return rt.ToValue(promise)
	})
	_ = rt.Set("ctx", ctxObj)

	// __plugin 动作注册表：esbuild 的 globalName=__plugin 会把 entry 的导出
	// 挂到全局 __plugin 上，bundle 执行时它已存在——不要覆盖，只补缺。
	if g.r.GlobalObject().Get("__plugin") == nil || goja.IsUndefined(rt.GlobalObject().Get("__plugin")) {
		pluginObj := rt.NewObject()
		_ = pluginObj.Set("actions", rt.NewObject())
		_ = rt.Set("__plugin", pluginObj)
	}
	// __plugin.httpProxy：内嵌引擎（default runtime）不能自起 HTTP 服务，
	// manifest 校验已拒绝 httpProxy: dynamic 的 default 插件；这里注入显式拒绝的
	// 函数而非留空，让误用得到清晰的错误而不是 ReferenceError。
	if _, err := rt.RunString(`(function () {
  if (typeof __plugin === "object" && __plugin !== null && typeof __plugin.httpProxy !== "function") {
    __plugin.httpProxy = function () {
      throw new Error("内嵌引擎不支持 __plugin.httpProxy：只有 runtime: nodejs 的插件能自起 HTTP 服务");
    };
  }
})();`); err != nil {
		return fmt.Errorf("注入 __plugin.httpProxy 拒绝桩: %w", err)
	}
	return nil
}

// ensureActions 在 bundle 执行后兜底补齐 __plugin.actions（正常路径里
// __plugin 是宿主注入的注册表，bundle 顶层往上面登记；IIFE 全局名是
// __plugin_exports，不会覆盖它）。
func (Goja) ensureActions(vm VM) error {
	g, ok := vm.(gojaVM)
	if !ok {
		return errors.New("engine: VM 类型不匹配")
	}
	lockEval()
	defer unlockEval()
	_, err := g.r.RunString(`
(function () {
  if (typeof __plugin !== "object" || __plugin === null) { __plugin = {}; }
  if (typeof __plugin.actions !== "object" || __plugin.actions === null) { __plugin.actions = {}; }
})();`)
	return err
}

// HasAction 报告插件是否登记了某动作（宿主路由分派用）。
func (Goja) HasAction(vm VM, action string) bool {
	g, ok := vm.(gojaVM)
	if !ok {
		return false
	}
	lockEval()
	defer unlockEval()
	v, err := g.r.RunString(fmt.Sprintf(`typeof __plugin.actions[%q] === "function"`, action))
	if err != nil {
		return false
	}
	return v.Export() == true
}

// callOnInit 调用插件导出的 onInit(ctx)，带超时；返回后动作应已登记。
// 顶层 await 由构建器包掉，onInit 是同步返回（可以是 async 函数——then 回调
// 在 Drain 里跑）。
func (g Goja) callOnInit(vm VM, timeout time.Duration) error {
	if _, ok := vm.(gojaVM); !ok {
		return errors.New("engine: VM 类型不匹配")
	}
	g.ClearInterrupt(vm)
	done := make(chan error, 1)
	go func() {
		// onInit 可以是 __plugin_exports.onInit（entry 导出）、__plugin.onInit
		//（顶层直接登记）或全局 onInit；都没有视为无初始化。
		expr := `(typeof __plugin_exports !== "undefined" && typeof __plugin_exports.onInit === "function")
			? __plugin_exports.onInit(ctx)
			: (typeof __plugin.onInit === "function") ? __plugin.onInit(ctx)
			: (typeof onInit === "function") ? onInit(ctx) : undefined`
		res, err := Goja{}.eval(vm, expr)
		if err == nil {
			err = Goja{}.Drain(vm) // async onInit 的微任务在这里跑完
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
			return fmt.Errorf("onInit 失败: %w", err)
		}
		return nil
	case <-timer.C:
		g.Interrupt(vm)
		<-done
		return fmt.Errorf("onInit 超时（%s）", timeout)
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
