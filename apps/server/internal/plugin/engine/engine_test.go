package engine_test

import (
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

const bundleOK = `
var registered = {};
__plugin.onInit = function (ctx) {
  __plugin.actions["note.echo"] = function (payload) {
    return JSON.stringify({ got: JSON.parse(payload), name: ctx.name });
  };
  __plugin.actions["note.async"] = async function (payload) {
    await Promise.resolve();
    var host = await ctx.call("note.echo", payload);
    return JSON.stringify({ host: JSON.parse(host), async: true });
  };
  __plugin.actions["note.slow"] = function () {
    var start = Date.now();
    while (Date.now() - start < 5000) { /* 死循环等宿主打断 */ }
    return JSON.stringify({ ok: true });
  };
};
`

func initTestRuntime(t *testing.T, bundle string) *engine.Runtime {
	t.Helper()
	rt, err := engine.InitRuntime(engine.New(), []byte(bundle), engine.RuntimeOptions{
		Name:        "note",
		Version:     "1.0.0",
		Permissions: []string{"action:call:note.echo"},
		Requires:    []string{"note.echo"},
		Call:        callEcho,
	}, 10*time.Second)
	if err != nil {
		t.Fatalf("InitRuntime: %v", err)
	}
	t.Cleanup(rt.Close)
	return rt
}

func TestInvokeSync(t *testing.T) {
	rt := initTestRuntime(t, bundleOK)
	out, err := rt.Invoke(context.Background(), "note.echo", json.RawMessage(`{"a":1}`))
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
	if m["name"] != "note" {
		t.Fatalf("ctx.name 注入失败: %v", m)
	}
}

func TestInvokeAsyncWithBridge(t *testing.T) {
	// goja 基本桥接：async 动作 + ctx.call 宿主动作 + 微任务泵。
	rt := initTestRuntime(t, bundleOK)
	out, err := rt.Invoke(context.Background(), "note.async", json.RawMessage(`{"b":2}`))
	if err != nil {
		t.Fatalf("Invoke async: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
	inner, ok := m["host"].(map[string]any)
	if !ok {
		t.Fatalf("host 结果形状不对: %v", m)
	}
	if inner["action"] != "note.echo" {
		t.Fatalf("ctx.call 桥接失败: %v", inner)
	}
}

func TestInvokeTimeout(t *testing.T) {
	rt := initTestRuntime(t, bundleOK)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_, err := rt.Invoke(ctx, "note.slow", json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("死循环动作应被超时中断")
	}
	// 中断后清闸门：下一次合法调用不受影响（goja Interrupt 是一次性闸门）。
	out, err := rt.Invoke(context.Background(), "note.echo", json.RawMessage(`{"c":3}`))
	if err != nil {
		t.Fatalf("中断后下一次调用不应受影响: %v", err)
	}
	if !strings.Contains(string(out), `"c":3`) {
		t.Fatalf("结果不对: %s", out)
	}
}

func TestHasAction(t *testing.T) {
	rt := initTestRuntime(t, bundleOK)
	if !rt.HasAction("note.echo") {
		t.Fatal("已登记动作应可见")
	}
	if rt.HasAction("note.nope") {
		t.Fatal("未登记动作不该可见")
	}
}

func TestInitBadBundle(t *testing.T) {
	if _, err := engine.InitRuntime(engine.New(), []byte(`syntax error!!`), engine.RuntimeOptions{Name: "x"}, time.Second); err == nil {
		t.Fatal("坏 bundle 应编译失败")
	}
}
