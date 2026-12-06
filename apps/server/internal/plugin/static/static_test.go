package static_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/app/internal/plugin/static"
)

func TestScanAndResolve(t *testing.T) {
	dir := t.TempDir()
	pub := filepath.Join(dir, "public")
	if err := os.MkdirAll(filepath.Join(pub, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"index.html":     "<h1>hi</h1>",
		"assets/app.css": "body{}",
	} {
		if err := os.WriteFile(filepath.Join(pub, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	snap, err := static.Scan(dir, "public")
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Files) != 2 {
		t.Fatalf("快照应有 2 个文件，实际 %d", len(snap.Files))
	}
	p, err := snap.Resolve("assets/app.css")
	if err != nil {
		t.Fatalf("快照内的文件应放行: %v", err)
	}
	if !strings.HasSuffix(p, filepath.Join("public", "assets", "app.css")) {
		t.Fatalf("Resolve 路径不对: %s", p)
	}
	if _, err := snap.Resolve("not-in-snapshot.txt"); err == nil {
		t.Fatal("快照外的文件应拒绝（运行期新增不生效）")
	}
	for _, name := range []string{"../plugin.json", "/etc/passwd", ".."} {
		if _, err := snap.Resolve(name); err == nil {
			t.Errorf("路径 %q 应拒绝", name)
		}
	}
}

func TestScanMissingPublic(t *testing.T) {
	snap, err := static.Scan(t.TempDir(), "public")
	if err != nil {
		t.Fatalf("无 public/ 目录不应报错: %v", err)
	}
	if len(snap.Files) != 0 {
		t.Fatal("快照应为空")
	}
}

func TestScanQuota(t *testing.T) {
	dir := t.TempDir()
	pub := filepath.Join(dir, "public")
	if err := os.MkdirAll(pub, 0o755); err != nil {
		t.Fatal(err)
	}
	big := strings.Repeat("x", int(9<<20)) // 9MB > 8MB 单文件上限
	if err := os.WriteFile(filepath.Join(pub, "big.bin"), []byte(big), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := static.Scan(dir, "public"); err == nil {
		t.Fatal("超单文件上限应拒绝加载")
	}
}
