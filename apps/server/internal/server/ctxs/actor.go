package ctxs

import (
	"context"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/role"
)

// Principal 是鉴权通过后的身份信息，由 Auth 中间件写进请求上下文。
type Principal struct {
	// UserID 是 users.id（varchar(64)），不是自增整数。
	UserID    string
	Name      string
	Email     string
	Role      string
	Status    string
	TokenID   string
	ExpiresAt time.Time

	// RawToken 是本次请求携带的原始 JWT，供 Auth 中间件在 CSRF 校验失败时
	// 重新写回 gj_session（见 middleware/auth.go）。不对外暴露。
	RawToken string

	// User 是完整的对外用户形状（publicUser + IAM 三字段），由鉴权链路装配。
	// handler 直接拿来返回，不再各自拼装字段。
	User *dto.UserResponse
}

// IsAdmin 报告当前身份是否为管理员。
//
// 判断本身在 pkg/role：这里只要一个答案，不想因此认识 ORM。
func (p *Principal) IsAdmin() bool { return role.SeesAllData(p.Role) }

type actorKey struct{}

// WithActor 写入登录身份；传 nil 不写入。
func WithActor(ctx context.Context, p *Principal) context.Context {
	if p == nil {
		return ctx
	}
	return context.WithValue(ctx, actorKey{}, p)
}

// ActorFrom 取出登录身份；没有时 ok=false，调用方应当拒绝，而不是当作管理员。
func ActorFrom(ctx context.Context) (*Principal, bool) {
	p, ok := ctx.Value(actorKey{}).(*Principal)
	return p, ok && p != nil
}
