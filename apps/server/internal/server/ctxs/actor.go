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

// TeamID 返回所属团队（users.team_id）。
//
// User 未装配时返回空串：调用方按「没有团队」处理，需要同团队才能看到的规则
// 会自然收紧到只看本人，而不是放宽成看全部。
func (p *Principal) TeamID() string {
	if p == nil || p.User == nil {
		return ""
	}
	return p.User.TeamID
}

// IamSource 返回本轮鉴权得到的 IAM 来源（platform / iam / legacy_compatibility）。
//
// 快照拉取失败时 User 上该字段为空，空串本身有语义：见 service.IsPlatformIdentity。
func (p *Principal) IamSource() string {
	if p == nil || p.User == nil {
		return ""
	}
	return p.User.IamSource
}

// HasIamPermissions 报告当前身份是否带「自定义 IAM 权限」。
//
// 对齐 GoodJob canSeeOwner 的一条分支：带了 permissions 却没有按权限码解析出的数据范围时，
// 一律看不到他人数据（宁可收紧）。当前 Go 侧尚未解析 dataScope，所以只要 permissions
// 非空就走这条收紧分支，其余情况仍按 legacy 角色规则判断。
func (p *Principal) HasIamPermissions() bool {
	if p == nil || p.User == nil {
		return false
	}
	return len(p.User.IamPermissions) > 0
}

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

// SystemActor 构造无请求上下文的系统身份（无 HTTP 请求链路的调用方使用）：
// 插件宿主的动作调用（bridge Caller 以 context.Background 派发）与进程内定时
// 任务都以它调 service——service 按 TeamID() == "" 的口径自然收紧可见性，
// 不会放宽成看全部。这不是登录身份，不能写进响应的派生字段。
func SystemActor() *Principal {
	return &Principal{UserID: "system", Name: "system", Role: role.System, Status: "active"}
}
