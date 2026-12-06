package manifest_test

import (
	"os"
	"path/filepath"
	"testing"

	"example.com/app/internal/plugin/manifest"
)

func writePlugin(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const validJSON = `{"name":"note","version":"1.0.0","permissions":["net:http:api.example.test"],"routes":[{"method":"GET","path":"/hello","action":"crm.customer.get"}]}`

func TestParseValid(t *testing.T) {
	dir := writePlugin(t, map[string]string{"plugin.json": validJSON})
	m, err := manifest.Load(dir)
	if err != nil {
		t.Fatalf("合法 manifest 被拒绝: %v", err)
	}
	if m.Runtime != manifest.RuntimeDefault || m.HasCode {
		t.Fatalf("runtime=%s hasCode=%v，期望 default / false", m.Runtime, m.HasCode)
	}
}

func TestRejectForbiddenRuntimes(t *testing.T) {
	for _, rt := range []string{"goja", "quickjs", "none", "embedded", "inproc", "sandbox"} {
		dir := writePlugin(t, map[string]string{
			"plugin.json": `{"name":"x","version":"1.0.0","runtime":"` + rt + `","actions":["a.b.c"]}`,
			"index.js":    `export default {}`,
		})
		if _, err := manifest.Load(dir); err == nil {
			t.Fatalf("runtime=%q 应被拒绝（不是 manifest 词汇）", rt)
		}
	}
}

func TestRejectStaticWithActions(t *testing.T) {
	// 没有 entry 却声明 actions：静态插件没有执行体，拒绝。
	dir := writePlugin(t, map[string]string{
		"plugin.json": `{"name":"x","version":"1.0.0","actions":["a.b.c"]}`,
	})
	if _, err := manifest.Load(dir); err == nil {
		t.Fatal("无 entry 声明 actions 应被拒绝")
	}
}

func TestRejectNoOutlet(t *testing.T) {
	// 没有 entry、没有 routes、也没有 public/：没有任何可用出口。
	dir := writePlugin(t, map[string]string{
		"plugin.json": `{"name":"x","version":"1.0.0"}`,
	})
	if _, err := manifest.Load(dir); err == nil {
		t.Fatal("三无 manifest 应被拒绝")
	}
}

func TestEntryMustExist(t *testing.T) {
	dir := writePlugin(t, map[string]string{
		"plugin.json": `{"name":"x","version":"1.0.0","entry":"index.js"}`,
	})
	if _, err := manifest.Load(dir); err == nil {
		t.Fatal("entry 不存在应被拒绝")
	}
}

func TestEntryTraversalRejected(t *testing.T) {
	dir := writePlugin(t, map[string]string{
		"plugin.json": `{"name":"x","version":"1.0.0","entry":"../evil.js"}`,
		"evil.js":     `// outside`,
	})
	if _, err := manifest.Load(dir); err == nil {
		t.Fatal("entry 逃出包根应被拒绝")
	}
}

func TestNodeJSRequiresEntry(t *testing.T) {
	dir := writePlugin(t, map[string]string{
		"plugin.json": `{"name":"x","version":"1.0.0","runtime":"nodejs"}`,
	})
	if _, err := manifest.Load(dir); err == nil {
		t.Fatal("runtime=nodejs 无 entry 应被拒绝")
	}
}

func TestBadNamesAndVersions(t *testing.T) {
	cases := []string{
		`{"name":"BadName","version":"1.0.0"}`,
		`{"name":"x","version":"1.0"}`,
		`{"name":"","version":"1.0.0"}`,
	}
	for _, body := range cases {
		dir := writePlugin(t, map[string]string{"plugin.json": body})
		if _, err := manifest.Load(dir); err == nil {
			t.Fatalf("应被拒绝: %s", body)
		}
	}
}

func TestReservedPublicSegment(t *testing.T) {
	dir := writePlugin(t, map[string]string{
		"plugin.json": `{"name":"x","version":"1.0.0","routes":[{"method":"GET","path":"/public/x","action":"a.b.c"}]}`,
	})
	if _, err := manifest.Load(dir); err == nil {
		t.Fatal("routes 占用保留段 public 应被拒绝")
	}
}

func TestPublicDirDetected(t *testing.T) {
	dir := writePlugin(t, map[string]string{
		"plugin.json":  `{"name":"x","version":"1.0.0","routes":[{"method":"GET","path":"/hi","action":"a.b.c"}]}`,
		"public/a.txt": "hi",
	})
	m, err := manifest.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if m.PublicDir != "public" {
		t.Fatalf("PublicDir=%q，期望 public", m.PublicDir)
	}
}
