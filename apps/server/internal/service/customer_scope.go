package service

import (
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/authz"
	"example.com/app/internal/server/ctxs"
)

// 本文件移植 GoodJob 的客户可见性规则中**客户域专用**的部分，逐条对齐以下 Node 实现：
//   - isPublicCustomer         packages/backend/src/customer-public-pool.ts:30-32
//   - ownedCustomersFor        packages/backend/src/server-core.ts:2268-2273
//   - publicPoolCustomersFor   packages/backend/src/routes/customers.ts:73-78
//   - customerPoolCounts       packages/backend/src/routes/customers.ts:80-85
//
// 通用的身份/可见性判定（isPlatformIdentity、canSeeOwner）已下沉到 internal/pkg/authz，
// 这里只做依赖 model.Customer 的切片过滤；身份判定一律经 authz。
//
// 这里全是纯函数：不查库、不拼字段，输入是本次请求可见的客户全集（T4 由仓储按团队取出），
// 输出是过滤后的切片。好处是「谁能看到谁」可以脱离数据库单独测试。

// IsPublicCustomer 判断客户是否处于公池。
//
// Node 只认 pool_status === "public"：空串或 "owned" 都算已归属。
func IsPublicCustomer(c *model.Customer) bool { return c.IsPublic() }

// OwnedCustomersFor 返回「已归属」且当前身份可见的客户。
//
// Node 的 ownedCustomersFor 先排除公池客户，再用 canSeeOwner 过滤；它的 mine 与 team
// 两个 scope 当前是同一份实现（参数未使用），这里照抄，不额外区分。
//
// 已知差异（见 .ai/memory/03-execution-log.md 差异登记）：Node 的 canSeeOwner 以
// iamDataScope 为第一优先级，并在仅有 iamPermissions 而无 dataScope 时直接返回 false。
// Go 侧尚未接入按权限码解析数据范围的仓储，因此这两步都跳过，退回 legacy 角色规则；
// 接入后应把 dataScope 分支补在 isPlatformIdentity 判断之前（见 authz.CanSeeOwner）。
func OwnedCustomersFor(customers []model.Customer, actor *ctxs.Principal) []model.Customer {
	out := make([]model.Customer, 0, len(customers))
	if actor == nil {
		return out
	}
	for _, customer := range customers {
		if IsPublicCustomer(&customer) {
			continue
		}
		if authz.CanSeeOwner(actor, customer.OwnerID, customer.TeamID) {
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
	if actor == nil || authz.IsPlatformIdentity(actor) {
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
