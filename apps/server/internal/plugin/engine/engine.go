// Package engine 是内嵌引擎的适配层：Compile / NewVM / Drain / Interrupt / Close / Name。
//
// 这是「插件对引擎无感」的落地点：*goja.Runtime、*goja.Value 等具体引擎类型
// 不得越过本包边界（plugins.md 第 3 / 8.1 节）。当前唯一实现是 goja；
// 换 quickjs-go 只加一个子实现，调用方与插件都不改。
//
// 超时用 Interrupt + wall-clock deadline。goja 没有内存硬上限，接受这一风险，
// 靠 payload 上限、调用超时与「插件只装可信来源」控制；SetMemoryLimit 返回
// ErrUnsupported，将来换实现即可生效。
package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/dop251/goja"
)

// ErrUnsupported 是可选能力（如内存上限）在当前实现下不可用的哨兵。
var ErrUnsupported = errors.New("engine: 当前实现不支持该能力")

// errNotString 是「动作结果不是 JSON 字符串」的哨兵文案（loose 判定用它比对）。
const errNotString = "engine: 动作结果必须是 JSON 字符串"

// Program 是引擎私有的编译产物。
type Program interface{ program() }

// VM 是一个执行体实例。
type VM interface{ vm() }

// Engine 是内嵌引擎适配接口（形状见 plugins.md 8.1 节）。
type Engine interface {
	Compile(name string, src []byte) (Program, error)
	NewVM(p Program) (VM, error)
	Drain(vm VM) error // 微任务 / 计时器泵
	Interrupt(vm VM)   // 超时中断
	Close(vm VM)
	Name() string // 仅供日志与健康检查
	SetMemoryLimit(vm VM, limit int64) error
}

// Goja 是 goja 实现。零值可用。
type Goja struct{}

// New 返回 goja 实现。
func New() Engine { return Goja{} }

// Name 供日志字段 engine 使用。
func (Goja) Name() string { return "goja" }

type gojaProgram struct{ p *goja.Program }

func (gojaProgram) program() {}

type gojaVM struct {
	r    *goja.Runtime
	prog *goja.Program
}

func (gojaVM) vm() {}

// Compile 编译源码。name 进错误信息与栈，src 是 bundle 后的 IIFE。
func (Goja) Compile(name string, src []byte) (Program, error) {
	p, err := goja.Compile(name, string(src), false)
	if err != nil {
		return nil, fmt.Errorf("engine: 编译失败: %w", err)
	}
	return gojaProgram{p: p}, nil
}

// NewVM 新建执行体（不执行 Program；执行由 runVM 在注入之后做——插件 bundle
// 顶层就引用 __plugin，注入必须先于执行）。
func (Goja) NewVM(p Program) (VM, error) {
	gp, ok := p.(gojaProgram)
	if !ok {
		return nil, errors.New("engine: Program 类型不匹配")
	}
	return gojaVM{r: goja.New(), prog: gp.p}, nil
}

// runVM 在 VM 上执行 Program（注入完成后调用）。
func (Goja) runVM(vm VM) error {
	g, ok := vm.(gojaVM)
	if !ok {
		return errors.New("engine: VM 类型不匹配")
	}
	if _, err := g.r.RunProgram(g.prog); err != nil {
		return fmt.Errorf("engine: 初始化执行失败: %w", err)
	}
	return nil
}

// Drain 泵微任务。goja 的 job 队列在顶层调用返回（leave）时推进：
// resolve 发生后必须再进一次顶层执行，插件侧的 then 回调才跑。
// 这里用一次空脚本触发。
func (Goja) Drain(vm VM) error {
	g, ok := vm.(gojaVM)
	if !ok {
		return errors.New("engine: VM 类型不匹配")
	}
	lockEval()
	defer unlockEval()
	if _, err := g.r.RunString(";"); err != nil {
		return fmt.Errorf("engine: 微任务泵失败: %w", err)
	}
	return nil
}

// Interrupt 中断执行体当前调用，用于超时。
func (Goja) Interrupt(vm VM) {
	g, ok := vm.(gojaVM)
	if !ok {
		return
	}
	g.r.Interrupt(errors.New("engine: 执行被中断"))
}

// ClearInterrupt 清除一次中断标记：goja 的 Interrupt 是一次性闸门，
// 中断后必须复位，否则执行体的下一次合法调用会被立刻打断。
func (Goja) ClearInterrupt(vm VM) {
	g, ok := vm.(gojaVM)
	if !ok {
		return
	}
	g.r.ClearInterrupt()
}

// Close 销毁执行体。goja 没有显式 Close，交给 GC；接口留位。
func (Goja) Close(VM) {}

// SetMemoryLimit 是可选能力：goja 没有内存硬上限，返回 ErrUnsupported
// （plugins.md 8.1 节明确接受这一风险，将来换实现即可生效）。
func (Goja) SetMemoryLimit(VM, int64) error { return ErrUnsupported }

// eval 在 VM 里求值表达式。供包内调用；锁见 evalLock。
func (Goja) eval(vm VM, expr string) (EvalResult, error) {
	g, ok := vm.(gojaVM)
	if !ok {
		return EvalResult{}, errors.New("engine: VM 类型不匹配")
	}
	lockEval()
	defer unlockEval()
	v, err := g.r.RunString(expr)
	if err != nil {
		return EvalResult{}, fmt.Errorf("engine: %w", err)
	}
	return EvalResult{v: &evalValue{raw: v}}, nil
}

// evalJSONString 把求值结果取成 JSON 字符串；Promise 需先被 Drain 泵完。
func (Goja) evalJSONString(vm VM, res EvalResult) (string, error) {
	g, ok := vm.(gojaVM)
	if !ok || g.r == nil {
		return "", errors.New("engine: VM 类型不匹配")
	}
	v, ok := res.v.raw.(goja.Value)
	if !ok {
		return "", errors.New("engine: 结果类型不匹配")
	}
	// 统一路径：如果值是 Promise（async 动作），等它 settle。
	if p, isP := v.Export().(*goja.Promise); isP {
		lockEval()
		r := p.Result()
		unlockEval()
		if goja.IsNull(r) || goja.IsUndefined(r) {
			return "", errors.New("engine: promise 未 settle")
		}
		if s, isStr := r.Export().(string); isStr {
			return s, nil
		}
		if e, isErr := r.Export().(error); isErr {
			return "", fmt.Errorf("engine: promise 拒绝: %w", e)
		}
		return "", fmt.Errorf("engine: promise 结果不是字符串: %v", r.Export())
	}
	if s, isStr := v.Export().(string); isStr {
		return s, nil
	}
	return "", errors.New(errNotString)
}

// evalLock 防止并发求值踩 goja 单线程运行时（Runtime.Invoke 已有一把锁，
// 这里是引擎级兜底）。
var evalLock sync.Mutex

func lockEval()   { evalLock.Lock() }
func unlockEval() { evalLock.Unlock() }

// EvalResult 是一次求值的抽象结果。
type EvalResult struct{ v *evalValue }

// evalValue 持有具体引擎的值，不越过本包。
type evalValue struct{ raw any }

// RuntimeOptions 是初始化插件执行体时注入的宿主能力。
type RuntimeOptions struct {
	// Name / Version 进 ctx（ctx.name / ctx.version）与 console 前缀、日志字段。
	Name    string
	Version string
	// Permissions 原样透给 ctx.call 的守门函数（动作调用守门只看 permissions）。
	Permissions []string
	// Call 执行一次动作调用：payload/结果都是 JSON 字符串。
	// 返回的 error 文案直接进插件（如 "unknown action: x"）。
	Call func(action string, payloadJSON string) (resultJSON string, err error)
	// Log 宿主日志器，插件 console 走它（带 [plugin:<name>] 前缀）。
	Log interface {
		Debug(msg string, args ...any)
		Info(msg string, args ...any)
		Warn(msg string, args ...any)
		Error(msg string, args ...any)
	}
}

// InitRuntime 编译 bundle、新建 VM、注入 ctx（console / 计时器桩 / __plugin.call），
// 调 onStart(ctx) 完成初始化，返回可直接 InvokeHTTP 的执行体。initTimeout 到点
// 视为启动失败（加载失败分支由调用方落状态）。
func InitRuntime(eng Engine, bundle []byte, opts RuntimeOptions, initTimeout time.Duration) (*Runtime, error) {
	prog, err := eng.Compile(opts.Name, bundle)
	if err != nil {
		return nil, err
	}
	vm, err := eng.NewVM(prog)
	if err != nil {
		return nil, err
	}
	g, ok := eng.(Goja)
	if !ok {
		return nil, errors.New("engine: 未知引擎实现")
	}
	rt := &Runtime{eng: eng, vm: vm, name: opts.Name}
	// 注入先于执行：bundle 顶层就引用 __plugin / console。
	if err := g.injectCtx(vm, opts); err != nil {
		return nil, err
	}
	if err := g.runVM(vm); err != nil {
		eng.Close(vm)
		return nil, err
	}
	if err := g.callOnInit(vm, initTimeout); err != nil {
		eng.Close(vm)
		return nil, err
	}
	return rt, nil
}

// Runtime 是一个已初始化的 default 插件执行体（宿主侧视图）。
// 所有进入 goja 的调用都持 rt.mu：goja 运行时不是线程安全的。
type Runtime struct {
	eng  Engine
	vm   VM
	name string
	mu   sync.Mutex
}

// Name 返回插件名（日志 / 健康检查用）。
func (rt *Runtime) Name() string { return rt.name }

// HTTPProxyRoute 是插件声明的路由级反代表项（definePlugin 里
// app.router.httpProxy(route, target) 的注册序）。
type HTTPProxyRoute struct {
	// Route 是插件内相对路径（可含 {param} 段）。
	Route string
	// Target 是转发目标（http/https，可能省略端口 = 拨号时按 80/443 补默认）。
	Target string
}

// DeclaredHTTPProxies 读取插件 setup 内 app.router.httpProxy(route, target)
// 声明的反代路由表（definePlugin 挂在 CompiledPlugin 的 __httpProxies 访问器
// 上；setup 在 init 期已执行，声明在此可见）。按注册顺序返回；未声明返回 nil。
// 仅供宿主装载期调用一次。
func (rt *Runtime) DeclaredHTTPProxies() []HTTPProxyRoute {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	g, ok := rt.eng.(Goja)
	if !ok {
		return nil
	}
	res, err := g.eval(rt.vm, `(function () {
  var p = (typeof __plugin === "object" && __plugin !== null && __plugin.compiled) ? __plugin.compiled : null;
  var arr = (p && typeof p.__httpProxies === "function") ? p.__httpProxies() : [];
  if (!arr || typeof arr.length !== "number") return "[]";
  var out = [];
  for (var i = 0; i < arr.length; i++) {
    var e = arr[i];
    if (e && typeof e.route === "string" && typeof e.target === "string") {
      out.push({ route: e.route, target: e.target });
    }
  }
  return JSON.stringify(out);
})()`)
	if err != nil {
		return nil
	}
	s, err := g.evalJSONString(rt.vm, res)
	if err != nil {
		return nil
	}
	var routes []HTTPProxyRoute
	if err := json.Unmarshal([]byte(s), &routes); err != nil {
		slog.Warn("插件反代路由表解析失败", "plugin", rt.name, "err", err)
		return nil
	}
	return routes
}

// StopTimeout 是 Close 时调 onStop 的默认预算（plugins.md 第 5 节 deinit 10s）。
const StopTimeout = 10 * time.Second

// Close 销毁执行体：先调 onStop()（最多 StopTimeout，失败只 warn 不阻塞销毁），
// 再交引擎销毁。调用方必须保证没有并发 InvokeHTTP 在跑（宿主 killSide 都在锁外）。
func (rt *Runtime) Close() {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	g, ok := rt.eng.(Goja)
	if ok {
		if err := g.callOnStop(rt.vm, StopTimeout); err != nil {
			slog.Warn("插件 onStop 失败", "plugin", rt.name, "err", err)
		}
	}
	rt.eng.Close(rt.vm)
}

// InvokeHTTP 调用插件的 onRequest(reqJSON) -> 响应帧（可 async）。
//
// reqJSON 是宿主组装的 HTTP 请求 JSON 字符串（形状见 plugins.md「HTTP 过桥协议」）；
// 返回值是响应帧 <status> \x1f <enc> \x1f <headersJSON> \x1f [body]：enc=t 时
// body 是帧第 4 段（rawBody 恒 nil）；enc=bin 时帧第 4 段恒空，真实字节经 glue
// 挂在 __plugin.__res 的 Uint8Array 二次导出进 rawBody。超时用 wall-clock +
// Interrupt；中断后 ClearInterrupt 复位闸门。错误文案不外泄栈细节（对外折叠由
// host 做），帧合法性校验也在 host。
func (rt *Runtime) InvokeHTTP(ctx context.Context, reqJSON string) (frame string, rawBody []byte, err error) {
	rt.mu.Lock()
	defer rt.mu.Unlock()

	g, ok := rt.eng.(Goja)
	if !ok {
		return "", nil, errors.New("engine: 未知引擎实现")
	}
	g.ClearInterrupt(rt.vm)
	// 请求入口查找：CompiledPlugin（callOnInit 时已挂到 __plugin.compiled，若
	// definePlugin 的 default 导出被识别）一级，其次约定导出链 onRequest：
	// __plugin_exports（entry 导出）、__plugin（顶层登记）、全局函数。返回值经
	// norm 归一化为响应帧：SDK 的 handler 返回 Response 对象（body 为
	// string / Uint8Array / ArrayBuffer），非对象返回一律 undefined（宿主折叠
	// 500，不再接受手写 JSON 字符串）；async（Promise）在 then 里做同一归一化，
	// 微任务由下方 Drain 泵完。
	//
	// norm 要点（响应路径帧化协议 v3）：
	//   - ArrayBuffer 在 glue 统一归一为 Uint8Array（goja 对 ArrayBuffer 的
	//     Export 产出 goja.ArrayBuffer 结构体而非 []byte，Go 侧只做单一断言）；
	//   - 文本 body 显式 String() 归一 + null 兜底（防 "undefined" 字面量与
	//     "[object Object]"）；
	//   - __plugin.__res 仅 bin 路径挂载（文本请求零全局引用，免二次置空）；
	//   - Object.assign / == null：全函数 ES5 风格（对象展开是 ES2018，?? 不被
	//     旧 goja 支持）。
	expr := fmt.Sprintf(`(function (req) {
  function norm(x) {
    if (x == null || typeof x !== "object") return undefined;
    if (typeof x.file === "string" && x.file !== "") {
      // 文件引用：路径进帧第 4 段，字节不进沙箱（宿主按插件目录读盘直写）。
      // headersJSON 的转义保证路径里的控制字符不可能破坏帧边界。
      return (x.status || 200) + "\x1f" + "file" + "\x1f"
           + JSON.stringify(x.headers || {}) + "\x1f" + x.file;
    }
    if (x.body instanceof ArrayBuffer) x = Object.assign({}, x, { body: new Uint8Array(x.body) });
    var bin = x.body instanceof Uint8Array;
    var body = bin ? "" : String(x.body == null ? "" : x.body);
    if (bin) __plugin.__res = x;
    return (x.status || 200) + "\x1f" + (bin ? "bin" : "t") + "\x1f"
         + JSON.stringify(x.headers || {}) + "\x1f" + body;
  }
  var p = (typeof __plugin !== "undefined" && __plugin.compiled) ? __plugin.compiled : null;
  if (p !== null) {
    var r = p.dispatch(req);
    return (r && typeof r.then === "function") ? r.then(norm) : norm(r);
  }
  var f = (typeof __plugin_exports !== "undefined" && typeof __plugin_exports.onRequest === "function")
    ? __plugin_exports.onRequest
    : (typeof __plugin.onRequest === "function") ? __plugin.onRequest
    : (typeof onRequest === "function") ? onRequest : null;
  if (f === null) return undefined;
  var r = f(req);
  return (r && typeof r.then === "function") ? r.then(norm) : norm(r);
})(%s)`, reqJSON)

	type outcome struct {
		frame   string
		rawBody []byte
		err     error
	}
	done := make(chan outcome, 1)
	go func() {
		res, err := g.eval(rt.vm, expr)
		if err == nil {
			err = g.Drain(rt.vm) // async onRequest 的微任务在这里跑完
		}
		if err == nil {
			var s string
			s, err = g.evalJSONString(rt.vm, res)
			if err != nil && err.Error() == errNotString {
				err = errors.New("插件未实现 onRequest")
			}
			if err == nil && frameEnc(s) == "bin" {
				// bin 路径：导出 glue 挂在 __plugin.__res 的字节体（导出后函数内
				// 立即置空——内存即释，不驻留到下次请求）。
				var b []byte
				b, err = g.exportBinBody(rt.vm)
				done <- outcome{frame: s, rawBody: b, err: err}
				return
			}
			done <- outcome{frame: s, err: err}
			return
		}
		done <- outcome{err: err}
	}()

	select {
	case o := <-done:
		return o.frame, o.rawBody, o.err
	case <-ctx.Done():
		g.Interrupt(rt.vm)
		<-done // 回收 goroutine
		return "", nil, ctx.Err()
	}
}

// frameEnc 取响应帧第 2 段 enc（"t" / "bin"）；帧不合法返回空串——engine 只用它
// 判断是否需要二次导出字节体，帧合法性校验由 host 做。
func frameEnc(frame string) string {
	_, rest, ok := strings.Cut(frame, "\x1f")
	if !ok {
		return ""
	}
	enc, _, _ := strings.Cut(rest, "\x1f")
	return enc
}

// exportBinBody 导出 bin 路径响应体：glue 的 norm 已把原始响应对象挂在
// __plugin.__res，这里取其 body（Uint8Array）Export 为 []byte 并立刻置空
// __plugin.__res（内存即释）。goja 对 Uint8Array 的 Export 产出共享底层存储的
// []byte（spike 证实，宿主侧只读使用，不得再改写）；ArrayBuffer 分支为防御
// （glue 已归一，正常不触达）。
func (Goja) exportBinBody(vm VM) ([]byte, error) {
	if _, ok := vm.(gojaVM); !ok {
		return nil, errors.New("engine: VM 类型不匹配")
	}
	res, err := Goja{}.eval(vm, `(function () {
  var x = (typeof __plugin === "object" && __plugin !== null) ? __plugin.__res : null;
  __plugin.__res = null;
  return (x == null) ? null : x.body;
})()`)
	if err != nil {
		return nil, fmt.Errorf("engine: 导出二进制响应体: %w", err)
	}
	v, ok := res.v.raw.(goja.Value)
	if !ok {
		return nil, errors.New("engine: 结果类型不匹配")
	}
	switch b := v.Export().(type) {
	case []byte:
		return b, nil
	case goja.ArrayBuffer:
		return b.Bytes(), nil
	}
	return nil, errors.New("engine: 二进制响应体不是 Uint8Array")
}

// 接口断言：实现漂移在编译期报错。
var _ Engine = Goja{}
