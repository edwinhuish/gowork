// Package sse 是进程内 SSE 事件总线：业务侧 Publish，HTTP 流式端点 Subscribe。
//
// 为什么放 infra 而不是 server：service 层要在这里发事件（提醒规则生成待办），
// 而 service 不能反向依赖 server 包——infra 与 scheduler 同级，service 已有
// import infra 的先例。本包只依赖标准库，不知道 HTTP 与鉴权的存在；
// 流式端点（鉴权、headers、心跳写出）在 internal/server/sse.go。
//
// 与 Node 端的对应关系（apps/server/docs/TODO D4 调研结论）：Node 的 SSE
// 端点（prospect-runs / website-probe / agent plan / WhatsApp QR）都是
// 「一个业务动作自带一条流」，事件写入随动作落库，没有全局总线。GoWork
// 把它改进为**全局总线 + 按身份过滤**：一处挂载、多个事件类别复用，
// 这是 D5 同款的「允许重设计」，差异已登记进契约（docs/contracts/api.md
// SSE 一节）。wire 格式保持与 Node 一致：`id:` / `event:` / `data:` 行 +
// 连接建立时先发 `retry: 3000`，心跳 `: ping` 注释行。
package sse

import (
	"encoding/json"
	"fmt"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// 事件类型登记处。已接真实事件源的只有 todo.created（提醒规则调度生成待办，
// 见 service.reminderWriteService.RunRuleNow）；其余是骨架常量：接业务时
// 直接引用，不要在调用点写字符串字面量，避免同一事件两个名字。
const (
	// EventTypeTodoCreated 是站内待办被创建（当前只有提醒规则调度这一条真实来源）。
	EventTypeTodoCreated = "todo.created"
	// 骨架：待办更新 / 提醒手工运行，接业务时补 Publish 调用点。
	EventTypeTodoUpdated = "todo.updated"
	EventTypeReminderRun = "reminder.run"
)

// DefaultHeartbeat 是心跳间隔，对齐 Node 端 SSE 的 15s。
//
// 可变而不是常量：流式测试要验证「心跳真的会到」，15s 级的等待在单测里
// 不可接受；测试把它调小再还原（见 internal/server/sse_test.go）。
// 生产路径不改它。
var DefaultHeartbeat = 15 * time.Second

// retryAfter 对齐 Node 端的 retry: 3000：连接断开后浏览器等 3s 再重连。
const retryAfter = 3000

// subscriberBuffer 是单个订阅者的事件缓冲。满了就丢事件而不是阻塞发布方：
// SSE 是尽力而为的推送，客户端断线重连后由它自己刷新列表兜底，
// 不能因为一个僵死连接拖住整个 Publish。
const subscriberBuffer = 64

// Event 是一次待广播的业务事件。
type Event struct {
	// Type 是事件类型（见上方常量登记处）。
	Type string
	// OwnerID / TeamID 用于投递过滤：属于谁的数据、哪个团队的数据。
	// 两个都为空的事件不投递给任何人（防御：没登记归属的事件不该发）。
	OwnerID string
	TeamID  string
	// Data 是事件负载，Publish 时序列化成一行 JSON。
	Data any
}

// Subscriber 是一条活跃的 SSE 连接在总线上的登记项。
type Subscriber struct {
	// UserID / TeamID / IsAdmin 来自登录身份，Subscribe 时固化：
	// 之后身份变化（改角色、换团队）不影响已建立的连接，重连后生效。
	UserID  string
	TeamID  string
	IsAdmin bool

	events chan []byte
}

// Hub 是事件总线本体。零值不可用，用 NewHub 构造。
type Hub struct {
	mu   sync.Mutex
	subs map[*Subscriber]struct{}
	seq  atomic.Uint64

	// Heartbeat 是每条连接的心跳间隔；0 表示不发心跳（测试用）。
	Heartbeat time.Duration
}

// NewHub 构造事件总线，心跳取 DefaultHeartbeat。
func NewHub() *Hub {
	return &Hub{
		subs:      make(map[*Subscriber]struct{}),
		Heartbeat: DefaultHeartbeat,
	}
}

// Subscribe 登记一条订阅，返回订阅项与退订函数。
//
// 退订是幂等的：HTTP handler 的 defer 与「连接断开清理」路径都可能调它。
func (h *Hub) Subscribe(userID, teamID string, isAdmin bool) (*Subscriber, func()) {
	sub := &Subscriber{
		UserID:  userID,
		TeamID:  teamID,
		IsAdmin: isAdmin,
		events:  make(chan []byte, subscriberBuffer),
	}
	h.mu.Lock()
	h.subs[sub] = struct{}{}
	h.mu.Unlock()
	return sub, func() { h.unsubscribe(sub) }
}

func (h *Hub) unsubscribe(sub *Subscriber) {
	h.mu.Lock()
	delete(h.subs, sub)
	h.mu.Unlock()
}

// Publish 广播一条事件给所有可见它的订阅者。
//
// 可见性与列表接口的 canSeeOwner 同一口径：本人可见（OwnerID 相等）、
// 同团队可见（TeamID 相等）、管理员全量。事件没有归属时不投递——
// 宁可漏发也不能把某个用户的数据推给陌生人。
func (h *Hub) Publish(e Event) {
	if e.OwnerID == "" && e.TeamID == "" {
		return
	}
	data, err := json.Marshal(e.Data)
	if err != nil {
		// 序列化失败说明负载里混进了不可序列化的类型：这是调用方的 bug，
		// 丢弃该事件但不 panic——推送不该反过来打断业务写入。
		return
	}
	id := strconv.FormatUint(h.seq.Add(1), 10)
	block := formatBlock(id, e.Type, data)

	h.mu.Lock()
	defer h.mu.Unlock()
	for sub := range h.subs {
		if !h.deliverable(sub, e) {
			continue
		}
		select {
		case sub.events <- block:
		default: // 缓冲满：慢消费者丢事件，见 subscriberBuffer 的注释
		}
	}
}

// deliverable 按身份判断订阅者能否看到该事件（口径见 Publish）。
func (h *Hub) deliverable(sub *Subscriber, e Event) bool {
	if sub.IsAdmin {
		return true
	}
	if e.OwnerID != "" && e.OwnerID == sub.UserID {
		return true
	}
	return e.TeamID != "" && sub.TeamID != "" && e.TeamID == sub.TeamID
}

// SubscriberCount 返回当前活跃订阅数（断开清理测试与观测用）。
func (h *Hub) SubscriberCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs)
}

// Events 返回订阅者的事件通道：HTTP handler 用 select 监听它与请求 ctx。
func (s *Subscriber) Events() <-chan []byte { return s.events }

// formatBlock 按 SSE wire 格式拼一个事件块（结尾空行由调用处追加在末行后：
// 这里直接带 "\n\n"，与 Node 的 res.write(`id:...\nevent:...\ndata:...\n\n`) 同形）。
func formatBlock(id, typ string, data []byte) []byte {
	return fmt.Appendf(nil, "id: %s\nevent: %s\ndata: %s\n\n", id, typ, data)
}
