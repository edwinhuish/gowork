// Package engine 是内嵌引擎的适配层：Compile / NewVM / Drain / Interrupt / Close / Name。
//
// 这是「插件对引擎无感」的落地点：具体引擎类型（*qjs.VM 等）不得越过本包
// 边界（plugins.md 第 3 / 8.1 节）。当前唯一实现是子包 quickjs（阶段 1 自本包
// 下移）；换引擎只加一个子实现并在注册表登记，调用方与插件都不改。
//
// 超时用 Interrupt + wall-clock deadline。内存用 quickjs 的 SetMemoryLimit
// 硬上限（见子包实现），靠 payload 上限、调用超时与「插件只装可信来源」兜底。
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
)

// ErrNotString 是「动作结果不是 JSON 字符串」的哨兵文案（loose 判定用它比对）。
const ErrNotString = "engine: 动作结果必须是 JSON 字符串"

// Program 是引擎私有的编译产物（导出的标记方法供实现子包打标；具体类型
// 不越过本包边界）。
type Program interface{ IsProgram() }

// VM 是一个执行体实例。
type VM interface{ IsVM() }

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

// impl 是实现侧的内部能力接口：InitRuntime / InvokeHTTP 等包内流程只经它调用，
// 不引用任何具体引擎实现（实现在子包实现全部方法）。方法名导出是因为
// Go 不允许跨包满足非导出接口方法（实现在子包），对外不可见由 internal 路径保证。
type impl interface {
	InjectCtx(vm VM, opts RuntimeOptions) error
	RunVM(vm VM) error
	CallOnInit(vm VM, timeout time.Duration) error
	CallOnStop(vm VM, timeout time.Duration) error
	Eval(vm VM, expr string) (EvalResult, error)
	EvalJSONString(vm VM, res EvalResult) (string, error)
	EvalJSONStringLoose(vm VM, res EvalResult) (string, error)
	ExportBinBody(vm VM) ([]byte, error)
	ClearInterrupt(vm VM)
	// Drain / Interrupt 复用 Engine 接口的同名方法。
	Engine
}

// registry 是引擎实现注册表：实现子包各自 init 时 Register 自己的工厂，New
// 返回唯一激活实现。注册制避免 engine → 实现子包的 import cycle（实现子包需要
// 引用本包类型）。
var registry = map[string]func() Engine{}

// Register 登记一个引擎实现工厂（实现子包 init 时调用；重复登记视为缺陷）。
func Register(name string, f func() Engine) {
	if _, dup := registry[name]; dup {
		panic("engine: 引擎实现重复注册: " + name)
	}
	registry[name] = f
}

// New 返回当前引擎实现；实现子包未被 import 时 panic——宿主入口必须以
// blank import 拉起实现。当前注册表里只有 quickjs 一个实现。
func New() Engine {
	f, ok := registry["quickjs"]
	if !ok {
		panic("engine: 无可用引擎实现 quickjs（缺实现子包的 blank import）")
	}
	return f()
}

// EvalResult 是一次求值的抽象结果（raw 是具体引擎的内部值，只在实现包内解出）。
type EvalResult struct{ Raw any }

// NewEvalResult 由实现包用具体引擎值构造 EvalResult。
func NewEvalResult(raw any) EvalResult { return EvalResult{Raw: raw} }

// RuntimeOptions 是初始化插件执行体时注入的宿主能力。
type RuntimeOptions struct {
	// Name / Version 进 ctx（ctx.name / ctx.version）与 console 前缀、日志字段。
	Name    string
	Version string
	// Permissions 原样透给能力方法通道（__plugin.call）的守门函数（动作调用
	// 守门只看 permissions）。
	Permissions []string
	// CapabilitiesJSON 是宿主按 manifest permissions 过滤后的能力授权清单
	// JSON（capabilities.GrantedJSON 产出；空按 "[]" 处理）。注入为全局
	// __capabilities，SDK 在运行期据此挂载 app/ctx/lctx 的能力命名空间。
	CapabilitiesJSON string
	// Call 执行一次动作调用：payload/结果都是 JSON 字符串。
	// 返回的 error 文案直接进插件（如 "unknown action: x"）。
	Call func(action string, payloadJSON string) (resultJSON string, err error)
	// MemLimit 是本执行体的内存硬上限（字节）；>0 时 InitRuntime 在新建 VM 后
	// 立即 SetMemoryLimit（失败即装载失败）。0 = 不设限（宿主侧默认给 64MB，
	// 见 host.Config.MemLimit——这里留 0 值以便引擎子包单测不经宿主直接用）。
	MemLimit int64
	// Log 宿主日志器，插件 console 走它（带 [plugin:<name>] 前缀）。
	Log interface {
		Debug(msg string, args ...any)
		Info(msg string, args ...any)
		Warn(msg string, args ...any)
		Error(msg string, args ...any)
	}
}

// InitRuntime 编译 bundle、新建 VM、注入 ctx（console / 计时器桩 / __plugin.call
// / __capabilities），调 onStart(ctx) 完成初始化，返回可直接 InvokeHTTP 的执行体。
// opts.MemLimit > 0 时新建 VM 后立即设内存硬上限（超限分配直接失败，OOM 表现
// 与插件 bug 相同：装载 / 请求失败，不击穿宿主进程）。initTimeout 到点视为
// 启动失败（加载失败分支由调用方落状态）。
func InitRuntime(eng Engine, bundle []byte, opts RuntimeOptions, initTimeout time.Duration) (*Runtime, error) {
	prog, err := eng.Compile(opts.Name, bundle)
	if err != nil {
		return nil, err
	}
	vm, err := eng.NewVM(prog)
	if err != nil {
		return nil, err
	}
	g, ok := eng.(impl)
	if !ok {
		return nil, errors.New("engine: 未知引擎实现")
	}
	if opts.MemLimit > 0 {
		if err := eng.SetMemoryLimit(vm, opts.MemLimit); err != nil {
			eng.Close(vm)
			return nil, fmt.Errorf("设置内存上限失败: %w", err)
		}
	}
	rt := &Runtime{eng: eng, vm: vm, name: opts.Name}
	// 注入先于执行：bundle 顶层就引用 __plugin / console。
	if err := g.InjectCtx(vm, opts); err != nil {
		return nil, err
	}
	if err := g.RunVM(vm); err != nil {
		eng.Close(vm)
		return nil, err
	}
	if err := g.CallOnInit(vm, initTimeout); err != nil {
		eng.Close(vm)
		return nil, err
	}
	return rt, nil
}

// Runtime 是一个已初始化的 default 插件执行体（宿主侧视图）。
// 所有进入引擎的调用都持 rt.mu：引擎运行时不是线程安全的。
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
	g, ok := rt.eng.(impl)
	if !ok {
		return nil
	}
	res, err := g.Eval(rt.vm, `(function () {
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
	s, err := g.EvalJSONString(rt.vm, res)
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
	g, ok := rt.eng.(impl)
	if ok {
		if err := g.CallOnStop(rt.vm, StopTimeout); err != nil {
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

	g, ok := rt.eng.(impl)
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
	//   - ArrayBuffer 在 glue 统一归一为 Uint8Array（引擎对 ArrayBuffer 的
	//     Export 产出结构体而非 []byte，Go 侧只做单一断言）；
	//   - 文本 body 显式 String() 归一 + null 兜底（防 "undefined" 字面量与
	//     "[object Object]"）；
	//   - __plugin.__res 仅 bin 路径挂载（文本请求零全局引用，免二次置空）；
	//   - Object.assign / == null：保持 ES5 写法（QuickJS 支持 ES2023，但 glue
	//     表达式维持历史形态不动，构建目标仍是 es2020）。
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
		res, err := g.Eval(rt.vm, expr)
		if err == nil {
			err = g.Drain(rt.vm) // async onRequest 的微任务在这里跑完
		}
		if err == nil {
			var s string
			s, err = g.EvalJSONString(rt.vm, res)
			if err != nil && err.Error() == ErrNotString {
				err = errors.New("插件未实现 onRequest")
			}
			if err == nil && frameEnc(s) == "bin" {
				// bin 路径：导出 glue 挂在 __plugin.__res 的字节体（导出后函数内
				// 立即置空——内存即释，不驻留到下次请求）。
				var b []byte
				b, err = g.ExportBinBody(rt.vm)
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
