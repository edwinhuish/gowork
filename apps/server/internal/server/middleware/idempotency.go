package middleware

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/pkg/response"
	"example.com/app/internal/server/ctxs"
)

// HeaderIdempotencyKey 是客户端声明「这两次请求是同一次操作」的请求头。
//
// 键由客户端生成并保证同一次操作内不变（前端通常用 UUID）；服务端不猜测
// 「这两笔是不是同一笔」——没有键就按普通请求处理，绝不拿请求体哈希当键：
// 两个用户先后提交了完全一样的表单是正常业务，不是重放。
const HeaderIdempotencyKey = "Idempotency-Key"

// contentTypeJSON 与 pkg/response 的唯一响应类型一致。
const contentTypeJSON = "application/json; charset=utf-8"

// 幂等键与缓存响应体的长度上限。
const (
	maxIdempotencyKeyLen = 200
	// maxIdempotentBody 缓存响应体的上限：写端点的响应都是一条业务对象，
	// 超过它说明键被挂到了不该挂的端点上（如导出），宁可放弃幂等也不把
	// 大响应灌进共享缓存。
	maxIdempotentBody = 1 << 20
)

// errIdempotencyConflict 是「同键请求正在处理中」的响应。
//
// 返回 409 而不是排队等待：重放通常意味着客户端超时重试，让它等第一次
// 请求算完（可能又是几十秒）不如让它稍后再试；第一次的结果随后就能通过
// 正常重放拿到。
var errIdempotencyConflict = errs.New(http.StatusConflict, "相同幂等键的请求正在处理中，请稍后重试")

// errIdempotencyKey 是幂等键本身的格式错误。
var errIdempotencyKey = errs.BadRequest("幂等键无效：长度须在 1-200 之间")

// KVStore 是幂等需要的最小缓存能力。cache.Cache 天然满足：
// 认接口而不认具体实现，与限流的 Limiter 同一取舍，测试不必拖真实缓存。
type KVStore interface {
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key, value string, ttl time.Duration) error
	Del(ctx context.Context, keys ...string) error
}

// idempotencyRecord 是缓存里的值：状态码 + 响应体 + 是否处理完毕。
//
// 「处理中」也要占位（done=false）：否则并发重放会在第一次完成前再次穿过
// 中间件，同样操作插两行——那正是这个中间件要拦的事。
type idempotencyRecord struct {
	Status int    `json:"status"`
	Body   string `json:"body"`
	Done   bool   `json:"done"`
}

// Idempotency 让「同键重放」返回第一次的响应，而不是再执行一遍。
//
// 为什么挂在 Auth 之后：键按用户隔离（不同用户同键互不影响），没有身份
// 就没有隔离；这也让未登录请求根本进不了幂等逻辑。
//
// 键 = user + method + path + 客户端键。method/path 参与构键：同一个键
// 发到不同端点是两种请求，混同会让 A 端点的响应被回放给 B。
//
// 失败模式只有 fail-open 一种：缓存不可用（Get/Set 报错）时放行，本次请求
// 照常执行、只是不再有重放保护——与限流的取舍一致，缓存是保护手段，
// 不该反过来把业务挡死。
//
// 只缓存「成功写完的响应」：panic 或超时中断时占位记录由 TTL 清掉，
// 客户端稍后重试等价于第一次执行。TTL 内重放同一键拿到第一次的响应。
func Idempotency(log *slog.Logger, store KVStore, ttl time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// ttl<=0 视为功能关闭：配置里显式关掉时，行为必须与没有这个
			// 中间件完全一致（连键校验都不做），而不是「校验了但不存」。
			if store == nil || ttl <= 0 {
				next.ServeHTTP(w, r)
				return
			}

			key := r.Header.Get(HeaderIdempotencyKey)
			if key == "" {
				next.ServeHTTP(w, r)
				return
			}
			if len(key) > maxIdempotencyKeyLen {
				response.Fail(w, log, ctxs.RequestInfo(r), errIdempotencyKey)
				return
			}

			p, _ := ctxs.ActorFrom(r.Context())
			// 能到这里必然经过 Auth；保险起见拿不到身份就按无键请求处理，
			// 不把「身份缺失」升级成 500——那会把可重试的错误变成必现故障。
			if p == nil {
				next.ServeHTTP(w, r)
				return
			}

			storeKey := "idem:" + p.UserID + ":" + r.Method + ":" + r.URL.Path + ":" + key

			if v, err := store.Get(r.Context(), storeKey); err == nil && v != "" {
				rec, ok := decodeRecord(v)
				switch {
				case ok && rec.Done:
					// 命中已完成的记录：原样回放第一次的响应（含状态码）。
					// 必须带上 Content-Type：net/http 靠它而不是嗅探——
					// 漏了它重放响应会变成 text/plain。
					w.Header().Set("Content-Type", contentTypeJSON)
					w.WriteHeader(rec.Status)
					_, _ = w.Write([]byte(rec.Body))
				case ok && !rec.Done:
					// 占位还在：第一次请求仍在处理，并发重放拒绝执行。
					response.Fail(w, log, ctxs.RequestInfo(r), errIdempotencyConflict)
				}
				// 记录损坏（!ok）时当未命中往下走，本次执行会覆盖它。
				if ok {
					return
				}
			}
			// Get 报错（缓存不可用）也往下走，顺带放弃本次保护。

			// 占位「处理中」：Set 失败就放弃保护，照常执行。
			if err := store.Set(r.Context(), storeKey, encodeRecord(idempotencyRecord{}), ttl); err != nil {
				log.Warn("幂等占位写入失败，本次不提供重放保护", "err", err)
				next.ServeHTTP(w, r)
				return
			}

			rec := &idempotencyRecorder{ResponseWriter: w}
			next.ServeHTTP(rec, r)

			// 只缓存完整写出的响应；超限或没写出状态码（panic 被上层恢复、
			// 响应由 Recovery 兜底写出的那种）时删掉占位，让重放走正常路径
			// 而不是回放半截响应。
			body := rec.body.Bytes()
			if rec.status == 0 || len(body) > maxIdempotentBody {
				_ = store.Del(r.Context(), storeKey)
				return
			}
			if err := store.Set(r.Context(), storeKey,
				encodeRecord(idempotencyRecord{Status: rec.status, Body: string(body), Done: true}), ttl); err != nil {
				log.Warn("幂等结果写入失败，重放将重新执行", "err", err)
			}
		})
	}
}

// idempotencyRecorder 截获下游写出的状态码与响应体。
//
// 截获而不是缓冲后再转发：只复制一份进缓存，转发照常逐段进行，
// 不改变下游的写出时序。
type idempotencyRecorder struct {
	http.ResponseWriter
	status int
	body   bytes.Buffer
}

func (r *idempotencyRecorder) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *idempotencyRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	r.body.Write(b)
	return r.ResponseWriter.Write(b)
}

// Flush 让流式下游（SSE）照常工作；截获只影响缓存副本，不阻塞转发。
func (r *idempotencyRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func encodeRecord(rec idempotencyRecord) string {
	// 记录极小（状态码 + 一段 JSON），Marshal 失败不构成需要分支的路径。
	b, _ := json.Marshal(rec)
	return string(b)
}

func decodeRecord(v string) (idempotencyRecord, bool) {
	var rec idempotencyRecord
	if err := json.Unmarshal([]byte(v), &rec); err != nil {
		return idempotencyRecord{}, false
	}
	return rec, true
}
