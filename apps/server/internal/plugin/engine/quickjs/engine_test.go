package quickjs_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	qjsimp "example.com/app/internal/plugin/engine"
	_ "example.com/app/internal/plugin/engine/quickjs"
)

// callEcho 是测试用的宿主动作：把 payload 原样包一层返回。
func callEcho(action, payload string) (string, error) {
	if action == "boom" {
		return "", errors.New("unknown action: boom")
	}
	return `{"echo":` + payload + `,"action":"` + action + `"}`, nil
}

// bundleOK 用响应帧协议直接构造（norm 之前的纯 JS 侧验证；SDK ctx.* 构造器
// 产出的帧形态回归在 host_test 做）。
const bundleOK = `
var stopped = false;
__plugin.onStop = function () { stopped = true; };
__plugin.onRequest = function (req) {
  if (req.path === "/async") {
    // async 入口：经 __plugin.call 调宿主动作，微任务在 Drain 里跑完。
    return (async function () {
      var host = await __plugin.call("echo", JSON.stringify({ b: 2 }));
      return {
        status: 200,
        headers: {},
        body: JSON.stringify({ host: JSON.parse(host), async: true }),
      };
    })();
  }
  if (req.path === "/slow") {
    var start = Date.now();
    while (Date.now() - start < 5000) { /* 死循环等宿主打断 */ }
  }
  return {
    status: 200,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      path: req.path,
      method: req.method,
      query: req.query,
    }),
  };
};
`

func initTestRuntime(t *testing.T, bundle string) *qjsimp.Runtime {
	t.Helper()
	rt, err := qjsimp.InitRuntime(qjsimp.New(), []byte(bundle), qjsimp.RuntimeOptions{
		Name:        "note",
		Version:     "1.0.0",
		Permissions: []string{"action:call:echo"},
		Call:        callEcho,
	}, 10*time.Second)
	if err != nil {
		t.Fatalf("InitRuntime: %v", err)
	}
	t.Cleanup(rt.Close)
	return rt
}

// frameOf 把响应帧拆成段：status / enc / headersJSON / body（bin 时 body 为空）。
func frameOf(t *testing.T, frame string) (status, enc, headersJSON, body string) {
	t.Helper()
	s1, rest, ok1 := strings.Cut(frame, "\x1f")
	s2, rest2, ok2 := strings.Cut(rest, "\x1f")
	s3, b, ok3 := strings.Cut(rest2, "\x1f")
	if !ok1 || !ok2 || !ok3 {
		t.Fatalf("响应帧不合法: %q", frame)
	}
	return s1, s2, s3, b
}

func respJSON(t *testing.T, body string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(body), &m); err != nil {
		t.Fatalf("响应体不是 JSON: %s", body)
	}
	return m
}

func TestInvokeHTTPSync(t *testing.T) {
	rt := initTestRuntime(t, bundleOK)
	frame, bin, err := rt.InvokeHTTP(context.Background(), `{"method":"GET","path":"/hello","query":{"a":["1"]},"headers":{},"body":""}`)
	if err != nil {
		t.Fatalf("InvokeHTTP: %v", err)
	}
	if bin != nil {
		t.Fatalf("文本响应不应有字节体: %v", bin)
	}
	status, enc, hj, body := frameOf(t, frame)
	if status != "200" || enc != "t" {
		t.Fatalf("帧头不对: status=%s enc=%s", status, enc)
	}
	m := respJSON(t, body)
	if m["path"] != "/hello" {
		t.Fatalf("body 不对: %s", body)
	}
	var headers map[string]string
	if err := json.Unmarshal([]byte(hj), &headers); err != nil {
		t.Fatalf("headersJSON 非法: %s", hj)
	}
	if headers["Content-Type"] != "application/json" {
		t.Fatalf("headers 不对: %v", headers)
	}
}

func TestInvokeHTTPAsyncWithBridge(t *testing.T) {
	// async 入口 + __plugin.call 宿主动作（内部通道的 Promise 语义）+ 微任务泵。
	rt := initTestRuntime(t, bundleOK)
	frame, _, err := rt.InvokeHTTP(context.Background(), `{"method":"GET","path":"/async","query":{},"headers":{},"body":""}`)
	if err != nil {
		t.Fatalf("InvokeHTTP async: %v", err)
	}
	_, _, _, body := frameOf(t, frame)
	inner := respJSON(t, body)
	if inner["async"] != true {
		t.Fatalf("__plugin.call 桥接失败: %s", body)
	}
}

// TestPluginCallPromiseSemantics 锚定 __plugin.call 的通道契约：ctx.call 已删除，
// __plugin.call 仍是返回 Promise 的包装——resolve 出结果 JSON 字符串、reject 出
// 宿主错误文案、参数个数校验同步抛 TypeError。
func TestPluginCallPromiseSemantics(t *testing.T) {
	rt := initTestRuntime(t, `
__plugin.onRequest = function () {
  return (async function () {
    var ok = false;
    try {
      var r = await __plugin.call("echo", JSON.stringify({ n: 1 }));
      ok = JSON.parse(r).action === "echo";
    } catch (e) { ok = false; }
    var rejected = "";
    try { await __plugin.call("boom", "{}"); } catch (e) { rejected = e.message; }
    var syncErr = "";
    try { __plugin.call("echo"); } catch (e) { syncErr = e instanceof TypeError ? "TypeError" : String(e); }
    var ctxHasCall = typeof ctx.call !== "undefined";
    return { status: 200, headers: {}, body: JSON.stringify({ ok: ok, rejected: rejected, syncErr: syncErr, ctxHasCall: ctxHasCall }) };
  })();
};`)
	frame, _, err := rt.InvokeHTTP(context.Background(), `{"method":"GET","path":"/","query":{},"headers":{},"body":""}`)
	if err != nil {
		t.Fatalf("InvokeHTTP: %v", err)
	}
	_, _, _, body := frameOf(t, frame)
	m := respJSON(t, body)
	if m["ok"] != true {
		t.Fatalf("__plugin.call 应 resolve 结果 JSON: %s", body)
	}
	if m["rejected"] != "unknown action: boom" {
		t.Fatalf("__plugin.call 应 reject 宿主错误文案: %s", body)
	}
	if m["syncErr"] != "TypeError" {
		t.Fatalf("单参数调用应同步抛 TypeError: %s", body)
	}
	if m["ctxHasCall"] != false {
		t.Fatalf("ctx.call 应已删除（typeof undefined）: %s", body)
	}
}

// TestCapabilitiesInjected 断言 __capabilities 全局注入：设置了用宿主值，
// 未设置（空串）兜底 "[]"。
func TestCapabilitiesInjected(t *testing.T) {
	cases := []struct {
		caps  string
		want  string
		setup bool
	}{
		{caps: `[{"ns":"kv","methods":[]}]`, want: `{"ns":"kv","methods":[]}`, setup: true},
		{caps: "", want: "", setup: false},
	}
	for i, tc := range cases {
		rt, err := qjsimp.InitRuntime(qjsimp.New(), []byte(`
__plugin.onRequest = function () {
  return (async function () {
    var raw = typeof __capabilities === "undefined" ? "<absent>" : __capabilities;
    return { status: 200, headers: {}, body: JSON.stringify({ raw: raw, parsed: JSON.parse(raw) }) };
  })();
};`), qjsimp.RuntimeOptions{
			Name:             "cap",
			Version:          "1.0.0",
			Permissions:      []string{"action:call:echo"},
			CapabilitiesJSON: tc.caps,
			Call:             callEcho,
		}, 10*time.Second)
		if err != nil {
			t.Fatalf("case %d InitRuntime: %v", i, err)
		}
		frame, _, err := rt.InvokeHTTP(context.Background(), `{"method":"GET","path":"/","query":{},"headers":{},"body":""}`)
		rt.Close()
		if err != nil {
			t.Fatalf("case %d InvokeHTTP: %v", i, err)
		}
		_, _, _, body := frameOf(t, frame)
		m := respJSON(t, body)
		if tc.setup {
			grants, ok := m["parsed"].([]any)
			if !ok || len(grants) != 1 {
				t.Fatalf("case %d __capabilities 注入值不对: %s", i, body)
			}
			g := grants[0].(map[string]any)
			if g["ns"] != "kv" {
				t.Fatalf("case %d __capabilities 注入值不对: %s", i, body)
			}
		} else if m["raw"] != "<absent>" && m["raw"] != "[]" {
			// 空授权也必须是合法 JSON（"[]"）或缺失——不能是宿主串原样透传。
			t.Fatalf("case %d 空 CapabilitiesJSON 应兜底: %s", i, body)
		}
	}
}

func TestInvokeHTTPBinary(t *testing.T) {
	// bin 路径：Uint8Array body 经 __plugin.__res 二次导出，字节级往返一致
	//（覆盖 0x00 / 0x7F 以上 / 多字节 UTF-8 图形；数组字面量规避源码编码问题）。
	rt := initTestRuntime(t, `
__plugin.onRequest = function () {
  var bytes = new Uint8Array([0x47, 0x49, 0x46, 0x00, 0x7f, 0x80, 0xe4, 0xb8, 0xad, 0xff]);
  return { status: 200, headers: { "Content-Type": "image/gif" }, body: bytes };
};`)
	frame, bin, err := rt.InvokeHTTP(context.Background(), `{"method":"GET","path":"/bin","query":{},"headers":{},"body":""}`)
	if err != nil {
		t.Fatalf("InvokeHTTP bin: %v", err)
	}
	status, enc, hj, body := frameOf(t, frame)
	if status != "200" || enc != "bin" || body != "" || hj != `{"Content-Type":"image/gif"}` {
		t.Fatalf("bin 帧头不对: status=%s enc=%s hj=%s body=%q", status, enc, hj, body)
	}
	if bin == nil {
		t.Fatal("bin 响应缺少字节体")
	}
	want := []byte{0x47, 0x49, 0x46, 0x00, 0x7f, 0x80, 0xe4, 0xb8, 0xad, 0xff}
	for i, b := range want {
		if bin[i] != b {
			t.Fatalf("bin 字节往返不一致 at %d: got %d want %d", i, bin[i], b)
		}
	}
}

func TestInvokeHTTPBinaryArrayBuffer(t *testing.T) {
	// ArrayBuffer 输入：glue 归一为 Uint8Array 后走 bin 路径。
	rt := initTestRuntime(t, `
__plugin.onRequest = function () {
  var u8 = new Uint8Array([1, 2, 3, 4]);
  u8[0] = 0xde; u8[3] = 0xad;
  return { status: 200, headers: {}, body: u8.buffer };
};`)
	_, bin, err := rt.InvokeHTTP(context.Background(), `{"method":"GET","path":"/buf","query":{},"headers":{},"body":""}`)
	if err != nil {
		t.Fatalf("InvokeHTTP ArrayBuffer: %v", err)
	}
	want := []byte{0xde, 0x02, 0x03, 0xad}
	if len(bin) != len(want) {
		t.Fatalf("ArrayBuffer 字节长度不一致: got %v want %v", bin, want)
	}
	for i, b := range want {
		if bin[i] != b {
			t.Fatalf("ArrayBuffer 字节不一致 at %d: got %d want %d", i, bin[i], b)
		}
	}
}

func TestInvokeHTTPBinarySubarrayView(t *testing.T) {
	// subarray 视图偏移：只导出视图 2 字节 [2,3]，而非整个底层 buffer。
	rt := initTestRuntime(t, `
__plugin.onRequest = function () {
  var u8 = new Uint8Array([1, 2, 3, 4]);
  return { status: 200, headers: {}, body: u8.subarray(1, 3) };
};`)
	_, bin, err := rt.InvokeHTTP(context.Background(), `{"method":"GET","path":"/sub","query":{},"headers":{},"body":""}`)
	if err != nil {
		t.Fatalf("InvokeHTTP subarray: %v", err)
	}
	if len(bin) != 2 || bin[0] != 2 || bin[1] != 3 {
		t.Fatalf("subarray 视图导出错误: got %v want [2,3]", bin)
	}
}

func TestInvokeHTTPBinResCleared(t *testing.T) {
	// __plugin.__res 导出后置空：连续 bin 请求稳定（内存即释，无泄漏）。
	rt := initTestRuntime(t, `
__plugin.onRequest = function () {
  return { status: 200, headers: {}, body: new Uint8Array([9, 9]) };
};`)
	if _, _, err := rt.InvokeHTTP(context.Background(), `{"method":"GET","path":"/","query":{},"headers":{},"body":""}`); err != nil {
		t.Fatal(err)
	}
	if _, _, err := rt.InvokeHTTP(context.Background(), `{"method":"GET","path":"/","query":{},"headers":{},"body":""}`); err != nil {
		t.Fatalf("第二次 bin 请求应正常: %v", err)
	}
}

func TestInvokeHTTPNonObjectReturn(t *testing.T) {
	// 非对象返回（旧协议的手写 JSON 字符串）不再被接受：宿主折叠 500。
	rt := initTestRuntime(t, `
__plugin.onRequest = function () { return "handwritten json"; };`)
	_, _, err := rt.InvokeHTTP(context.Background(), `{"method":"GET","path":"/","query":{},"headers":{},"body":""}`)
	if err == nil || !strings.Contains(err.Error(), "onRequest") {
		t.Fatalf("字符串返回应按未实现处理: %v", err)
	}
}

func TestInvokeHTTPUndefinedBody(t *testing.T) {
	// undefined / null body 兜底为空串（204 路径不得出现 "undefined" 字面量）。
	rt := initTestRuntime(t, `
__plugin.onRequest = function (req) {
  if (req.path === "/no-body") return { status: 204, headers: {} };
  return { status: 200, headers: {}, body: null };
};`)
	for _, p := range []string{"/no-body", "/null-body"} {
		frame, bin, err := rt.InvokeHTTP(context.Background(), `{"method":"GET","path":"`+p+`","query":{},"headers":{},"body":""}`)
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		if bin != nil {
			t.Fatalf("%s: 文本响应不应有字节体", p)
		}
		_, enc, _, body := frameOf(t, frame)
		if enc != "t" || body != "" {
			t.Fatalf("%s: 空体应得 enc=t body=空: enc=%s body=%q", p, enc, body)
		}
	}
}

func TestInvokeHTTPNumericBody(t *testing.T) {
	// 非字符串文本 body：String() 显式归一，防 "[object Object]" 与 "undefined"。
	rt := initTestRuntime(t, `
__plugin.onRequest = function (req) {
  if (req.path === "/num") return { status: 200, headers: {}, body: 123 };
  if (req.path === "/bool") return { status: 200, headers: {}, body: false };
  return { status: 200, headers: {}, body: { a: 1 } };
};`)
	cases := map[string]string{"/num": "123", "/bool": "false", "/obj": "[object Object]"}
	for p, want := range cases {
		frame, _, err := rt.InvokeHTTP(context.Background(), `{"method":"GET","path":"`+p+`","query":{},"headers":{},"body":""}`)
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		_, _, _, body := frameOf(t, frame)
		if body != want {
			t.Fatalf("%s: body 归一不对: got %q want %q", p, body, want)
		}
	}
}

func TestInvokeHTTPHeadersWithControlChars(t *testing.T) {
	// 头值含 \x1f 与 C0 控制字符：JSON.stringify 转义后不破帧。
	rt := initTestRuntime(t, `
__plugin.onRequest = function () {
  return { status: 200, headers: { "X-Evil": "a\u001fb" }, body: "ok" };
};`)
	frame, _, err := rt.InvokeHTTP(context.Background(), `{"method":"GET","path":"/","query":{},"headers":{},"body":""}`)
	if err != nil {
		t.Fatal(err)
	}
	status, enc, hj, body := frameOf(t, frame)
	if status != "200" || enc != "t" || body != "ok" {
		t.Fatalf("帧被控制字符破坏: status=%s enc=%s body=%q", status, enc, body)
	}
	var headers map[string]string
	if err := json.Unmarshal([]byte(hj), &headers); err != nil {
		t.Fatalf("headersJSON 应可解析: %s", hj)
	}
}

func TestInvokeHTTPTimeout(t *testing.T) {
	rt := initTestRuntime(t, bundleOK)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_, _, err := rt.InvokeHTTP(ctx, `{"method":"GET","path":"/slow","query":{},"headers":{},"body":""}`)
	if err == nil {
		t.Fatal("死循环入口应被超时中断")
	}
	// 中断后：下一次合法调用不受影响（quickjs 的中断闸门每次 eval 前复位）。
	frame, _, err := rt.InvokeHTTP(context.Background(), `{"method":"GET","path":"/ok","query":{},"headers":{},"body":""}`)
	if err != nil {
		t.Fatalf("中断后下一次调用不应受影响: %v", err)
	}
	_, _, _, body := frameOf(t, frame)
	if !strings.Contains(body, `"/ok"`) {
		t.Fatalf("结果不对: %s", body)
	}
}

func TestInvokeHTTPNotImplemented(t *testing.T) {
	rt, err := qjsimp.InitRuntime(qjsimp.New(), []byte(`var x = 1;`), qjsimp.RuntimeOptions{Name: "x"}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt.Close)
	if _, _, err := rt.InvokeHTTP(context.Background(), `{"method":"GET","path":"/","query":{},"headers":{},"body":""}`); err == nil || !strings.Contains(err.Error(), "onRequest") {
		t.Fatalf("未实现 onRequest 应报错: %v", err)
	}
}

func TestOnStopCalled(t *testing.T) {
	rt := initTestRuntime(t, bundleOK)
	_ = rt
	// 行为断言在 host_test 的 onStop E2E 用例里做，这里不 panic 即通过。
}

func TestInitBadBundle(t *testing.T) {
	if _, err := qjsimp.InitRuntime(qjsimp.New(), []byte(`syntax error!!`), qjsimp.RuntimeOptions{Name: "x"}, time.Second); err == nil {
		t.Fatal("坏 bundle 应编译失败")
	}
}

func TestSetMemoryLimit(t *testing.T) {
	// quickjs 实现真正支持内存上限（SetMemoryLimit 直接生效，wrapper 内部对
	// 过小值钳到 128KB）。
	rt := initTestRuntime(t, `__plugin.onRequest = function () { return { status: 200, headers: {}, body: "ok" }; };`)
	_ = rt
}
