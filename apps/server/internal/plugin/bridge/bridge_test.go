package bridge_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"example.com/app/internal/plugin/bridge"
	"example.com/app/internal/plugin/sandbox"
)

func testRegistry() *bridge.Registry {
	reg := bridge.New()
	reg.Register("crm.customer.get", func(ctx context.Context, payload json.RawMessage) (json.RawMessage, error) {
		return json.RawMessage(`{"ok":true}`), nil
	})
	return reg
}

func TestCallUnknownAction(t *testing.T) {
	c := bridge.NewCaller(testRegistry(), slog.Default(), 5*time.Second)
	_, err := c.Call(context.Background(), nil, "nope.action", json.RawMessage(`{}`))
	if err == nil || err.Error() != "unknown action: nope.action" {
		t.Fatalf("未知动作错误文案不对: %v", err)
	}
}

func TestCallForbidden(t *testing.T) {
	c := bridge.NewCaller(testRegistry(), slog.Default(), 5*time.Second)
	// 权限没覆盖：守门直接拒绝。
	perms := []string{"action:call:other.domain"}
	_, err := c.Call(context.Background(), perms, "crm.customer.get", json.RawMessage(`{}`))
	if err == nil || err.Error() != "forbidden action: crm.customer.get" {
		t.Fatalf("越权应 403 文案: %v", err)
	}
}

func TestCallOK(t *testing.T) {
	c := bridge.NewCaller(testRegistry(), slog.Default(), 5*time.Second)
	perms := []string{"action:call:crm.customer.get"}
	out, err := c.Call(context.Background(), perms, "crm.customer.get", json.RawMessage(`{"id":1}`))
	if err != nil {
		t.Fatalf("合法调用失败: %v", err)
	}
	if string(out) != `{"ok":true}` {
		t.Fatalf("结果不对: %s", out)
	}
}

func TestPayloadLimit(t *testing.T) {
	c := bridge.NewCaller(testRegistry(), slog.Default(), 5*time.Second)
	big := make([]byte, sandbox.MaxPayload+1)
	_, err := c.Call(context.Background(), nil, "x", big)
	if err == nil {
		t.Fatal("超 1MB payload 应拒绝")
	}
}
