package engine_test

import (
	"context"
	"encoding/base64"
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

const bundleOK = `
var stopped = false;
__plugin.onStop = function () { stopped = true; };
__plugin.onRequest = function (req) {
  if (req.path === "/async") {
    // async 入口：经 __plugin.call 调宿主动作，微任务在 Drain 里跑完。
    return (async function () {
      var host = await __plugin.call("echo", JSON.stringify({ b: 2 }));
      return JSON.stringify({
        status: 200,
        headers: {},
        body: btoa(JSON.stringify({ host: JSON.parse(host), async: true })),
      });
    })();
  }
  if (req.path === "/slow") {
    var start = Date.now();
    while (Date.now() - start < 5000) { /* 死循环等宿主打断 */ }
  }
  return JSON.stringify({
    status: 200,
    headers: { "Content-Type": "application/json" },
    body: btoa(JSON.stringify({
      path: req.path,
      method: req.method,
      query: req.query,
      name: ctx.name,
    })),
  });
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

func respBody(t *testing.T, out string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		t.Fatalf("响应不是 JSON: %s", out)
	}
	return m
}

func TestInvokeHTTPSync(t *testing.T) {
	rt := initTestRuntime(t, bundleOK)
	out, err := rt.InvokeHTTP(context.Background(), `{"method":"GET","path":"/hello","query":{"a":["1"]},"headers":{},"body":""}`)
	if err != nil {
		t.Fatalf("InvokeHTTP: %v", err)
	}
	m := respBody(t, out)
	if m["status"] != float64(200) {
		t.Fatalf("status 不对: %v", m)
	}
}

func TestInvokeHTTPAsyncWithBridge(t *testing.T) {
	// goja 基本桥接：async 入口 + __plugin.call 宿主动作 + 微任务泵。
	rt := initTestRuntime(t, bundleOK)
	out, err := rt.InvokeHTTP(context.Background(), `{"method":"GET","path":"/async","query":{},"headers":{},"body":""}`)
	if err != nil {
		t.Fatalf("InvokeHTTP async: %v", err)
	}
	m := respBody(t, out)
	raw, derr := base64.StdEncoding.DecodeString(m["body"].(string))
	if derr != nil {
		t.Fatalf("body 不是合法 base64: %s", m["body"])
	}
	var inner map[string]any
	if err := json.Unmarshal(raw, &inner); err != nil {
		t.Fatalf("body 不是 JSON: %s", raw)
	}
	if inner["async"] != true {
		t.Fatalf("__plugin.call 桥接失败: %s", raw)
	}
}

func TestInvokeHTTPTimeout(t *testing.T) {
	rt := initTestRuntime(t, bundleOK)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_, err := rt.InvokeHTTP(ctx, `{"method":"GET","path":"/slow","query":{},"headers":{},"body":""}`)
	if err == nil {
		t.Fatal("死循环入口应被超时中断")
	}
	// 中断后清闸门：下一次合法调用不受影响（goja Interrupt 是一次性闸门）。
	out, err := rt.InvokeHTTP(context.Background(), `{"method":"GET","path":"/ok","query":{},"headers":{},"body":""}`)
	if err != nil {
		t.Fatalf("中断后下一次调用不应受影响: %v", err)
	}
	m := respBody(t, out)
	raw, _ := base64.StdEncoding.DecodeString(m["body"].(string))
	if !strings.Contains(string(raw), `"/ok"`) {
		t.Fatalf("结果不对: %s", raw)
	}
}

func TestInvokeHTTPNotImplemented(t *testing.T) {
	rt, err := engine.InitRuntime(engine.New(), []byte(`var x = 1;`), engine.RuntimeOptions{Name: "x"}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt.Close)
	if _, err := rt.InvokeHTTP(context.Background(), `{"method":"GET","path":"/","query":{},"headers":{},"body":""}`); err == nil || !strings.Contains(err.Error(), "onRequest") {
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
