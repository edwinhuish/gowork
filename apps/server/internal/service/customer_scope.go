package service

import (
	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/role"
	"example.com/app/internal/server/ctxs"
)

// 本文件移植 GoodJob 的客户可见性规则，逐条对齐以下 Node 实现：
//   - isPublicCustomer         packages/backend/src/customer-public-pool.ts:30-32
//   - ownedCustomersFor        packages/backend/src/server-core.ts:2268-2273
//   - publicPoolCustomersFor   packages/backend/src/routes/customers.ts:73-78
//   - customerPoolCounts       packages/backend/src/routes/customers.ts:80-85
//   - canSeeOwner              packages/backend/src/auth.ts:352-364
//   - isPlatformIdentity       packages/backend/src/auth.ts:298-300
//
// 这里全是纯函数：不查库、不拼字段，输入是本次请求可见的客户全集（T4 由仓储按团队取出），
// 输出是过滤后的切片。好处是「谁能看到谁」可以脱离数据库单独测试。

// IsPublicCustomer 判断客户是否处于公池。
//
// Node 只认 pool_status === "public"：空串或 "owned" 都算已归属。
func IsPublicCustomer(c *model.Customer) bool { return c.IsPublic() }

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

// OwnedCustomersFor 返回「已归属」且当前身份可见的客户。
//
// Node 的 ownedCustomersFor 先排除公池客户，再用 canSeeOwner 过滤；它的 mine 与 team
// 两个 scope 当前是同一份实现（参数未使用），这里照抄，不额外区分。
//
// 已知差异（见 .ai/memory/03-execution-log.md 差异登记）：Node 的 canSeeOwner 以
// iamDataScope 为第一优先级，并在仅有 iamPermissions 而无 dataScope 时直接返回 false。
// Go 侧尚未接入按权限码解析数据范围的仓储，因此这两步都跳过，退回 legacy 角色规则；
// 接入后应把 dataScope 分支补在 isPlatformIdentity 判断之前。
func OwnedCustomersFor(customers []model.Customer, actor *ctxs.Principal) []model.Customer {
	out := make([]model.Customer, 0, len(customers))
	if actor == nil {
		return out
	}
	for _, customer := range customers {
		if IsPublicCustomer(&customer) {
			continue
		}
		if canSeeOwner(actor, customer.OwnerID, customer.TeamID) {
			out = append(out, customer)
		}
	}
	return out
}

// PublicPoolCustomersFor 返回当前身份可见的公池客户。
//
// 平台运维返回空：公池属于某个公司的业务数据，平台身份不直接看。
// 其余身份按「同团队 + 处于公池」过滤，与角色无关（sales 也能看到本团队公池）。
func PublicPoolCustomersFor(customers []model.Customer, actor *ctxs.Principal) []model.Customer {
	out := make([]model.Customer, 0, len(customers))
	if actor == nil || IsPlatformIdentity(actor) {
		return out
	}
	teamID := actor.TeamID()
	for _, customer := range customers {
		if customer.TeamID == teamID && IsPublicCustomer(&customer) {
			out = append(out, customer)
		}
	}
	return out
}

// PoolCounts 返回列表页两个 Tab 的计数。
//
// Node 的 customerPoolCounts 用同一个 user 直接数两份过滤结果，所以计数与列表必然一致；
// 这里也复用同一组函数，避免有一天列表改了过滤条件而计数没跟。
func PoolCounts(customers []model.Customer, actor *ctxs.Principal) (mineCount, publicCount int) {
	return len(OwnedCustomersFor(customers, actor)), len(PublicPoolCustomersFor(customers, actor))
}

// canSeeOwner 判断当前身份能否看到某个归属人的客户。
//
// 对齐 Node canSeeOwner 的第 2 段（dataScope 分支缺失，见 OwnedCustomersFor 注释）：
//   - 平台身份 → 不可见；
//   - super_admin → 可见（Node 中该分支仅在 iamSource 非空时才会走到，
//     否则更早的 isPlatformIdentity 已经把超管拦掉；这里保持同样的先后顺序）；
//   - admin / manager → 同团队可见（注意 manager 不在 pkg/role.SeesAllData 里，
//     不能直接用 Principal.IsAdmin()，否则主管会退化成只看自己）；
//   - 其余（sales 及未知角色）→ 只看本人名下。
func canSeeOwner(actor *ctxs.Principal, ownerID, teamID string) bool {
	if IsPlatformIdentity(actor) {
		return false
	}
	// 第 2 段：带自定义 IAM 权限但未解析出数据范围时，Node 一律判 false（收紧）。
	// Go 尚未接入 dataScope，所以这里对有 permissions 的身份直接拒绝。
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
