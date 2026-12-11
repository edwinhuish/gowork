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
	reg.Register("secret.get", func(ctx context.Context, payload json.RawMessage) (json.RawMessage, error) {
		return json.RawMessage(`{"value":"s3cret"}`), nil
	})
	reg.Register("http.request", func(ctx context.Context, payload json.RawMessage) (json.RawMessage, error) {
		return json.RawMessage(`{"status":200}`), nil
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
	// crm.customer.get 入能力目录后按能力级 Perm（crm.customer）判权：插件
	// manifest 声明 action:call:crm.customer（whatsapp 同款）即可覆盖。
	perms := []string{"action:call:crm.customer"}
	out, err := c.Call(context.Background(), perms, "crm.customer.get", json.RawMessage(`{"id":1}`))
	if err != nil {
		t.Fatalf("合法调用失败: %v", err)
	}
	if string(out) != `{"ok":true}` {
		t.Fatalf("结果不对: %s", out)
	}
}

func TestCallForbiddenByActionLevelGrant(t *testing.T) {
	// 目录映射后，动作级声明（action:call:crm.customer.get）不再覆盖能力级
	// Perm（crm.customer）——前缀匹配方向是「声明 ⊇ 要求」，窄声明不覆盖宽要求。
	c := bridge.NewCaller(testRegistry(), slog.Default(), 5*time.Second)
	perms := []string{"action:call:crm.customer.get"}
	_, err := c.Call(context.Background(), perms, "crm.customer.get", json.RawMessage(`{}`))
	if err == nil || err.Error() != "forbidden action: crm.customer.get" {
		t.Fatalf("窄声明应被拒: %v", err)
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

// secret.get 是参数化权限：payload 里的 key 必须精确命中 manifest 的
// secret:<key> 声明之一（无通配、无前缀超集）；宽的 action:call:secret 不放行。
func TestCallSecretPerKey(t *testing.T) {
	c := bridge.NewCaller(testRegistry(), slog.Default(), 5*time.Second)
	perms := []string{"secret:twilio_auth_token", "secret:smtp_password"}

	out, err := c.Call(context.Background(), perms, "secret.get", json.RawMessage(`{"key":"twilio_auth_token"}`))
	if err != nil || string(out) != `{"value":"s3cret"}` {
		t.Fatalf("已声明的 key 应放行: %v %s", err, out)
	}

	for _, payload := range []string{
		`{"key":"slack_bot_token"}`, // 未声明的 key
		`{}`,                        // 缺 key
	} {
		if _, err := c.Call(context.Background(), perms, "secret.get", json.RawMessage(payload)); err == nil ||
			err.Error() != "forbidden action: secret.get" {
			t.Fatalf("payload %s 应按越权拒绝: %v", payload, err)
		}
	}

	// 宽的 action:call:secret 不覆盖参数化权限。
	if _, err := c.Call(context.Background(), []string{"action:call:secret"}, "secret.get",
		json.RawMessage(`{"key":"twilio_auth_token"}`)); err == nil {
		t.Fatal("宽的 action:call:secret 不应放行 secret.get")
	}
}

// http.request 判权 = Perm（action:call:http.request）+ 宿主级域名白名单双闸；
// 白名单按段边界、子域放行；未配置白名单（nil/空）一律拒绝；目标 URL 解析不出
// host 保守拒绝。
func TestCallHTTPHostWhitelist(t *testing.T) {
	reg := testRegistry()
	hosts := []string{"api.example.com"}
	c := bridge.NewCaller(reg, slog.Default(), 5*time.Second, bridge.WithAllowedHTTPHosts(hosts))
	perms := []string{"action:call:http.request"}

	ok := func(payload string) {
		t.Helper()
		if _, err := c.Call(context.Background(), perms, "http.request", json.RawMessage(payload)); err != nil {
			t.Fatalf("白名单内应放行: %v", err)
		}
	}
	ok(`{"options":{"url":"https://api.example.com/v1/x"}}`)
	ok(`{"options":{"url":"https://v2.api.example.com/v1/x"}}`) // 子域放行

	forbidden := func(perms []string, payload string) {
		t.Helper()
		if _, err := c.Call(context.Background(), perms, "http.request", json.RawMessage(payload)); err == nil ||
			err.Error() != "forbidden action: http.request" {
			t.Fatalf("应按越权拒绝: %v", err)
		}
	}
	forbidden(perms, `{"options":{"url":"https://evil.test/x"}}`)                              // 白名单外
	forbidden(perms, `{"options":{"url":"https://api.example.com.evil.test/"}}`)               // 后缀拼接攻击
	forbidden(perms, `{"options":{"url":"not-a-url"}}`)                                        // 解析不出 host
	forbidden([]string{"action:call:other"}, `{"options":{"url":"https://api.example.com/"}}`) // 无 Perm

	// 未配置白名单：白名单内域名也拒绝（宿主没开出口 = 全部拒绝）。
	c2 := bridge.NewCaller(reg, slog.Default(), 5*time.Second)
	if _, err := c2.Call(context.Background(), perms, "http.request",
		json.RawMessage(`{"options":{"url":"https://api.example.com/"}}`)); err == nil ||
		err.Error() != "forbidden action: http.request" {
		t.Fatalf("未配置白名单应全拒: %v", err)
	}
}
