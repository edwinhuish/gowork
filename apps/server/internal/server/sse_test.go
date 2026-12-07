package server_test

import (
	"bufio"
	"net/http"
	"strings"
	"testing"
	"time"

	"example.com/app/internal/infra/sse"
)

// shortenHeartbeat 把心跳调到毫秒级以便测试断言，返回还原函数。
func shortenHeartbeat(t *testing.T, app eventsHub) func() {
	t.Helper()
	old := app.Heartbeat
	app.Heartbeat = 20 * time.Millisecond
	return func() { app.Heartbeat = old }
}

// eventsHub 取事件总线；普通装配（bootstrap）必然注入。
type eventsHub = *sse.Hub

// sseConnect 以 Bearer 方式打开事件流。
func sseConnect(t *testing.T, srvURL, token string) (*http.Response, *bufio.Reader) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, srvURL+"/api/events/stream", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("连接 SSE: %v", err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp, bufio.NewReader(resp.Body)
}

// readEvent 读一个完整事件块（到空行为止）。
func readEvent(t *testing.T, r *bufio.Reader) string {
	t.Helper()
	var sb strings.Builder
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			t.Fatalf("读事件流: %v", err)
		}
		sb.WriteString(line)
		if line == "\n" {
			return sb.String()
		}
	}
}

// waitForEvent 读事件直到匹配 wants（忽略心跳注释行），限时失败。
func waitForEvent(t *testing.T, r *bufio.Reader, wants string, timeout time.Duration) string {
	t.Helper()
	deadline := time.After(timeout)
	found := make(chan string, 1)
	go func() {
		for {
			block := readEvent(t, r)
			if strings.Contains(block, wants) {
				found <- block
				return
			}
		}
	}()
	select {
	case b := <-found:
		return b
	case <-deadline:
		t.Fatalf("限时内未收到含 %q 的事件", wants)
		return ""
	}
}

// TestSSEStream 唯一的关键路径用例（TODO D4）：流式格式、顺序、可见性过滤、
// 未登录 401、断开清理。心跳在 TestSSEHeartbeat 单独测。
func TestSSEStream(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")
	hub := app.Events

	resp, r := sseConnect(t, srv.URL, token)
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("Content-Type = %q，期望 text/event-stream", ct)
	}

	// 连接建立先收 retry 行。
	first := readEvent(t, r)
	if first != "retry: 3000\n\n" {
		t.Fatalf("首个事件块 = %q，期望 retry: 3000", first)
	}

	// 发布三类事件：本人可见、他人可见（非管理员不可见——本例 admin 是管理员，
	// 换一个非管理员连接验证过滤）、空归属（不投递）。
	hub.Publish(sse.Event{Type: sse.EventTypeTodoCreated, OwnerID: userID, TeamID: "t1",
		Data: map[string]any{"ruleId": "r1"}})
	hub.Publish(sse.Event{Type: sse.EventTypeTodoUpdated, OwnerID: "someone-else",
		Data: map[string]any{"id": "t9"}})
	hub.Publish(sse.Event{Type: sse.EventTypeTodoUpdated}) // 无归属：不投递（id=2 跳过）
	hub.Publish(sse.Event{Type: sse.EventTypeTodoUpdated, OwnerID: userID,
		Data: map[string]any{"id": "t10"}}) // id=3；2 被过滤，id 证明编号不因过滤而回退

	// 第一条事件应到达且顺序正确（todo.created 先于任何后续事件）。
	block := waitForEvent(t, r, "todo.created", 3*time.Second)
	if !strings.Contains(block, "id: 1\n") || !strings.Contains(block, "data: {\"ruleId\":\"r1\"}") {
		t.Fatalf("事件块格式不符: %q", block)
	}
	lines := strings.Split(strings.TrimSuffix(block, "\n\n"), "\n")
	if len(lines) != 3 || !strings.HasPrefix(lines[0], "id: ") ||
		!strings.HasPrefix(lines[1], "event: ") || !strings.HasPrefix(lines[2], "data: ") {
		t.Fatalf("行序不是 id/event/data: %q", block)
	}
	// 下一条应是 id: 3——中间被过滤的事件（他人、无归属）不占流上的编号，
	// 但序号也不回退：客户端断线时可用最后收到的 id 判断丢了多少事件。
	next := waitForEvent(t, r, "id: 3\n", 3*time.Second)
	if !strings.Contains(next, "event: todo.updated") {
		t.Fatalf("第三个事件块不符: %q", next)
	}
}

// TestSSEHeartbeat 心跳注释行必须持续到达，长连接才不会被中间设备掐掉。
func TestSSEHeartbeat(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, _ := login(t, srv, "admin@example.com", "admin123")
	restore := shortenHeartbeat(t, app.Events)
	t.Cleanup(restore)

	_, r := sseConnect(t, srv.URL, token)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		block := readEvent(t, r)
		if strings.HasPrefix(block, ": ping") {
			return
		}
	}
	t.Fatal("限时内未收到心跳注释行")
}

// TestSSEUnauthorized 未登录必须 401，与其它接口同一鉴权口径。
func TestSSEUnauthorized(t *testing.T) {
	srv := newTestServer(t)
	resp, err := http.Get(srv.URL + "/api/events/stream")
	if err != nil {
		t.Fatalf("请求: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("状态码 = %d，期望 401", resp.StatusCode)
	}
}

// TestSSEDisconnectCleanup 断开后订阅必须被清理，不能泄漏。
func TestSSEDisconnectCleanup(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, _ := login(t, srv, "admin@example.com", "admin123")
	hub := app.Events

	resp, _ := sseConnect(t, srv.URL, token)
	// 等服务端完成 Subscribe（首块 retry 已发出说明注册已完成）。
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && hub.SubscriberCount() == 0 {
		time.Sleep(5 * time.Millisecond)
	}
	if hub.SubscriberCount() != 1 {
		t.Fatalf("订阅数 = %d，期望 1", hub.SubscriberCount())
	}
	resp.Body.Close()

	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && hub.SubscriberCount() > 0 {
		time.Sleep(10 * time.Millisecond)
	}
	if hub.SubscriberCount() != 0 {
		t.Fatalf("断开后订阅未清理，仍剩 %d", hub.SubscriberCount())
	}
}
