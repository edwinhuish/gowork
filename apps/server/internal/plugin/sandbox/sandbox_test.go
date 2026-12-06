package sandbox_test

import (
	"testing"

	"example.com/app/internal/plugin/sandbox"
)

func TestKnows(t *testing.T) {
	known := []string{
		"net:http", "net:http:api.example.test", "net:tls:insecure",
		"fs:read:data", "fs:write:tmp",
		"cache:kv", "job:enqueue", "action:call:crm.customer.get", "secrets:stripe_key",
	}
	for _, p := range known {
		if !sandbox.Knows(p) {
			t.Errorf("权限串 %q 应该是已知词汇", p)
		}
	}
	for _, p := range []string{"db:query", "eval:any", ""} {
		if sandbox.Knows(p) {
			t.Errorf("权限串 %q 不该是已知词汇（没有数据库权限这一类）", p)
		}
	}
}

func TestAllowsNetHostSegmentBoundary(t *testing.T) {
	perms := []string{"net:http:api.example.test"}
	if !sandbox.AllowsNetHost(perms, "api.example.test") {
		t.Fatal("同主机应放行")
	}
	if !sandbox.AllowsNetHost(perms, "v2.api.example.test") {
		t.Fatal("子域名应放行（按段边界的前缀匹配）")
	}
	if sandbox.AllowsNetHost(perms, "api.example.test.evil.test") {
		t.Fatal("后缀拼接攻击必须拒绝")
	}
	if sandbox.AllowsNetHost(perms, "example.test") {
		t.Fatal("父域不该被子域权限覆盖")
	}
}

func TestAllowsPath(t *testing.T) {
	perms := []string{"fs:read:data", "fs:write:tmp"}
	if !sandbox.AllowsPath(perms, "data/sub/file.json", false) {
		t.Fatal("read:data 子路径读应放行")
	}
	if sandbox.AllowsPath(perms, "data", true) {
		t.Fatal("只有 read 权限不应放行写")
	}
	if !sandbox.AllowsPath(perms, "tmp/out.txt", true) {
		t.Fatal("write:tmp 写应放行")
	}
	for _, p := range []string{"public/x", "../etc/passwd", "/etc/passwd"} {
		if sandbox.AllowsPath(perms, p, false) {
			t.Errorf("路径 %q 不该放行", p)
		}
	}
}

func TestAllowsCall(t *testing.T) {
	perms := []string{"action:call:crm.customer"}
	if !sandbox.AllowsCall(perms, "crm.customer.get") {
		t.Fatal("前缀按段边界应放行 crm.customer.get")
	}
	if sandbox.AllowsCall(perms, "crm.customerEvil.get") {
		t.Fatal("非段边界的前缀必须拒绝")
	}
	if sandbox.AllowsCall(perms, "crm") {
		t.Fatal("父域不该被前缀覆盖")
	}
}

func TestSecretKeys(t *testing.T) {
	got := sandbox.SecretKeys([]string{"secrets:stripe_key", "net:http"})
	if len(got) != 1 || got[0] != "stripe_key" {
		t.Fatalf("SecretKeys = %v", got)
	}
}
