package quickjs

import (
	"fmt"
	"log/slog"

	qjs "modernc.org/quickjs"

	"example.com/app/internal/plugin/engine"
)

// injectCtx 在 QuickJS 全局注入插件侧的宿主能力（规格见 plugins.md 第 6 节）：
//
//	ctx = { name, version, permissions } —— ctx.call 已删除：能力方法由 SDK
//	  按 __capabilities 授权清单挂载为 app/ctx/lctx 的 <ns>.<method>(...)，
//	  通道语义由 __plugin.call 承担
//	__plugin.call(action, payload) -> Promise<string> —— SDK 的内部通道
//	  （__ctxCall 同步执行并返回 {ok, data, msg}，Promise 包装在 JS 侧）
//	__capabilities —— 能力授权清单 JSON（ GrantedJSON 形状；空 = "[]"）
//	console -> 宿主 slog 桥（[plugin:<name>] 前缀）
//	setTimeout / setInterval / clearTimeout / clearInterval -> 桩（句柄自增，回调不执行）
//	btoa / atob -> 纯 JS 实现
//
// **没有注入的全局就是不存在**：fetch / process / require / Buffer 都不注入
// （内置插件不使用；后续需要时按需补白名单与桥接）。
func (Engine) InjectCtx(vm engine.VM, opts engine.RuntimeOptions) error {
	g, ok := vm.(qjsVM)
	if !ok {
		return fmt.Errorf("engine: VM 类型不匹配")
	}
	name := opts.Name
	log := opts.Log
	if log == nil {
		log = slog.Default()
	}
	qv := g.vm

	// console 五级桥 slog。
	for _, lvl := range []struct {
		fn   string
		slog func(string, ...any)
	}{{"debug", log.Debug}, {"info", log.Info}, {"warn", log.Warn}, {"error", log.Error}} {
		l := lvl
		prefix := fmt.Sprintf("[plugin:%s] ", name)
		if err := qv.RegisterFunc("__console_"+lvl.fn, func(v qjs.Value) {
			s, _ := v.MarshalJSON() // MarshalJSON 走 JSONStringify：对象也可读
			_ = s
			// 直接取字符串：非字符串值退化为 Any 转换的字符串。
			anyV, err := v.Any()
			text := ""
			if err == nil {
				if str, ok := anyV.(string); ok {
					text = str
				} else {
					text = fmt.Sprint(anyV)
				}
			}
			l.slog(prefix + text)
		}, false); err != nil {
			return fmt.Errorf("注入 console: %w", err)
		}
	}
	consoleObj, err := qv.EvalValue(`({
  log: function () { var a = Array.prototype.slice.call(arguments); __console_info(a.join(" ")); },
  debug: function () { var a = Array.prototype.slice.call(arguments); __console_debug(a.join(" ")); },
  info: function () { var a = Array.prototype.slice.call(arguments); __console_info(a.join(" ")); },
  warn: function () { var a = Array.prototype.slice.call(arguments); __console_warn(a.join(" ")); },
  error: function () { var a = Array.prototype.slice.call(arguments); __console_error(a.join(" ")); },
})`, qjs.EvalGlobal)
	if err != nil {
		return fmt.Errorf("注入 console: %w", err)
	}
	defer consoleObj.Free()
	if err := setGlobal(qv, "console", consoleObj); err != nil {
		return fmt.Errorf("注入 console: %w", err)
	}

	// setTimeout / setInterval 桩：句柄自增，回调不执行（内嵌引擎没有计时器泵）。
	timerID := 0
	if err := qv.RegisterFunc("__setTimeout_stub", func() int { timerID++; return timerID }, false); err != nil {
		return fmt.Errorf("注入计时器桩: %w", err)
	}
	if err := qv.RegisterFunc("__clearTimer_stub", func() {}, false); err != nil {
		return fmt.Errorf("注入计时器桩: %w", err)
	}
	stubs, err := qv.EvalValue(`({
  setTimeout: function () { return __setTimeout_stub(); },
  setInterval: function () { return __setTimeout_stub(); },
  clearTimeout: function () { __clearTimer_stub(); },
  clearInterval: function () { __clearTimer_stub(); },
})`, qjs.EvalGlobal)
	if err != nil {
		return fmt.Errorf("注入计时器桩: %w", err)
	}
	defer stubs.Free()
	for _, n := range []string{"setTimeout", "setInterval", "clearTimeout", "clearInterval"} {
		v, err := stubs.GetPropertyValue(mustAtom(qv, n))
		if err != nil {
			return fmt.Errorf("注入计时器桩: %w", err)
		}
		err = setGlobal(qv, n, v)
		v.Free()
		if err != nil {
			return fmt.Errorf("注入计时器桩: %w", err)
		}
	}

	// btoa / atob：纯 JS 表达式（Web 标准全局，SDK 依赖）。
	if _, err := qv.Eval(btoaScript, qjs.EvalGlobal); err != nil {
		return fmt.Errorf("注入 btoa/atob: %w", err)
	}

	// __ctxCall：Go 侧只做同步调用并返回 {ok, data, msg}（struct 经 JSON 进
	// JS 对象）；Promise 与 resolve/reject 全部在 JS 侧构造——原生 Promise
	// capability 不经 unsafe，微任务由宿主 Drain 泵。
	callFn := opts.Call
	type callOutcome struct {
		Ok   bool   `json:"ok"`
		Data string `json:"data"`
		Msg  string `json:"msg"`
	}
	if err := qv.RegisterFunc("__ctxCall", func(action, payload string) callOutcome {
		if callFn == nil {
			// 宿主没有动作注册表（如纯 HTTP 插件场景）：按未知动作拒绝。
			return callOutcome{Msg: "unknown action: " + action}
		}
		res, err := callFn(action, payload)
		if err != nil {
			return callOutcome{Msg: err.Error()}
		}
		return callOutcome{Ok: true, Data: res}
	}, false); err != nil {
		return fmt.Errorf("注入 __ctxCall: %w", err)
	}
	// 全局串先写：ctxObj 表达式里引用 __ctx_name 等。
	for n, s := range map[string]string{
		"__ctx_name":        opts.Name,
		"__ctx_version":     opts.Version,
		"__ctx_permissions": jsonString(opts.Permissions),
	} {
		if err := setGlobalString(qv, n, s); err != nil {
			return fmt.Errorf("注入 ctx: %w", err)
		}
	}
	// ctx 对象只有静态身份字段：ctx.call 已删除（字符串 action 入参靠猜，由
	// 能力命名空间取代），能力方法由 SDK 按 __capabilities 挂载。
	ctxObj, err := qv.EvalValue(`({
  name: __ctx_name,
  version: __ctx_version,
  permissions: JSON.parse(__ctx_permissions),
})`, qjs.EvalGlobal)
	if err != nil {
		return fmt.Errorf("注入 ctx: %w", err)
	}
	defer ctxObj.Free()
	if err := setGlobal(qv, "ctx", ctxObj); err != nil {
		return fmt.Errorf("注入 ctx: %w", err)
	}

	// __plugin：模块级入口调用宿主动作的入口；compiled / __res 由 engine 层
	// 表达式动态读写。call 包装成独立函数 __pluginCall 再组对象（ctx 上已无
	// call 可复用），Promise 语义是 SDK 内部通道的依赖，必须保留。
	pluginObj, err := qv.EvalValue(`({
  call: function __pluginCall(action, payload) {
    if (arguments.length < 2) throw new TypeError("__plugin.call 需要 (action, payload) 两个参数");
    return new Promise(function (resolve, reject) {
      var o = __ctxCall(String(action), String(payload));
      if (o && o.ok) resolve(o.data); else reject(new Error(o.msg));
    });
  },
})`, qjs.EvalGlobal)
	if err != nil {
		return fmt.Errorf("注入 __plugin: %w", err)
	}
	defer pluginObj.Free()
	if err := setGlobal(qv, "__plugin", pluginObj); err != nil {
		return fmt.Errorf("注入 __plugin: %w", err)
	}

	// __capabilities：能力授权清单 JSON（GrantedJSON 形状；空清单 "[]"）。
	// SDK 在运行期解析它，把已授权能力挂载为 app/ctx/lctx 的 <ns>.<method>。
	caps := opts.CapabilitiesJSON
	if caps == "" {
		caps = "[]"
	}
	if err := setGlobalString(qv, "__capabilities", caps); err != nil {
		return fmt.Errorf("注入 __capabilities: %w", err)
	}
	return nil
}

// setGlobal 把 Value 挂到全局（val 引用计数已由调用方管理；这里 dup 一次归全局）。
func setGlobal(qv *qjs.VM, name string, val qjs.Value) error {
	atom, err := qv.NewAtom(name)
	if err != nil {
		return err
	}
	return qv.SetPropertyValue(qv.GlobalObject(), atom, val)
}

// setGlobalString 写一个全局字符串。
func setGlobalString(qv *qjs.VM, name, s string) error {
	v, err := qv.NewString(s)
	if err != nil {
		return err
	}
	defer v.Free()
	return setGlobal(qv, name, v)
}

func mustAtom(qv *qjs.VM, name string) qjs.Atom {
	a, err := qv.NewAtom(name)
	if err != nil {
		panic("engine: OOM in atom: " + err.Error())
	}
	return a
}

func jsonString(ss []string) string {
	out := "["
	for i, s := range ss {
		if i > 0 {
			out += ","
		}
		out += `"` + s + `"`
	}
	return out + "]"
}

// btoaScript 的 btoa / atob 纯 JS 实现（ES5，QuickJS 兼容）。
const btoaScript = `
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
`
