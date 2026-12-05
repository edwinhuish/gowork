package service

import (
	"sort"
)

// 本文件把 GoodJob 的 IAM 权限目录与「按旧角色推导作用域」的规则落地成 Go 版。
//
// 为什么需要它：前端会拉 /api/iam/capabilities，拿到快照后据此决定能进哪些页面、
// 看哪些数据（apps/web/src/prototype-api.ts 的 viewPermissionRequirements）。
// 快照为空等于「一个页面都进不去」。所以这里把原后端的权限目录与 legacy 规则按
// iam/iam-foundation.ts 逐条搬过来，保证角色 → 权限 → 作用域的结果完全对齐。
//
// 数据来源有两条：
//  1. 数据库里真实存在的角色绑定（role_permission_bindings / member_role_assignments）；
//  2. 没有绑定时按 users.role 走 legacy 规则（与 GoodJob 的 legacy_compatibility 一致）。
// 优先用 1，1 无数据再退到 2。

// iamPermissionDef 是权限目录的一项：权限码与其允许的作用域。
type iamPermissionDef struct {
	Code       string
	ScopeModes []string
}

// iamPermissionCatalog 与 GoodJob iam-foundation.ts 的 IAM_PERMISSION_CATALOG 一一对应，
// 顺序与内容保持一致（顺序影响 legacy 兜底时取 scopeModes[0]）。
var iamPermissionCatalog = []iamPermissionDef{
	{"workspace.dashboard.read", []string{"self", "org_subtree", "tenant"}},
	{"workspace.dashboard.manage", []string{"self", "org_subtree", "tenant"}},
	{"lead.read", []string{"self", "org_unit", "org_subtree", "tenant"}},
	{"lead.create", []string{"self", "org_unit", "tenant"}},
	{"lead.update", []string{"self", "org_unit", "org_subtree", "tenant"}},
	{"lead.delete", []string{"self", "org_subtree", "tenant"}},
	{"lead.assign", []string{"org_unit", "org_subtree", "tenant"}},
	{"lead.export", []string{"self", "org_subtree", "tenant"}},
	{"customer.read", []string{"self", "org_unit", "org_subtree", "tenant", "public_pool"}},
	{"customer.create", []string{"self", "org_unit", "tenant"}},
	{"customer.update", []string{"self", "org_unit", "org_subtree", "tenant"}},
	{"customer.delete", []string{"self", "org_subtree", "tenant"}},
	{"customer.assign", []string{"org_unit", "org_subtree", "tenant"}},
	{"customer.export", []string{"self", "org_subtree", "tenant"}},
	{"customer.pool.claim", []string{"public_pool"}},
	{"customer.pool.release", []string{"self", "org_subtree", "tenant"}},
	{"peer.pool.share", []string{"org_unit", "org_subtree", "tenant"}},
	{"packaging.read", []string{"org_unit", "org_subtree", "tenant"}},
	{"packaging.create", []string{"org_unit", "org_subtree", "tenant"}},
	{"packaging.update", []string{"org_unit", "org_subtree", "tenant"}},
	{"packaging.delete", []string{"org_unit", "org_subtree", "tenant"}},
	{"supplier.read", []string{"org_unit", "org_subtree", "tenant"}},
	{"supplier.create", []string{"org_unit", "org_subtree", "tenant"}},
	{"supplier.update", []string{"org_unit", "org_subtree", "tenant"}},
	{"supplier.delete", []string{"org_unit", "org_subtree", "tenant"}},
	{"deal.read", []string{"self", "org_unit", "org_subtree", "tenant"}},
	{"deal.create", []string{"self", "org_unit", "tenant"}},
	{"deal.update", []string{"self", "org_unit", "org_subtree", "tenant"}},
	{"deal.delete", []string{"self", "org_subtree", "tenant"}},
	{"deal.stage.advance", []string{"self", "org_subtree", "tenant"}},
	{"deal.stage.override", []string{"org_subtree", "tenant"}},
	{"deal.quote.create", []string{"self", "org_subtree", "tenant"}},
	{"report.read", []string{"self", "org_subtree", "tenant"}},
	{"report.export", []string{"self", "org_subtree", "tenant"}},
	{"daily_report.read", []string{"self", "org_subtree", "tenant"}},
	{"daily_report.create", []string{"self"}},
	{"daily_report.comment", []string{"self", "org_subtree", "tenant"}},
	{"reminder.read", []string{"self", "org_subtree", "tenant"}},
	{"reminder.manage", []string{"self", "org_subtree", "tenant"}},
	{"message.read", []string{"self"}},
	{"message.send", []string{"self", "org_unit", "org_subtree", "tenant"}},
	{"document.read", []string{"self", "org_unit", "org_subtree", "tenant"}},
	{"document.manage", []string{"self", "org_subtree", "tenant"}},
	{"document.approve", []string{"org_subtree", "tenant"}},
	{"commission.read", []string{"self", "org_subtree", "tenant"}},
	{"commission.manage", []string{"org_subtree", "tenant"}},
	{"prospect.read", []string{"self", "org_unit", "org_subtree", "tenant"}},
	{"prospect.execute", []string{"self", "org_subtree", "tenant"}},
	{"communication.read", []string{"self", "org_unit", "org_subtree", "tenant"}},
	{"communication.send", []string{"self", "org_subtree", "tenant"}},
	{"agent.use", []string{"self", "org_subtree", "tenant"}},
	{"agent.manage", []string{"org_subtree", "tenant"}},
	{"integration.read", []string{"self", "org_subtree", "tenant"}},
	{"integration.connect", []string{"self", "org_subtree", "tenant"}},
	{"integration.execute", []string{"self", "org_subtree", "tenant"}},
	{"integration.approval.act", []string{"org_subtree", "tenant"}},
	{"integration.manage", []string{"tenant"}},
	{"training.read", []string{"self", "org_subtree", "tenant"}},
	{"training.manage", []string{"org_subtree", "tenant"}},
	{"product.read", []string{"self", "org_subtree", "tenant"}},
	{"product.manage", []string{"org_subtree", "tenant"}},
	{"finance.read", []string{"self", "org_subtree", "tenant"}},
	{"finance.manage", []string{"self", "org_subtree", "tenant"}},
	{"shipment.read", []string{"self", "org_subtree", "tenant"}},
	{"shipment.manage", []string{"self", "org_subtree", "tenant"}},
	{"order.read", []string{"self", "org_subtree", "tenant"}},
	{"order.manage", []string{"self", "org_subtree", "tenant"}},
	{"order.status.override", []string{"org_subtree", "tenant"}},
	{"approval.read", []string{"self", "org_subtree", "tenant"}},
	{"approval.task.act", []string{"self"}},
	{"approval.workflow.manage", []string{"tenant"}},
	{"member.read", []string{"org_unit", "org_subtree", "tenant"}},
	{"member.manage", []string{"org_unit", "org_subtree", "tenant"}},
	{"org.read", []string{"org_unit", "org_subtree", "tenant"}},
	{"org.manage", []string{"tenant"}},
	{"role.read", []string{"tenant"}},
	{"role.manage", []string{"tenant"}},
	{"permission.assign", []string{"org_unit", "org_subtree", "tenant"}},
	{"audit.read", []string{"tenant"}},
	{"system.settings.manage", []string{"tenant"}},
	{"database.maintain", []string{"tenant"}},
	{"memo.read", []string{"self", "org_subtree", "tenant"}},
	{"memo.manage", []string{"self", "org_subtree", "tenant"}},
	{"problem.read", []string{"self", "org_subtree", "tenant"}},
	{"problem.manage", []string{"self", "org_subtree", "tenant"}},
	{"plan.read", []string{"self", "org_subtree", "tenant"}},
	{"plan.manage", []string{"self", "org_subtree", "tenant"}},
	{"competitor.read", []string{"self", "org_subtree", "tenant"}},
	{"competitor.manage", []string{"org_subtree", "tenant"}},
	{"case_study.read", []string{"self", "org_subtree", "tenant"}},
	{"case_study.manage", []string{"org_subtree", "tenant"}},
	{"knowledge.read", []string{"self", "org_subtree", "tenant"}},
	{"knowledge.manage", []string{"org_subtree", "tenant"}},
	{"trade_document.read", []string{"self", "org_subtree", "tenant"}},
	{"trade_document.manage", []string{"self", "org_subtree", "tenant"}},
	{"trade_document.approve", []string{"org_subtree", "tenant"}},
	{"exam.read", []string{"self", "org_subtree", "tenant"}},
	{"exam.manage", []string{"org_subtree", "tenant"}},
	{"wecom.read", []string{"self", "org_subtree", "tenant"}},
	{"wecom.send", []string{"self", "org_subtree", "tenant"}},
	{"import_export.read", []string{"self", "org_subtree", "tenant"}},
	{"import_export.manage", []string{"self", "org_subtree", "tenant"}},
}

// iamCatalogIndex 是 code → 定义 的索引，避免每次线性查找。
var iamCatalogIndex = func() map[string]iamPermissionDef {
	m := make(map[string]iamPermissionDef, len(iamPermissionCatalog))
	for _, def := range iamPermissionCatalog {
		m[def.Code] = def
	}
	return m
}()

// platformPermissionCodes 与 GoodJob PLATFORM_PERMISSION_CODES 一致（平台运营身份用）。
var platformPermissionCodes = []string{
	"platform.dashboard.read",
	"platform.tenant.metadata.read",
	"platform.tenant.create",
	"platform.tenant.admin.bootstrap",
	"platform.tenant.suspend",
	"platform.tenant.restore",
	"platform.tenant.plan.manage",
	"platform.operator.read",
	"platform.operator.manage",
	"platform.role.manage",
	"platform.support.request.create",
	"platform.support.request.approve",
	"platform.support.session.start",
	"platform.support.session.terminate",
	"platform.health.read",
	"platform.job.read",
	"platform.job.execute",
	"platform.release.manage",
	"platform.integration.connector.review",
	"platform.audit.read",
	"platform.audit.export",
}

// legacySalesPermissions 是 sales 角色的基础权限集合（GoodJob salesPermissions）。
var legacySalesPermissions = strSet(
	"workspace.dashboard.read",
	"workspace.dashboard.manage",
	"lead.read",
	"lead.create",
	"lead.update",
	"lead.delete",
	"customer.read",
	"customer.create",
	"customer.update",
	"customer.delete",
	"customer.pool.claim",
	"customer.pool.release",
	"customer.export",
	"supplier.read",
	"supplier.create",
	"supplier.update",
	"packaging.read",
	"packaging.create",
	"packaging.update",
	"deal.read",
	"deal.create",
	"deal.update",
	"deal.delete",
	"deal.stage.advance",
	"deal.quote.create",
	"report.read",
	"daily_report.read",
	"daily_report.create",
	"daily_report.comment",
	"message.read",
	"message.send",
	"reminder.read",
	"reminder.manage",
	"document.read",
	"document.manage",
	"commission.read",
	"prospect.read",
	"prospect.execute",
	"communication.read",
	"communication.send",
	"agent.use",
	"integration.read",
	"integration.connect",
	"integration.execute",
	"training.read",
	"product.read",
	"shipment.read",
	"shipment.manage",
	"approval.read",
	"order.read",
	"order.manage",
	"finance.read",
	"finance.manage",
)

// legacyManagerExtraPermissions 是 manager 在 sales 基础上多出的权限（GoodJob managerExtraPermissions）。
var legacyManagerExtraPermissions = strSet(
	"lead.assign",
	"lead.export",
	"customer.assign",
	"peer.pool.share",
	"report.export",
	"supplier.delete",
	"packaging.delete",
	"deal.stage.override",
	"order.status.override",
	"commission.manage",
	"document.approve",
	"agent.manage",
	"integration.manage",
	"integration.approval.act",
	"training.manage",
	"product.manage",
	"approval.task.act",
	"approval.workflow.manage",
)

// legacyPermissionScope 与 GoodJob legacyPermissionScope 逐条对齐：
// 给「旧角色 + 权限码」推导一个作用域，推导不出来返回空串（表示无该权限）。
func legacyPermissionScope(role, permissionCode string) string {
	switch role {
	case "admin", "super_admin":
		def, ok := iamCatalogIndex[permissionCode]
		if !ok {
			return ""
		}
		if contains(def.ScopeModes, "tenant") {
			return "tenant"
		}
		if contains(def.ScopeModes, "public_pool") {
			return "public_pool"
		}
		if len(def.ScopeModes) > 0 {
			return def.ScopeModes[0]
		}
		return ""
	case "manager", "sales":
		if !legacySalesPermissions[permissionCode] && !legacyManagerExtraPermissions[permissionCode] {
			return ""
		}
		if role == "sales" && legacyManagerExtraPermissions[permissionCode] {
			return ""
		}
	default:
		return ""
	}

	if permissionCode == "customer.pool.claim" {
		return "public_pool"
	}
	if permissionCode == "daily_report.create" {
		return "self"
	}
	if permissionCode == "message.send" {
		return "tenant"
	}
	if role == "manager" && permissionCode == "integration.connect" {
		return "tenant"
	}
	if role == "manager" && permissionCode == "reminder.manage" {
		return "self"
	}
	def, ok := iamCatalogIndex[permissionCode]
	if !ok {
		return ""
	}
	if role == "sales" {
		if contains(def.ScopeModes, "self") {
			return "self"
		}
		if len(def.ScopeModes) > 0 {
			return def.ScopeModes[0]
		}
		return ""
	}
	// manager
	if contains(def.ScopeModes, "org_subtree") {
		return "org_subtree"
	}
	if contains(def.ScopeModes, "tenant") {
		return "tenant"
	}
	if contains(def.ScopeModes, "org_unit") {
		return "org_unit"
	}
	if len(def.ScopeModes) > 0 {
		return def.ScopeModes[0]
	}
	return ""
}

// buildLegacyPermissions 按 users.role 生成 permission → []scope 映射。
// super_admin 走平台权限集？不：super_admin 在旧系统里等价 admin 的租户视角 + 平台身份，
// 具体平台身份由 platform_operators 表判断，这里只产出租户侧权限。
func buildLegacyPermissions(role string) map[string][]string {
	out := make(map[string][]string)
	for _, def := range iamPermissionCatalog {
		if scope := legacyPermissionScope(role, def.Code); scope != "" {
			out[def.Code] = []string{scope}
		}
	}
	return out
}

func strSet(items ...string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, it := range items {
		m[it] = true
	}
	return m
}

func contains(list []string, v string) bool {
	for _, it := range list {
		if it == v {
			return true
		}
	}
	return false
}

// sortedKeys 返回映射的键并排序，保证快照里的角色名顺序稳定（前端不会因乱序重渲染）。
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
