package engine_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"example.com/app/internal/plugin/engine"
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

func initTestRuntime(t *testing.T, bundle string) *engine.Runtime {
	t.Helper()
	rt, err := engine.InitRuntime(engine.New(), []byte(bundle), engine.RuntimeOptions{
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

func TestInvokeHTTPFileFrame(t *testing.T) {
	// ctx.file 描述符 → enc=file 帧：第 4 段是插件包内相对路径，无字节体。
	rt := initTestRuntime(t, `
__plugin.onRequest = function (req) {
  if (req.path === "/nofile") {
    // file 缺省 / 非字符串：按普通对象走 body 分支（不产生 enc=file 帧）。
    return { status: 200, headers: {}, body: JSON.stringify({ file: true }) };
  }
  return { status: 200, headers: { "X-Kind": "ref" }, file: req.path.slice(1) + ".txt" };
};
`)
	frame, bin, err := rt.InvokeHTTP(context.Background(), `{"method":"GET","path":"/assets/logo","query":{},"headers":{},"body":""}`)
	if err != nil {
		t.Fatalf("InvokeHTTP: %v", err)
	}
	if bin != nil {
		t.Fatalf("file 帧不应有字节体: %v", bin)
	}
	status, enc, hj, fileRef := frameOf(t, frame)
	if status != "200" || enc != "file" {
		t.Fatalf("帧头不对: status=%s enc=%s", status, enc)
	}
	if fileRef != "assets/logo.txt" {
		t.Fatalf("第 4 段应为文件路径，实际 %q", fileRef)
	}
	var headers map[string]string
	if err := json.Unmarshal([]byte(hj), &headers); err != nil {
		t.Fatalf("headersJSON 非法: %s", hj)
	}
	if headers["X-Kind"] != "ref" {
		t.Fatalf("headers 不对: %v", headers)
	}
	// file 缺省时不得误判为 file 帧。
	frame, _, err = rt.InvokeHTTP(context.Background(), `{"method":"GET","path":"/nofile","query":{},"headers":{},"body":""}`)
	if err != nil {
		t.Fatalf("InvokeHTTP /nofile: %v", err)
	}
	_, enc2, _, body2 := frameOf(t, frame)
	if enc2 != "t" || !strings.Contains(body2, `"file":true`) {
		t.Fatalf("无 file 字段应走 body 分支: enc=%s body=%s", enc2, body2)
	}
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
	// goja 基本桥接：async 入口 + __plugin.call 宿主动作 + 微任务泵。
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

func TestInvokeHTTPBinary(t *testing.T) {
	// bin 路径：Uint8Array body 经 __plugin.__res 二次导出，字节级往返一致
	// （覆盖 0x00 / 0x7F 以上 / 多字节 UTF-8 图形；数组字面量规避源码编码问题）。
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
	if !bytes.Equal(bin, want) {
		t.Fatalf("bin 字节往返不一致: got %v want %v", bin, want)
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
	if !bytes.Equal(bin, want) {
		t.Fatalf("ArrayBuffer 字节不一致: got %v want %v", bin, want)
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
	want := []byte{2, 3}
	if !bytes.Equal(bin, want) {
		t.Fatalf("subarray 视图导出错误: got %v want %v", bin, want)
	}
}

func TestInvokeHTTPBinResCleared(t *testing.T) {
	// __plugin.__res 导出后置空：下一次请求前全局引用已释放（内存即释）。
	rt := initTestRuntime(t, `
__plugin.onRequest = function () {
  return { status: 200, headers: {}, body: new Uint8Array([9, 9]) };
};`)
	if _, _, err := rt.InvokeHTTP(context.Background(), `{"method":"GET","path":"/","query":{},"headers":{},"body":""}`); err != nil {
		t.Fatal(err)
	}
	// 引擎内部状态经 DeclaredHTTPProxy 不可达；直接用返回 undefined 的求值探测
	//（norm 之后 __plugin.__res 应为 null）。通过第二次请求仍正确且无泄漏间接验证，
	// 字段级断言在引擎内部（exportBinBody 求值已置空），这里验证连续调用稳定。
	if _, _, err := rt.InvokeHTTP(context.Background(), `{"method":"GET","path":"/","query":{},"headers":{},"body":""}`); err != nil {
		t.Fatalf("第二次 bin 请求应正常: %v", err)
	}
}

func TestInvokeHTTPNonObjectReturn(t *testing.T) {
	// 非对象返回（旧协议的手写 JSON 字符串）不再被接受：宿主折叠 500。
	// engine 层表现为帧非法（norm 返回 undefined → errNotString → 未实现 onRequest）。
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
	// 头值含 \x1f 与 C0 控制字符：JSON.stringify 转义后不破帧（帧仍 3 段可切），
	// payload-last 切分下 body 吞剩余全部。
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
	// 中断后清闸门：下一次合法调用不受影响（goja Interrupt 是一次性闸门）。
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
	rt, err := engine.InitRuntime(engine.New(), []byte(`var x = 1;`), engine.RuntimeOptions{Name: "x"}, time.Second)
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
	rt.Close()
	// stopped 变量在 VM 里；再建一个 runtime 无法看到，这里以不 panic 即视为通过，
	// 行为断言在 host_test 的 onStop E2E 用例里做。
}

func TestInitBadBundle(t *testing.T) {
	if _, err := engine.InitRuntime(engine.New(), []byte(`syntax error!!`), engine.RuntimeOptions{Name: "x"}, time.Second); err == nil {
		t.Fatal("坏 bundle 应编译失败")
	}
}
