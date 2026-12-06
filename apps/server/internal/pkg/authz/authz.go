// Package authz 承载通用的身份与可见性判定：只做「身份 → 能否看某个
// ownerID/teamID」的纯函数，不查库、不依赖任何业务 model。
//
// 规则移植自 GoodJob（packages/backend/src/auth.ts），语义与各 service 里
// 的历史注释一致；客户域专用的过滤（公池、客户切片）留在
// service/customer_scope.go，内部改调这里的函数。
package authz

import (
	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/pkg/role"
	"example.com/app/internal/server/ctxs"
)

// IsPlatformIdentity 判断当前身份是否为平台运维。
//
// 与 Node 一致：iamSource === "platform"，或 iamSource 为空且 role === "super_admin"。
// 后一条容易忽略——旧库里的超管在补 IAM 数据前就被当作平台身份，
// 因此看不到任何公司业务数据，而不是「全量可见」。
func IsPlatformIdentity(actor *ctxs.Principal) bool {
	if actor == nil {
		return false
	}
	source := actor.IamSource()
	return source == dto.IamSourcePlatform || (source == "" && actor.Role == role.SuperAdmin)
}

// CanSeeOwner 判断当前身份能否看到某个归属人的数据。
//
// 对齐 Node canSeeOwner 的第 2 段（dataScope 分支缺失，见 service/customer_scope.go
// 的差异登记）：
//   - 平台身份 → 不可见；
//   - 带 IAM 权限但未解析出数据范围 → 一律不可见（收紧）；
//   - super_admin → 可见（Node 中该分支仅在 iamSource 非空时才会走到，
//     否则更早的 isPlatformIdentity 已经把超管拦掉；这里保持同样的先后顺序）；
//   - admin / manager → 同团队可见（注意 manager 不在 pkg/role.SeesAllData 里，
//     不能直接用 Principal.IsAdmin()，否则主管会退化成只看自己）；
//   - 其余（sales 及未知角色）→ 只看本人名下。
func CanSeeOwner(actor *ctxs.Principal, ownerID, teamID string) bool {
	if actor == nil || IsPlatformIdentity(actor) {
		return false
	}
	if actor.HasIamPermissions() {
		return false
	}
	switch actor.Role {
	case role.SuperAdmin:
		return true
	case role.Admin, role.Manager:
		return actor.TeamID() == teamID
	default:
		return actor.UserID == ownerID
	}
}

// RequireBusinessIdentity 是写端点的身份守卫：无身份、无 UserID 或平台运维
// 一律拒绝。这 30+ 处重复判断原本散在 service 各文件里，规则一致、文案一致，
// 收口成一个函数后，service 只剩 `return nil, authz.RequireBusinessIdentity(actor)`。
func RequireBusinessIdentity(actor *ctxs.Principal) error {
	if actor == nil || actor.UserID == "" || IsPlatformIdentity(actor) {
		return errs.ErrForbidden
	}
	return nil
}
