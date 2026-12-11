package bootstrap_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/app/internal/bootstrap"
	"example.com/app/internal/config"
	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/plugin/bridge"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// stubSettingRepo 是 app_settings 的内存桩（键值原样存，不含 gowork.kv. 前缀逻辑——
// 前缀在动作实现里拼）。
type stubSettingRepo struct {
	store map[string]string
}

func newStubSettingRepo() *stubSettingRepo {
	return &stubSettingRepo{store: map[string]string{}}
}

func (s *stubSettingRepo) Get(_ context.Context, key string) (string, error) {
	v, ok := s.store[key]
	if !ok {
		return "", errs.ErrNotFound
	}
	return v, nil
}

func (s *stubSettingRepo) Set(_ context.Context, key, value string) error {
	s.store[key] = value
	return nil
}

// stubCustomerSvc 返回固定清单（含 c1），校验 get/read 的口径。
type stubCustomerSvc struct{ service.CustomerService }

func (stubCustomerSvc) List(_ context.Context, _ *ctxs.Principal, _ string) (*dto.CustomerListResponse, error) {
	return &dto.CustomerListResponse{
		Customers: []dto.CustomerResponse{{ID: "c1", Company: "Acme"}},
	}, nil
}

// stubLeadSvc 按调用时收到的 actor 记录归属（校验动作实现把请求身份透传给
// service，而不是 SystemActor）。
type stubLeadSvc struct {
	service.LeadService
	lastActor *ctxs.Principal
}

func (s *stubLeadSvc) CreateFromSource(_ context.Context, actor *ctxs.Principal, _ dto.LeadCreateRequest) (*dto.LeadCreateResponse, error) {
	s.lastActor = actor
	return &dto.LeadCreateResponse{
		Lead: dto.LeadResponse{ID: "l1", Company: "Acme", OwnerID: actor.UserID, TeamID: actor.TeamID()},
	}, nil
}

// setup 装配动作注册表：宿主动作 + 判权派发器（带白名单选项）。
func setup(t *testing.T, pcfg config.Plugin) (*bridge.Registry, *bridge.Caller, *stubLeadSvc) {
	t.Helper()
	reg := bridge.New()
	leadSvc := &stubLeadSvc{}
	bootstrap.RegisterPluginActionsForTest(reg, stubCustomerSvc{}, leadSvc, newStubSettingRepo(), pcfg)
	caller := bridge.NewCaller(reg, slog.Default(), time.Second, bridge.WithAllowedHTTPHosts(pcfg.AllowedHTTPHosts))
	return reg, caller, leadSvc
}

// call 直接打动作实现（不经 bridge 判权，用于非判权断言）。ctx 可注入
// actor（身份透传断言用），缺省无 actor——与生命周期钩子同形。
func call(t *testing.T, reg *bridge.Registry, action, payload string, ctx ...context.Context) (json.RawMessage, error) {
	t.Helper()
	fn, ok := reg.Lookup(action)
	if !ok {
		t.Fatalf("动作 %s 未注册", action)
	}
	base := context.Background()
	if len(ctx) > 0 {
		base = ctx[0]
	}
	return fn(base, json.RawMessage(payload))
}

// statusOf 提取业务错误的状态码（非业务错误返回 0）。
func statusOf(err error) int {
	if e, ok := errs.From(err); ok {
		return e.Status
	}
	return 0
}

func TestStorageReadWriteroundtrip(t *testing.T) {
	reg, _, _ := setup(t, config.Plugin{})

	if _, err := call(t, reg, "storage.write", `{"key":"ai/settings","value":"{\"a\":1}"}`); err != nil {
		t.Fatalf("storage.write 失败: %v", err)
	}
	out, err := call(t, reg, "storage.read", `{"key":"ai/settings"}`)
	if err != nil || !strings.Contains(string(out), `"value":"{\"a\":1}"`) {
		t.Fatalf("storage.read 应回读写入值: %v %s", err, out)
	}

	// 键不存在 → 404；空 key / 超限值 → 400。
	if _, err := call(t, reg, "storage.read", `{"key":"missing"}`); statusOf(err) != http.StatusNotFound {
		t.Fatalf("缺失键应 404: %v", err)
	}
	if _, err := call(t, reg, "storage.read", `{}`); statusOf(err) != http.StatusBadRequest {
		t.Fatalf("缺 key 应 400: %v", err)
	}
	big := `{"key":"k","value":"` + strings.Repeat("x", 64<<10+1) + `"}`
	if _, err := call(t, reg, "storage.write", big); statusOf(err) != http.StatusBadRequest {
		t.Fatalf("超 64KB 值应 400: %v", err)
	}
}

func TestCrmCustomerGetReadAlias(t *testing.T) {
	reg, _, _ := setup(t, config.Plugin{})

	for _, action := range []string{"crm.customer.get", "crm.customer.read"} {
		out, err := call(t, reg, action, `{"id":"c1"}`)
		if err != nil || !strings.Contains(string(out), `"company":"Acme"`) {
			t.Fatalf("%s 应取到客户: %v %s", action, err, out)
		}
		if _, err := call(t, reg, action, `{"id":"ghost"}`); statusOf(err) != http.StatusNotFound {
			t.Fatalf("%s 清单外 id 应 404: %v", action, err)
		}
	}
}

// TestCrmLeadCreateIdentity 验证 lead.create 的两条身份口径：请求路径把 ctx
// 里的登录用户透传给 service（线索归属本人 + 所在团队），无请求场景回退
// SystemActor；同时覆盖判权（manifest 须声明 action:call:crm.customer）。
func TestCrmLeadCreateIdentity(t *testing.T) {
	reg, caller, leadSvc := setup(t, config.Plugin{})

	// 请求路径：ctx 带 actor → service 收到同一 actor，响应带归属字段。
	actor := &ctxs.Principal{UserID: "u1", Role: "sales", Status: "active",
		User: &dto.UserResponse{ID: "u1", Name: "销售一号", TeamID: "t1"}}
	out, err := call(t, reg, "crm.lead.create", `{"input":{"company":"Acme","sourceChannel":"whatsapp","externalId":"msg_1"}}`,
		ctxs.WithActor(context.Background(), actor))
	if err != nil || !strings.Contains(string(out), `"duplicate":false`) {
		t.Fatalf("lead.create 应成功: %v %s", err, out)
	}
	if leadSvc.lastActor == nil || leadSvc.lastActor.UserID != "u1" || leadSvc.lastActor.TeamID() != "t1" {
		t.Fatalf("service 应收到请求身份: %+v", leadSvc.lastActor)
	}

	// 无请求场景（生命周期钩子）：回退 SystemActor，归属落到 system。
	_, err = call(t, reg, "crm.lead.create", `{"input":{"company":"Acme"}}`)
	if err != nil {
		t.Fatalf("无 actor 应按系统身份兜底而非报错: %v", err)
	}
	if leadSvc.lastActor == nil || leadSvc.lastActor.UserID != "system" {
		t.Fatalf("无 actor 应回退 SystemActor: %+v", leadSvc.lastActor)
	}

	// 判权：未声明 action:call:crm.customer 在 bridge 就被拒。
	if _, err := caller.Call(context.Background(), []string{"action:call:storage"}, "crm.lead.create",
		json.RawMessage(`{"input":{"company":"Acme"}}`)); err == nil ||
		err.Error() != "forbidden action: crm.lead.create" {
		t.Fatalf("无 Perm 应越权拒绝: %v", err)
	}
	if _, err := caller.Call(context.Background(), []string{"action:call:crm.customer"}, "crm.lead.create",
		json.RawMessage(`{"input":{"company":"Acme"}}`)); err != nil {
		t.Fatalf("声明 crm.customer 后应放行: %v", err)
	}

	// activity.create / activity.update 同样吃 crm.customer Perm：先确认未声明
	// 时在 bridge 就被拒（service 真实现的行为由 service 层测试覆盖）。
	reg2, caller2, _ := setup(t, config.Plugin{})
	for _, action := range []string{"crm.customer.activity.create", "crm.customer.activity.update"} {
		if _, err := caller2.Call(context.Background(), []string{"action:call:storage"}, action,
			json.RawMessage(`{"customerId":"c1","input":{"type":"whatsapp","content":"x"}}`)); err == nil ||
			!strings.HasPrefix(err.Error(), "forbidden action: "+action) {
			t.Fatalf("%s 无 Perm 应越权拒绝: %v", action, err)
		}
		if _, ok := reg2.Lookup(action); !ok {
			t.Fatalf("%s 应已登记", action)
		}
	}
}

func TestSecretGet(t *testing.T) {
	reg, caller, _ := setup(t, config.Plugin{Secrets: map[string]string{
		"twilio_auth_token": "ACxxxx",
	}})

	out, err := call(t, reg, "secret.get", `{"key":"twilio_auth_token"}`)
	if err != nil || !strings.Contains(string(out), `"value":"ACxxxx"`) {
		t.Fatalf("已有密钥应返回值: %v %s", err, out)
	}
	if _, err := call(t, reg, "secret.get", `{"key":"slack_bot_token"}`); statusOf(err) != http.StatusNotFound {
		t.Fatalf("密钥表没有的 key 应 404: %v", err)
	}

	// 判权闭环：manifest 只声明了 secret:twilio_auth_token，读它放行；读
	// slack_bot_token（哪怕表里有）在 bridge 就被拒。
	perms := []string{"secret:twilio_auth_token"}
	if _, err := caller.Call(context.Background(), perms, "secret.get", json.RawMessage(`{"key":"twilio_auth_token"}`)); err != nil {
		t.Fatalf("已声明 key 应放行: %v", err)
	}
	if _, err := caller.Call(context.Background(), perms, "secret.get", json.RawMessage(`{"key":"slack_bot_token"}`)); err == nil ||
		err.Error() != "forbidden action: secret.get" {
		t.Fatalf("未声明 key 应越权拒绝: %v", err)
	}
}

func TestJobScheduleNotImplemented(t *testing.T) {
	reg, caller, _ := setup(t, config.Plugin{})
	_, err := call(t, reg, "job.schedule", `{"spec":"@hourly","handler":"run"}`)
	if statusOf(err) != http.StatusNotImplemented {
		t.Fatalf("job.schedule 占位应 501: %v", err)
	}
	// 判权路径也要过：无声明拒绝；声明 job.schedule 放行到 501。
	if _, err := caller.Call(context.Background(), nil, "job.schedule", json.RawMessage(`{}`)); err == nil {
		t.Fatal("无声明应越权拒绝")
	}
	if _, err := caller.Call(context.Background(), []string{"action:call:job.schedule"}, "job.schedule",
		json.RawMessage(`{}`)); statusOf(err) != http.StatusNotImplemented {
		t.Fatalf("声明后应放行到 501: %v", err)
	}
}

func TestHTTPRequest(t *testing.T) {
	// 白名单放行用例要打 httptest 的环回目标，与拨号器私网阻断冲突：测试
	// 期把 client 构造点换成无 SSRF 闸的普通 client；阻断用例单独恢复真 client。
	plain := &http.Client{Timeout: 5 * time.Second}
	bootstrap.SetPluginHTTPClientForTest(func() *http.Client { return plain })
	t.Cleanup(bootstrap.ResetPluginHTTPClientForTest)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Marker", "yes")
		_, _ = w.Write([]byte("pong"))
	}))
	t.Cleanup(srv.Close)
	// 白名单口径是裸主机名（不带端口），与 bridge / 动作实现的 Hostname() 判定一致。
	srvURL, _ := url.Parse(srv.URL)
	host := srvURL.Hostname() // 127.0.0.1

	pcfg := config.Plugin{AllowedHTTPHosts: []string{host}}
	reg, caller, _ := setup(t, pcfg)

	// 白名单内：完整响应收敛（status / headers / body）。
	out, err := call(t, reg, "http.request", `{"options":{"url":"`+srv.URL+`/ping"}}`)
	if err != nil || !strings.Contains(string(out), `"status":200`) ||
		!strings.Contains(string(out), `"body":"pong"`) || !strings.Contains(string(out), `"X-Marker":"yes"`) {
		t.Fatalf("白名单内请求应成功: %v %s", err, out)
	}

	// 白名单外（动作实现层的第二道闸，不经 bridge 判权也能拦住）。
	_, err = call(t, reg, "http.request", `{"options":{"url":"https://evil.test/x"}}`)
	if statusOf(err) != http.StatusForbidden {
		t.Fatalf("白名单外应 403: %v", err)
	}

	// 判权路径：Perm 未声明拒绝；声明后放行到真实请求。
	if _, err := caller.Call(context.Background(), []string{"action:call:storage"}, "http.request",
		json.RawMessage(`{"options":{"url":"`+srv.URL+`"}}`)); err == nil ||
		err.Error() != "forbidden action: http.request" {
		t.Fatalf("无 Perm 应越权拒绝: %v", err)
	}
	if _, err := caller.Call(context.Background(), []string{"action:call:http.request"}, "http.request",
		json.RawMessage(`{"options":{"url":"`+srv.URL+`"}}`)); err != nil {
		t.Fatalf("声明 Perm 后应放行: %v", err)
	}

	// 非 http/https scheme 拒绝。
	if _, err := call(t, reg, "http.request", `{"options":{"url":"ftp://`+host+`/x"}}`); statusOf(err) != http.StatusBadRequest {
		t.Fatalf("ftp scheme 应 400: %v", err)
	}
}

// TestHTTPRequestDialControlBlocksPrivateIP 用真 client（含 SSRF 拨号闸）验证：
// 目标是环回地址（httptest）时拨号被拒，动作收 502、错误信息点明私网段。
// 白名单放行（让请求走到拨号那一步），拦截由 Control 完成——两道闸各自生效。
func TestHTTPRequestDialControlBlocksPrivateIP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("should never be reached"))
	}))
	t.Cleanup(srv.Close)
	srvURL, _ := url.Parse(srv.URL)
	host := srvURL.Hostname() // 127.0.0.1

	reg, _, _ := setup(t, config.Plugin{AllowedHTTPHosts: []string{host}})
	_, err := call(t, reg, "http.request", `{"options":{"url":"`+srv.URL+`/x"}}`)
	if statusOf(err) != http.StatusBadGateway || !strings.Contains(err.Error(), "私网段") {
		t.Fatalf("真 client 应在拨号层阻断环回目标: %v", err)
	}
}

func TestIsPrivateIP(t *testing.T) {
	for _, ip := range []string{"10.1.2.3", "172.20.0.1", "192.168.1.1", "127.0.0.1", "169.254.169.254", "::1", "fc00::1"} {
		if !bootstrap.IsPrivateIPForTest(ip) {
			t.Fatalf("%s 应判为私网/保留段", ip)
		}
	}
	for _, ip := range []string{"8.8.8.8", "1.1.1.1", "2606:4700::1111"} {
		if bootstrap.IsPrivateIPForTest(ip) {
			t.Fatalf("%s 不该判为私网段", ip)
		}
	}
}

// 编译期锚定仓储接口形状（动作实现按它取数）。
var _ repository.AppSettingRepository = (*stubSettingRepo)(nil)
