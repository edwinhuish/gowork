package quickjs

import (
	"errors"
	"fmt"
	"time"
	"unsafe"

	libc "modernc.org/libc"
	lib "modernc.org/libquickjs"
	qjs "modernc.org/quickjs"

	"example.com/app/internal/plugin/engine"
)

// lib 层 tag / 状态常量（值语义只读对照；unsafe 绑定集中在 pump.go）。
const (
	libTagString     = lib.EJS_TAG_STRING
	libTagStringRope = lib.EJS_TAG_STRING_ROPE
	libTagObject     = lib.EJS_TAG_OBJECT
	libStatePending  = int32(lib.EJS_PROMISE_PENDING)
)

// Eval 在 VM 里求值表达式，结果封进 EvalResult（Raw 是 *qjs.Value 包装的
// 引用计数值；engine 包流程保证随后经 EvalJSONString 解出并释放）。锁见 evalLock。
func (e Engine) Eval(vm engine.VM, expr string) (engine.EvalResult, error) {
	lockEval()
	defer unlockEval()
	return e.evalLocked(vm, expr)
}

func (e Engine) evalLocked(vm engine.VM, expr string) (engine.EvalResult, error) {
	g, ok := vm.(qjsVM)
	if !ok {
		return engine.EvalResult{}, errors.New("engine: VM 类型不匹配")
	}
	v, err := g.vm.EvalValue(expr, qjs.EvalGlobal)
	if err != nil {
		return engine.EvalResult{}, fmt.Errorf("engine: %w", err)
	}
	return engine.NewEvalResult(&valHandle{v: v}), nil
}

// valHandle 持有一个引用计数的 JS 值，EvalJSONString 用后释放。
type valHandle struct {
	v qjs.Value
}

// Drain 泵微任务队列（quickjs 的 job 队列：resolve/reject 之后 then 回调排进
// 队列，必须由宿主显式执行；quickjs 走 lib 层 job 泵）。
func (e Engine) Drain(vm engine.VM) error {
	lockEval()
	defer unlockEval()
	return e.drainLocked(vm)
}

func (e Engine) drainLocked(vm engine.VM) error {
	g, ok := vm.(qjsVM)
	if !ok {
		return errors.New("engine: VM 类型不匹配")
	}
	tls, ctx := vmHandles(g.vm)
	return pumpJobs(tls, ctx)
}

// EvalJSONString 把求值结果取成字符串；结果若是 Promise 需先被 Drain 泵完
// （未 settle 按错误处理）。非字符串返回 engine.ErrNotString。
func (e Engine) EvalJSONString(vm engine.VM, res engine.EvalResult) (string, error) {
	lockEval()
	defer unlockEval()
	return e.evalJSONStringLocked(vm, res, false)
}

// EvalJSONStringLoose 取值但接受 undefined / null / Promise-of-undefined
// （onInit 可以不返回东西）。
func (e Engine) EvalJSONStringLoose(vm engine.VM, res engine.EvalResult) (string, error) {
	lockEval()
	defer unlockEval()
	return e.evalJSONStringLocked(vm, res, true)
}

func (e Engine) evalJSONStringLocked(vm engine.VM, res engine.EvalResult, loose bool) (string, error) {
	g, ok := vm.(qjsVM)
	if !ok {
		return "", errors.New("engine: VM 类型不匹配")
	}
	h, ok := res.Raw.(*valHandle)
	if !ok {
		return "", errors.New("engine: 结果类型不匹配")
	}
	defer h.v.Free()

	tls, ctx := vmHandles(g.vm)
	pv := rawValue(&h.v)
	if isPromiseObject(pv) {
		if st := promiseState(tls, ctx, pv); st == libStatePending {
			return "", errors.New("engine: promise 未 settle")
		}
		rv := promiseResultValue(tls, ctx, pv)
		defer freeValue(tls, ctx, rv)
		pv = rv
	}
	if t := int32(pv.Ftag); t == libTagString || t == libTagStringRope {
		p := lib.XToCString(tls, ctx, pv)
		defer lib.XJS_FreeCString(tls, ctx, p)
		return libc.GoString(p), nil
	}
	if loose {
		return "", nil
	}
	return "", errors.New(engine.ErrNotString)
}

// ExportBinBody 导出 bin 路径响应体：glue 的 norm 已把原始响应对象挂在
// __plugin.__res，这里取其 body（Uint8Array / ArrayBuffer）按视图导出字节，
// 并立刻置空 __plugin.__res（内存即释）。返回切片指向引擎
// 内部存储，宿主侧只读，不得改写或长期持有。
func (e Engine) ExportBinBody(vm engine.VM) ([]byte, error) {
	lockEval()
	defer unlockEval()
	g, ok := vm.(qjsVM)
	if !ok {
		return nil, errors.New("engine: VM 类型不匹配")
	}
	res, err := e.evalLocked(vm, `(function () {
  var x = (typeof __plugin === "object" && __plugin !== null) ? __plugin.__res : null;
  __plugin.__res = null;
  return (x == null) ? null : x.body;
})()`)
	if err != nil {
		return nil, fmt.Errorf("engine: 导出二进制响应体: %w", err)
	}
	h, ok := res.Raw.(*valHandle)
	if !ok {
		return nil, errors.New("engine: 结果类型不匹配")
	}
	defer h.v.Free()

	tls, ctx := vmHandles(g.vm)
	pv := rawValue(&h.v)
	if int32(pv.Ftag) == libTagObject {
		if b, ok := typedArrayBytes(tls, ctx, pv); ok {
			return b, nil
		}
		// ArrayBuffer 本体：class=ARRAY_BUFFER(19)。ccgo 版的 TJSArrayBuffer
		// data 指针直接存在对象 Fu 区（偏移 48 起：typed array 布局，此处
		// link+home 后即 data），byte_length 在偏移 64（data 后 8 字节的低位）。
		obj := *(*uintptr)(unsafe.Pointer(&pv))
		if objClassID(obj) == uint32(lib.EJS_CLASS_ARRAY_BUFFER) {
			data := *(*uintptr)(ptrOf(obj + 48))
			byteLen := *(*int32)(ptrOf(obj + 64))
			if data != 0 && byteLen > 0 && byteLen <= 1<<24 {
				return sliceBytes(data, int(byteLen)), nil
			}
		}
	}
	return nil, errors.New("engine: 二进制响应体不是 Uint8Array")
}

func sliceBytes(data uintptr, n int) []byte {
	b := make([]byte, n)
	for i := 0; i < n; i++ {
		b[i] = *(*byte)(ptrOf(data + uintptr(i)))
	}
	return b
}

// CallOnInit 调用插件导出的 onStart(ctx)，带超时（查找链：
// CompiledPlugin 一级查找 → __plugin_exports.onStart → __plugin.onStart → 全局）。
func (e Engine) CallOnInit(vm engine.VM, timeout time.Duration) error {
	if _, ok := vm.(qjsVM); !ok {
		return errors.New("engine: VM 类型不匹配")
	}
	return e.callLifecycle(vm, timeout, "onStart", `(function () {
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
  var r = p.init({ basePath: ctx.basePath, pluginDir: ctx.pluginDir });
  var s = p.start();
  return (r && typeof r.then === "function") ? Promise.all([r, s]) : s;
})()`)
}

// CallOnStop 调用插件导出的 onStop()（销毁前的清理），带超时。
// 无导出视为无清理，no-op。
func (e Engine) CallOnStop(vm engine.VM, timeout time.Duration) error {
	if _, ok := vm.(qjsVM); !ok {
		return errors.New("engine: VM 类型不匹配")
	}
	return e.callLifecycle(vm, timeout, "onStop", `(function () {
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
})()`)
}

// callLifecycle 是 callOnInit / callOnStop 的公共壳：Eval + Drain + loose 取值。
// 同步执行——wrapper 的 Interrupt 会在 Eval 期间打断死循环插件（与 InvokeHTTP
// 不同，这里没有超时 goroutine 竞态：Close 与 onStop 不会并发，见 engine.Close
// 的调用约定）。
func (e Engine) callLifecycle(vm engine.VM, timeout time.Duration, label, expr string) error {
	lockEval()
	defer unlockEval()
	res, err := e.evalLocked(vm, expr)
	if err == nil {
		err = e.drainLocked(vm) // async init/start 的微任务在这里跑完
	}
	if err == nil {
		_, err = e.evalJSONStringLocked(vm, res, true)
	}
	if err != nil {
		return fmt.Errorf("%s 失败: %w", label, err)
	}
	return nil
}
