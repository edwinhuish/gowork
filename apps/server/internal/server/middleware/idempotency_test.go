package middleware_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/server/middleware"
)

// fakeKV 是内存 KVStore：按 Idempotency 的失败模式要求支持注入故障。
type fakeKV struct {
	mu     sync.Mutex
	m      map[string]string
	getErr error
	setErr error
}

func newFakeKV() *fakeKV { return &fakeKV{m: map[string]string{}} }

func (f *fakeKV) Get(_ context.Context, key string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.getErr != nil {
		return "", f.getErr
	}
	return f.m[key], nil
}

func (f *fakeKV) Set(_ context.Context, key, value string, _ time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.setErr != nil {
		return f.setErr
	}
	f.m[key] = value
	return nil
}

func (f *fakeKV) Del(_ context.Context, keys ...string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, k := range keys {
		delete(f.m, k)
	}
	return nil
}

// testLogger 给被测中间件一个丢弃输出的 logger。
func testLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// reqFor 构造一个带 actor 的请求（模拟 Auth 之后的上下文）。
func reqFor(userID, key string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/api/todos", nil)
	if key != "" {
		r.Header.Set(middleware.HeaderIdempotencyKey, key)
	}
	if userID != "" {
		r = r.WithContext(ctxs.WithActor(r.Context(), &ctxs.Principal{UserID: userID}))
	}
	return r
}

// runMiddle 执行一遍幂等中间件，返回记录到的响应。
func runMiddle(t *testing.T, store middleware.KVStore, r *http.Request, next http.HandlerFunc) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	handler := middleware.Idempotency(testLogger(), store, 24*time.Hour)(next)
	handler.ServeHTTP(w, r)
	return w
}

func TestIdempotencyReplayReturnsFirstResponse(t *testing.T) {
	store := newFakeKV()
	calls := 0
	next := func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"data":{"id":1}}`))
	}

	first := runMiddle(t, store, reqFor("u1", "abc"), next)
	if first.Code != http.StatusCreated || calls != 1 {
		t.Fatalf("首次请求应原样执行: code=%d calls=%d", first.Code, calls)
	}

	replay := runMiddle(t, store, reqFor("u1", "abc"), next)
	if replay.Code != http.StatusCreated || calls != 1 {
		t.Fatalf("重放不应执行下游: code=%d calls=%d", replay.Code, calls)
	}
	if got := replay.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("重放响应缺 Content-Type: %q", got)
	}
	if replay.Body.String() != first.Body.String() {
		t.Fatalf("重放响应体应与首次一致: %q vs %q", replay.Body.String(), first.Body.String())
	}
}

func TestIdempotencyDifferentUserOrPathIsIndependent(t *testing.T) {
	store := newFakeKV()
	calls := 0
	next := func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusOK)
	}
	runMiddle(t, store, reqFor("u1", "abc"), next)

	// 不同用户同键：不是重放，应执行。
	runMiddle(t, store, reqFor("u2", "abc"), next)
	if calls != 2 {
		t.Fatalf("不同用户同键应独立执行: calls=%d", calls)
	}

	// 同用户同键、不同路径：不是重放。
	r := httptest.NewRequest(http.MethodPost, "/api/other", nil)
	r.Header.Set(middleware.HeaderIdempotencyKey, "abc")
	r = r.WithContext(ctxs.WithActor(r.Context(), &ctxs.Principal{UserID: "u1"}))
	runMiddle(t, store, r, next)
	if calls != 3 {
		t.Fatalf("不同路径同键应独立执行: calls=%d", calls)
	}
}

func TestIdempotencyWithoutKeyPassesThrough(t *testing.T) {
	store := newFakeKV()
	calls := 0
	next := func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusOK)
	}
	runMiddle(t, store, reqFor("u1", ""), next)
	runMiddle(t, store, reqFor("u1", ""), next)
	if calls != 2 {
		t.Fatalf("无键请求每次都应执行: calls=%d", calls)
	}
}

func TestIdempotencyOversizedKeyRejected(t *testing.T) {
	store := newFakeKV()
	w := runMiddle(t, store, reqFor("u1", string(make([]byte, 201))), func(http.ResponseWriter, *http.Request) {
		t.Fatal("坏键不应到达下游")
	})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("超长键应 400: code=%d", w.Code)
	}
}

func TestIdempotencyFailsOpenOnCacheError(t *testing.T) {
	store := newFakeKV()
	store.setErr = errors.New("cache down")
	calls := 0
	next := func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusOK)
	}
	runMiddle(t, store, reqFor("u1", "abc"), next)
	if calls != 1 {
		t.Fatalf("缓存写入失败应放行执行: calls=%d", calls)
	}
}

func TestIdempotencyDisabledPassesThrough(t *testing.T) {
	w := httptest.NewRecorder()
	calls := 0
	next := func(http.ResponseWriter, *http.Request) { calls++ }
	middleware.Idempotency(testLogger(), newFakeKV(), 0)(http.HandlerFunc(next)).
		ServeHTTP(w, reqFor("u1", string(make([]byte, 500))))
	if calls != 1 {
		t.Fatalf("关闭态应完全放行（含坏键）: calls=%d", calls)
	}
}
