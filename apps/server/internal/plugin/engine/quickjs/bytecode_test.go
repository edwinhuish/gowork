package quickjs_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	qjsimp "example.com/app/internal/plugin/engine"
	"example.com/app/internal/plugin/engine/quickjs"
)

// cacheEngine 构造启用缓存目录的 quickjs 引擎（独立于全局工厂注册表）。
func cacheEngine(t *testing.T, dir string) qjsimp.Engine {
	t.Helper()
	e := quickjs.New()
	type cacher interface{ SetCacheDir(string) }
	if c, ok := e.(cacher); ok {
		c.SetCacheDir(dir)
	}
	return e
}

// initRT 是 engine_test 的 initTestRuntime 的缓存感知版本（自管引擎与清理）。
func initRT(t *testing.T, e qjsimp.Engine, bundle string) *qjsimp.Runtime {
	t.Helper()
	rt, err := qjsimp.InitRuntime(e, []byte(bundle), qjsimp.RuntimeOptions{
		Name:    "note",
		Version: "1.0.0",
	}, 10*time.Second)
	if err != nil {
		t.Fatalf("InitRuntime: %v", err)
	}
	return rt
}

const cacheBundle = `
__plugin.onRequest = function (req) {
  return { status: 200, headers: {}, body: "cache-ok:" + req.path };
};`

func reqJSON(path string) string {
	return `{"method":"GET","path":"` + path + `","query":{},"headers":{},"body":""}`
}

// TestBytecodeCacheHit：首次装载写缓存，二次装载读缓存且功能一致。
func TestBytecodeCacheHit(t *testing.T) {
	dir := t.TempDir()
	rt := initRT(t, cacheEngine(t, dir), cacheBundle)
	rt.Close()

	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) == 0 {
		t.Fatalf("首次装载应写缓存: err=%v entries=%d", err, len(entries))
	}
	cached := entries[0].Name()
	if !strings.HasSuffix(cached, ".jsc") {
		t.Fatalf("缓存文件名不对: %s", cached)
	}

	e := cacheEngine(t, dir)
	rt2 := initRT(t, e, cacheBundle)
	frame, _, err := rt2.InvokeHTTP(t.Context(), reqJSON("/a"))
	rt2.Close()
	if err != nil {
		t.Fatalf("缓存路径 InvokeHTTP: %v", err)
	}
	if !strings.Contains(frame, "cache-ok:/a") {
		t.Fatalf("缓存执行结果不对: %q", frame)
	}
}

// TestBytecodeCacheMiss：缓存目录无文件（未命中）时源码编译并补写缓存。
func TestBytecodeCacheMiss(t *testing.T) {
	dir := t.TempDir()
	rt := initRT(t, cacheEngine(t, dir), cacheBundle)
	rt.Close()
	// 清空模拟「缓存不存在」。
	files, _ := filepath.Glob(filepath.Join(dir, "*.jsc"))
	for _, f := range files {
		_ = os.Remove(f)
	}
	e := cacheEngine(t, dir)
	rt2 := initRT(t, e, cacheBundle)
	frame, _, err := rt2.InvokeHTTP(t.Context(), reqJSON("/miss"))
	rt2.Close()
	if err != nil {
		t.Fatalf("未命中回退装载: %v", err)
	}
	if !strings.Contains(frame, "cache-ok:/miss") {
		t.Fatalf("结果不对: %q", frame)
	}
	files2, _ := filepath.Glob(filepath.Join(dir, "*.jsc"))
	if len(files2) == 0 {
		t.Fatal("未命中后应重写缓存")
	}
}

// TestBytecodeCacheCorruptFallback：篡改缓存字节 → sha256 校验不过 → 回退
// 源码编译成功，并重写缓存。
func TestBytecodeCacheCorruptFallback(t *testing.T) {
	dir := t.TempDir()
	rt := initRT(t, cacheEngine(t, dir), cacheBundle)
	rt.Close()
	files, _ := filepath.Glob(filepath.Join(dir, "*.jsc"))
	if len(files) != 1 {
		t.Fatalf("应恰好一个缓存文件: %v", files)
	}
	raw, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	// 破坏首行之后的第一个字节（sha256 头保留 → 走到完整性比对不过）。
	i := 64 + 1
	if i >= len(raw) {
		i = len(raw) - 1
	}
	raw[i] ^= 0xff
	if err := os.WriteFile(files[0], raw, 0o644); err != nil {
		t.Fatal(err)
	}
	e := cacheEngine(t, dir)
	rt2 := initRT(t, e, cacheBundle)
	frame, _, err := rt2.InvokeHTTP(t.Context(), reqJSON("/corrupt"))
	rt2.Close()
	if err != nil {
		t.Fatalf("损坏缓存应回退源码编译成功: %v", err)
	}
	if !strings.Contains(frame, "cache-ok:/corrupt") {
		t.Fatalf("回退结果不对: %q", frame)
	}
}

// TestBytecodeCacheVersionMismatch：key 含引擎版本，换版本（模拟）即新文件。
// 直接验证 key 对源码变化敏感（同目录两份源码两个缓存文件，互不命中）。
func TestBytecodeCacheSourceSensitive(t *testing.T) {
	dir := t.TempDir()
	rt := initRT(t, cacheEngine(t, dir), cacheBundle)
	rt.Close()
	rt2 := initRT(t, cacheEngine(t, dir), cacheBundle+"\nvar extra = 1;")
	rt2.Close()
	files, _ := filepath.Glob(filepath.Join(dir, "*.jsc"))
	if len(files) != 2 {
		t.Fatalf("不同源码应产生两个缓存项: %d", len(files))
	}
}
