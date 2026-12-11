package capabilities_test

import (
	"encoding/json"
	"strings"
	"testing"

	"example.com/app/internal/plugin/capabilities"
	"example.com/app/internal/plugin/sandbox"
)

// TestCatalogConsistent 目录自洽：动作唯一、命名空间不与保留字冲突（storage/
// crm/secret/job/http 是目录已占用的业务命名空间，豁免——与包 init 的规则一致）、
// 每个方法的签名文本都包含它的全部位置参数名（Sig 与 Params 不得漂移）。
func TestCatalogConsistent(t *testing.T) {
	reserved := make(map[string]bool, len(capabilities.Reserved))
	for _, r := range capabilities.Reserved {
		reserved[r] = true
	}
	used := make(map[string]bool, len(capabilities.Catalog))
	for _, c := range capabilities.Catalog {
		used[c.NS] = true
	}
	seenNS := make(map[string]bool)
	seenAction := make(map[string]bool)
	for _, c := range capabilities.Catalog {
		if c.NS == "" {
			t.Fatal("能力命名空间为空")
		}
		if reserved[c.NS] && !used[c.NS] {
			t.Fatalf("命名空间 %s 与保留字冲突", c.NS)
		}
		if seenNS[c.NS] {
			t.Fatalf("命名空间 %s 重复登记", c.NS)
		}
		seenNS[c.NS] = true
		if c.Perm == "" {
			t.Fatalf("能力 %s 缺权限要求", c.NS)
		}
		if len(c.Methods) == 0 {
			t.Fatalf("能力 %s 没有任何方法", c.NS)
		}
		for _, m := range c.Methods {
			if seenAction[m.Action] {
				t.Fatalf("动作 %s 重复登记", m.Action)
			}
			seenAction[m.Action] = true
			if !strings.HasPrefix(m.Action, c.NS+".") {
				t.Fatalf("动作 %s 不属于命名空间 %s 的前缀", m.Action, c.NS)
			}
			if m.Name == "" || m.Sig == "" || m.Doc == "" {
				t.Fatalf("动作 %s 的 Name/Sig/Doc 不完整", m.Action)
			}
			for _, p := range m.Params {
				if !strings.Contains(m.Sig, p) {
					t.Fatalf("动作 %s 的签名 %q 缺参数 %s", m.Action, m.Sig, p)
				}
			}
		}
	}
	for _, ns := range []string{"storage", "crm", "secret", "job", "http"} {
		if !seenNS[ns] {
			t.Fatalf("目录缺业务能力 %s: got %v", ns, seenNS)
		}
	}
}

func TestPermOf(t *testing.T) {
	for _, c := range capabilities.Catalog {
		for _, m := range c.Methods {
			if got := capabilities.PermOf(m.Action); got != c.Perm {
				t.Fatalf("PermOf(%s) = %q, want %q", m.Action, got, c.Perm)
			}
		}
	}
	if got := capabilities.PermOf("host.ping"); got != "" {
		t.Fatalf("未入目录的动作应返回空: got %q", got)
	}
}

// TestGranted 用 whatsapp 插件的真实权限串验证：两个能力都授权；只声明
// action:call:storage 时只有 storage；全无声明时一个都没有。
// secret 是参数化权限（secret:<key> 逐 key 声明），单独一组用例见 TestGrantedSecret。
func TestGranted(t *testing.T) {
	whatsapp := []string{"action:call:crm.customer", "action:call:storage"}
	grants := capabilities.Granted(whatsapp)
	if len(grants) != 2 {
		t.Fatalf("whatsapp 应授权两个能力: %+v", grants)
	}
	byNS := make(map[string]capabilities.Grant, len(grants))
	for _, g := range grants {
		byNS[g.NS] = g
	}
	st, ok := byNS["storage"]
	if !ok {
		t.Fatalf("storage 未授权: %+v", grants)
	}
	if len(st.Methods) != 2 {
		t.Fatalf("storage 方法数不对: %+v", st)
	}
	if _, ok := byNS["crm"]; !ok {
		t.Fatalf("crm 未授权: %+v", grants)
	}

	onlyStorage := capabilities.Granted([]string{"action:call:storage"})
	if len(onlyStorage) != 1 || onlyStorage[0].NS != "storage" {
		t.Fatalf("只声明 storage 应只授权 storage: %+v", onlyStorage)
	}

	if grants := capabilities.Granted(nil); len(grants) != 0 {
		t.Fatalf("无声明不应有任何授权: %+v", grants)
	}
	// 声明 ⊇ 要求（段边界前缀）：能力级声明与更宽的祖先前缀都覆盖 Perm；
	// 窄的动作级声明（crm.customer.get）不覆盖宽要求（crm.customer）——目录
	// 把判权键从动作名升级为能力名后，只声明单个动作的插件会被拒（预期破坏，
	// 插件须改声明能力级权限串）。
	if grants := capabilities.Granted([]string{"action:call:crm.customer.get"}); len(grants) != 0 {
		t.Fatalf("窄的动作级声明不应覆盖能力级 Perm: %+v", grants)
	}
	if grants := capabilities.Granted([]string{"action:call:crm"}); len(grants) != 1 || grants[0].NS != "crm" {
		t.Fatalf("祖先前缀声明应覆盖 crm 能力: %+v", grants)
	}
}

// TestGrantedSecret secret 是参数化权限：manifest 逐 key 声明 secret:<key>，
// 授权把声明到的 key 集合带回 Grant.Keys；声明集为空（或只有宽的 action:call:secret）
// 一律不授权——没有「全量密钥」这种粗粒度声明。
func TestGrantedSecret(t *testing.T) {
	perms := []string{"secret:twilio_auth_token", "secret:smtp_password", "action:call:crm.customer"}
	grants := capabilities.Granted(perms)
	var secret *capabilities.Grant
	for i := range grants {
		if grants[i].NS == "secret" {
			secret = &grants[i]
		}
	}
	if secret == nil {
		t.Fatalf("声明了两个 key 应授权 secret: %+v", grants)
	}
	if len(secret.Methods) != 1 || secret.Methods[0].Action != "secret.get" {
		t.Fatalf("secret 方法清单不对: %+v", secret.Methods)
	}
	keys := make(map[string]bool, len(secret.Keys))
	for _, k := range secret.Keys {
		keys[k] = true
	}
	if len(keys) != 2 || !keys["smtp_password"] || !keys["twilio_auth_token"] {
		t.Fatalf("Grant.Keys 应携带声明到的 key: %v", secret.Keys)
	}

	// 宽声明 action:call:secret 与参数化口径不符，不授权。
	if grants := capabilities.Granted([]string{"action:call:secret"}); len(grants) != 0 {
		t.Fatalf("action:call:secret 不该授权参数化能力: %+v", grants)
	}
	// 一个 key 都没声明：不授权（其余能力照常）。
	if grants := capabilities.Granted([]string{"action:call:storage"}); len(grants) != 1 || grants[0].NS != "storage" {
		t.Fatalf("secret 未声明不应授权: %+v", grants)
	}
}

func TestGrantedJSON(t *testing.T) {
	if got := capabilities.GrantedJSON(nil); got != "[]" {
		t.Fatalf("空清单应返回 []: got %s", got)
	}
	var grants []map[string]any
	if err := json.Unmarshal([]byte(capabilities.GrantedJSON([]string{"action:call:storage"})), &grants); err != nil {
		t.Fatalf("GrantedJSON 不是合法 JSON: %v", err)
	}
	if len(grants) != 1 || grants[0]["ns"] != "storage" {
		t.Fatalf("授权清单形状不对: %v", grants)
	}
	methods, ok := grants[0]["methods"].([]any)
	if !ok || len(methods) != 2 {
		t.Fatalf("storage 方法清单形状不对: %v", grants[0]["methods"])
	}
	m0 := methods[0].(map[string]any)
	if m0["name"] != "read" || m0["action"] != "storage.read" {
		t.Fatalf("方法条目形状不对: %v", m0)
	}
	params, ok := m0["params"].([]any)
	if !ok || len(params) != 1 || params[0] != "key" {
		t.Fatalf("params 形状不对: %v", m0["params"])
	}

	// 参数化能力：keys 携带声明到的密钥清单。
	if err := json.Unmarshal([]byte(capabilities.GrantedJSON([]string{"secret:twilio_auth_token"})), &grants); err != nil {
		t.Fatalf("GrantedJSON 不是合法 JSON: %v", err)
	}
	if len(grants) != 1 || grants[0]["ns"] != "secret" || grants[0]["keys"] == nil {
		t.Fatalf("secret 授权应带 keys: %v", grants)
	}
}

// TestAllowsCallSanity 锚定 capabilities 依赖的 sandbox 前缀语义
// （权限串是段边界前缀匹配，不是子串匹配）。
func TestAllowsCallSanity(t *testing.T) {
	if !sandbox.AllowsCall([]string{"action:call:crm.customer"}, "crm.customer") {
		t.Fatal("能力级声明应覆盖自身")
	}
	if sandbox.AllowsCall([]string{"action:call:crm.custom"}, "crm.customer") {
		t.Fatal("非段边界前缀不应覆盖")
	}
}
