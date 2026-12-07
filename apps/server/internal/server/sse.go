package server

import (
	"fmt"
	"net/http"
	"time"

	"example.com/app/internal/infra/sse"
	"example.com/app/internal/server/ctxs"
)

// sseStreamPath 是 SSE 流式端点的唯一路径。不进 OpenAPI：它不是 JSON 接口，
// 挂进文档只会误导（与插件段 /x/ 同一待遇），契约见 docs/contracts/api.md 的 SSE 一节。
const sseStreamPath = "/api/events/stream"

// sseHandler 是 SSE 的 HTTP 出口：鉴权（中间件链已带 middleware.Auth）、
// 写流式响应头、登记订阅、把总线事件与心跳循环写到连接上。
//
// 刻意不走 Fuego：Fuego 的序列化钩子会把任何返回值折成一段 JSON
// （envelope.go 的 serialize），SSE 需要的是长连接上按块写的 text/event-stream，
// 两者互斥。所以端点像插件段一样直接注册在 mux 上，并在路由链上
// 规避 RequestTimeout（30s 会掐断长连接，见 router.go 的装配注释）。
type sseHandler struct {
	hub *sse.Hub
}

// NewSSEHandler 构造 SSE 流式端点。
func NewSSEHandler(hub *sse.Hub) *sseHandler { return &sseHandler{hub: hub} }

func (h *sseHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	actor, ok := ctxs.ActorFrom(r.Context())
	if !ok {
		// Auth 中间件已保证登录，这条是防御：身份缺失时按 401 处理而不是 panic。
		http.Error(w, `{"message":"未登录"}`, http.StatusUnauthorized)
		return
	}

	flusher := http.NewResponseController(w)
	// 响应被中间件的包装器包了一层（writeTracker 等不实现 http.Flusher）：
	// ResponseController 会按 Unwrap 一层层剥到底层 writer 再 Flush，
	// 直接对 w 做类型断言会误判成不支持流式。若底层真不支持 Flush，
	// 第一次 Flush 会返回错误，走统一的断开处理。

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	// 反代（nginx 默认会缓冲响应）会吞掉事件块：X-Accel-Buffering 关掉它。
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	// retry 让浏览器断线后等 3s 再重连，与 Node 端一致；首块先发，
	// 客户端哪怕一条业务事件都没收到也能拿到重连语义。
	if _, err := fmt.Fprintf(w, "retry: %d\n\n", 3000); err != nil {
		return
	}
	if err := flusher.Flush(); err != nil {
		return
	}

	sub, unsubscribe := h.hub.Subscribe(actor.UserID, actor.TeamID(), actor.IsAdmin())
	defer unsubscribe()

	// 连接生命周期由请求 ctx 决定：客户端断开时 http.Server 会取消 ctx，
	// 循环退出，defer 完成退订——不存在「连接没了订阅还在」的泄漏路径。
	ctx := r.Context()
	heartbeat := time.NewTicker(h.hub.Heartbeat)
	defer heartbeat.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case block := <-sub.Events():
			if _, err := w.Write(block); err != nil {
				return
			}
			if err := flusher.Flush(); err != nil {
				return
			}
		case <-heartbeat.C:
			// SSE 注释行（冒号开头）不是事件，客户端解析时会跳过；
			// 它的作用是让中间的代理设备知道这条连接还活着。
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			if err := flusher.Flush(); err != nil {
				return
			}
		}
	}
}
