package service

import (
	"encoding/json"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"example.com/app/internal/model"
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

// iamPermissionDef 是权限目录的一项：权限码、显示名与其允许的作用域。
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

// iamPermissionSeedItem 是 permissions 表的种子行：目录里没有的显示信息来自
// gowork.data.sql（domain/module/resource/action、风险级、范围 JSON、版本）。
type iamPermissionSeedItem struct {
	Code     string
	Domain   string
	Module   string
	Resource string
	Action   string
	Name     string
	Desc     string
	Risk     string
	Scopes   []string
	Version  string
}

// iamPermissionSeeds 是权限目录的种子（与 gowork.data.sql 的 permissions 插入一致，
// 顺序按 module_name, code）。
var iamPermissionSeeds = []iamPermissionSeedItem{
	{"workspace.dashboard.read", "workspace", "workspace", "dashboard", "read", "仪表盘查看", "查看工作台仪表盘", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"workspace.dashboard.manage", "workspace", "workspace", "dashboard", "manage", "仪表盘管理", "配置工作台仪表盘", "medium", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"lead.read", "crm", "lead", "lead", "read", "线索查看", "查看线索", "low", []string{"self", "org_unit", "org_subtree", "tenant"}, "1.0.0"},
	{"lead.create", "crm", "lead", "lead", "create", "线索创建", "创建线索", "low", []string{"self", "org_unit", "tenant"}, "1.0.0"},
	{"lead.update", "crm", "lead", "lead", "update", "线索更新", "更新线索", "low", []string{"self", "org_unit", "org_subtree", "tenant"}, "1.0.0"},
	{"lead.delete", "crm", "lead", "lead", "delete", "线索删除", "删除线索", "high", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"lead.assign", "crm", "lead", "lead", "assign", "线索指派", "把线索指派给成员", "medium", []string{"org_unit", "org_subtree", "tenant"}, "1.0.0"},
	{"lead.export", "crm", "lead", "lead", "export", "线索导出", "导出线索数据", "medium", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"customer.read", "crm", "customer", "customer", "read", "客户查看", "查看客户", "low", []string{"self", "org_unit", "org_subtree", "tenant", "public_pool"}, "1.0.0"},
	{"customer.create", "crm", "customer", "customer", "create", "客户创建", "创建客户", "low", []string{"self", "org_unit", "tenant"}, "1.0.0"},
	{"customer.update", "crm", "customer", "customer", "update", "客户更新", "更新客户", "low", []string{"self", "org_unit", "org_subtree", "tenant"}, "1.0.0"},
	{"customer.delete", "crm", "customer", "customer", "delete", "客户删除", "删除客户", "high", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"customer.assign", "crm", "customer", "customer", "assign", "客户指派", "把客户指派给成员", "medium", []string{"org_unit", "org_subtree", "tenant"}, "1.0.0"},
	{"customer.export", "crm", "customer", "customer", "export", "客户导出", "导出客户数据", "medium", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"customer.pool.claim", "crm", "customer", "customer_pool", "claim", "公池认领", "从客户公池认领客户", "low", []string{"public_pool"}, "1.0.0"},
	{"customer.pool.release", "crm", "customer", "customer_pool", "release", "公池释放", "把客户释放到公池", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"peer.pool.share", "crm", "customer", "customer_pool", "share", "公池共享", "把客户共享到其他组织公池", "medium", []string{"org_unit", "org_subtree", "tenant"}, "1.0.0"},
	{"packaging.read", "product", "packaging", "packaging", "read", "包装查看", "查看包装方案", "low", []string{"org_unit", "org_subtree", "tenant"}, "1.0.0"},
	{"packaging.create", "product", "packaging", "packaging", "create", "包装创建", "创建包装方案", "low", []string{"org_unit", "org_subtree", "tenant"}, "1.0.0"},
	{"packaging.update", "product", "packaging", "packaging", "update", "包装更新", "更新包装方案", "low", []string{"org_unit", "org_subtree", "tenant"}, "1.0.0"},
	{"packaging.delete", "product", "packaging", "packaging", "delete", "包装删除", "删除包装方案", "medium", []string{"org_unit", "org_subtree", "tenant"}, "1.0.0"},
	{"supplier.read", "supplier", "supplier", "supplier", "read", "供应商查看", "查看供应商", "low", []string{"org_unit", "org_subtree", "tenant"}, "1.0.0"},
	{"supplier.create", "supplier", "supplier", "supplier", "create", "供应商创建", "创建供应商", "low", []string{"org_unit", "org_subtree", "tenant"}, "1.0.0"},
	{"supplier.update", "supplier", "supplier", "supplier", "update", "供应商更新", "更新供应商", "low", []string{"org_unit", "org_subtree", "tenant"}, "1.0.0"},
	{"supplier.delete", "supplier", "supplier", "supplier", "delete", "供应商删除", "删除供应商", "medium", []string{"org_unit", "org_subtree", "tenant"}, "1.0.0"},
	{"deal.read", "crm", "deal", "deal", "read", "商机查看", "查看商机", "low", []string{"self", "org_unit", "org_subtree", "tenant"}, "1.0.0"},
	{"deal.create", "crm", "deal", "deal", "create", "商机创建", "创建商机", "low", []string{"self", "org_unit", "tenant"}, "1.0.0"},
	{"deal.update", "crm", "deal", "deal", "update", "商机更新", "更新商机", "low", []string{"self", "org_unit", "org_subtree", "tenant"}, "1.0.0"},
	{"deal.delete", "crm", "deal", "deal", "delete", "商机删除", "删除商机", "high", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"deal.stage.advance", "crm", "deal", "deal_stage", "advance", "商机推进", "推进商机阶段", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"deal.stage.override", "crm", "deal", "deal_stage", "override", "商机阶段改写", "跳过或回退商机阶段", "medium", []string{"org_subtree", "tenant"}, "1.0.0"},
	{"deal.quote.create", "crm", "deal", "deal_quote", "create", "报价创建", "创建商机报价", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"report.read", "analytics", "report", "report", "read", "报表查看", "查看经营报表", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"report.export", "analytics", "report", "report", "export", "报表导出", "导出经营报表", "medium", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"daily_report.read", "analytics", "daily_report", "daily_report", "read", "日报查看", "查看工作日报", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"daily_report.create", "analytics", "daily_report", "daily_report", "create", "日报创建", "提交工作日报", "low", []string{"self"}, "1.0.0"},
	{"daily_report.comment", "analytics", "daily_report", "daily_report", "comment", "日报点评", "点评成员日报", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"reminder.read", "workspace", "reminder", "reminder", "read", "提醒查看", "查看提醒", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"reminder.manage", "workspace", "reminder", "reminder", "manage", "提醒管理", "创建与修改提醒", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"message.read", "communication", "message", "message", "read", "消息查看", "查看消息", "low", []string{"self"}, "1.0.0"},
	{"message.send", "communication", "message", "message", "send", "消息发送", "发送站内消息", "low", []string{"self", "org_unit", "org_subtree", "tenant"}, "1.0.0"},
	{"document.read", "document", "document", "document", "read", "文档查看", "查看文档", "low", []string{"self", "org_unit", "org_subtree", "tenant"}, "1.0.0"},
	{"document.manage", "document", "document", "document", "manage", "文档管理", "创建与修改文档", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"document.approve", "document", "document", "document", "approve", "文档审批", "审批文档", "medium", []string{"org_subtree", "tenant"}, "1.0.0"},
	{"commission.read", "finance", "commission", "commission", "read", "提成查看", "查看提成", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"commission.manage", "finance", "commission", "commission", "manage", "提成管理", "配置与核算提成", "medium", []string{"org_subtree", "tenant"}, "1.0.0"},
	{"prospect.read", "crm", "prospect", "prospect", "read", "潜客查看", "查看潜客", "low", []string{"self", "org_unit", "org_subtree", "tenant"}, "1.0.0"},
	{"prospect.execute", "crm", "prospect", "prospect", "execute", "潜客执行", "执行潜客培育动作", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"communication.read", "communication", "communication", "communication", "read", "沟通记录查看", "查看沟通记录", "low", []string{"self", "org_unit", "org_subtree", "tenant"}, "1.0.0"},
	{"communication.send", "communication", "communication", "communication", "send", "沟通触达", "向客户发起沟通", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"agent.use", "ai", "agent", "agent", "use", "AI 助手使用", "使用 AI 助手", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"agent.manage", "ai", "agent", "agent", "manage", "AI 助手管理", "配置 AI 助手", "medium", []string{"org_subtree", "tenant"}, "1.0.0"},
	{"integration.read", "integration", "integration", "integration", "read", "集成查看", "查看集成连接", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"integration.connect", "integration", "integration", "integration", "connect", "集成连接", "连接第三方系统", "medium", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"integration.execute", "integration", "integration", "integration", "execute", "集成执行", "触发集成动作", "medium", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"integration.approval.act", "integration", "integration", "integration", "approval_act", "集成审批处理", "处理集成审批任务", "medium", []string{"org_subtree", "tenant"}, "1.0.0"},
	{"integration.manage", "integration", "integration", "integration", "manage", "集成管理", "管理全部集成连接", "high", []string{"tenant"}, "1.0.0"},
	{"training.read", "training", "training", "training", "read", "培训查看", "查看培训内容", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"training.manage", "training", "training", "training", "manage", "培训管理", "管理培训内容", "medium", []string{"org_subtree", "tenant"}, "1.0.0"},
	{"product.read", "product", "product", "product", "read", "产品查看", "查看产品库", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"product.manage", "product", "product", "product", "manage", "产品管理", "管理产品库", "medium", []string{"org_subtree", "tenant"}, "1.0.0"},
	{"finance.read", "finance", "finance", "finance", "read", "财务查看", "查看财务数据", "medium", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"finance.manage", "finance", "finance", "finance", "manage", "财务管理", "管理财务数据", "high", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"shipment.read", "logistics", "shipment", "shipment", "read", "出货查看", "查看出货单", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"shipment.manage", "logistics", "shipment", "shipment", "manage", "出货管理", "管理出货单", "medium", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"order.read", "logistics", "order", "order", "read", "订单查看", "查看订单", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"order.manage", "logistics", "order", "order", "manage", "订单管理", "管理订单", "medium", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"order.status.override", "logistics", "order", "order_status", "override", "订单状态改写", "强制改写订单状态", "medium", []string{"org_subtree", "tenant"}, "1.0.0"},
	{"approval.read", "workflow", "approval", "approval", "read", "审批查看", "查看审批", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"approval.task.act", "workflow", "approval", "approval", "act", "审批处理", "处理审批任务", "low", []string{"self"}, "1.0.0"},
	{"approval.workflow.manage", "workflow", "approval", "approval", "manage", "审批流管理", "配置审批流", "medium", []string{"tenant"}, "1.0.0"},
	{"member.read", "iam", "member", "member", "read", "成员查看", "查看成员", "low", []string{"org_unit", "org_subtree", "tenant"}, "1.0.0"},
	{"member.manage", "iam", "member", "member", "manage", "成员管理", "管理成员", "high", []string{"org_unit", "org_subtree", "tenant"}, "1.0.0"},
	{"org.read", "iam", "org", "organization_unit", "read", "组织查看", "查看组织架构", "low", []string{"org_unit", "org_subtree", "tenant"}, "1.0.0"},
	{"org.manage", "iam", "org", "organization_unit", "manage", "组织管理", "管理组织架构", "high", []string{"tenant"}, "1.0.0"},
	{"role.read", "iam", "role", "role", "read", "角色查看", "查看角色与权限", "low", []string{"tenant"}, "1.0.0"},
	{"role.manage", "iam", "role", "role", "manage", "角色管理", "管理角色与权限", "high", []string{"tenant"}, "1.0.0"},
	{"permission.assign", "iam", "role", "role", "assign", "权限分配", "给成员分配角色", "high", []string{"org_unit", "org_subtree", "tenant"}, "1.0.0"},
	{"audit.read", "iam", "audit", "audit", "read", "审计查看", "查看授权审计", "medium", []string{"tenant"}, "1.0.0"},
	{"system.settings.manage", "system", "system", "system_settings", "manage", "系统设置管理", "管理系统设置", "high", []string{"tenant"}, "1.0.0"},
	{"database.maintain", "system", "system", "database", "maintain", "数据库维护", "维护数据库", "high", []string{"tenant"}, "1.0.0"},
	{"memo.read", "workspace", "memo", "memo", "read", "备忘查看", "查看备忘", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"memo.manage", "workspace", "memo", "memo", "manage", "备忘管理", "管理备忘", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"problem.read", "workspace", "problem", "problem", "read", "问题查看", "查看问题清单", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"problem.manage", "workspace", "problem", "problem", "manage", "问题管理", "管理问题清单", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"plan.read", "workspace", "plan", "plan", "read", "计划查看", "查看计划", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"plan.manage", "workspace", "plan", "plan", "manage", "计划管理", "管理计划", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"competitor.read", "workspace", "competitor", "competitor", "read", "竞品查看", "查看竞品档案", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"competitor.manage", "workspace", "competitor", "competitor", "manage", "竞品管理", "管理竞品档案", "low", []string{"org_subtree", "tenant"}, "1.0.0"},
	{"case_study.read", "workspace", "case_study", "case_study", "read", "案例查看", "查看案例库", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"case_study.manage", "workspace", "case_study", "case_study", "manage", "案例管理", "管理案例库", "low", []string{"org_subtree", "tenant"}, "1.0.0"},
	{"knowledge.read", "workspace", "knowledge", "knowledge", "read", "知识库查看", "查看知识库", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"knowledge.manage", "workspace", "knowledge", "knowledge", "manage", "知识库管理", "管理知识库", "low", []string{"org_subtree", "tenant"}, "1.0.0"},
	{"trade_document.read", "document", "trade_document", "trade_document", "read", "外贸单证查看", "查看外贸单证", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"trade_document.manage", "document", "trade_document", "trade_document", "manage", "外贸单证管理", "管理外贸单证", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"trade_document.approve", "document", "trade_document", "trade_document", "approve", "外贸单证审批", "审批外贸单证", "medium", []string{"org_subtree", "tenant"}, "1.0.0"},
	{"exam.read", "training", "exam", "exam", "read", "考试查看", "查看考试", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"exam.manage", "training", "exam", "exam", "manage", "考试管理", "管理考试", "medium", []string{"org_subtree", "tenant"}, "1.0.0"},
	{"wecom.read", "integration", "wecom", "wecom", "read", "企微查看", "查看企微消息", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"wecom.send", "integration", "wecom", "wecom", "send", "企微发送", "发送企微消息", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"import_export.read", "system", "import_export", "import_export", "read", "导入导出查看", "查看导入导出任务", "low", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
	{"import_export.manage", "system", "import_export", "import_export", "manage", "导入导出管理", "管理导入导出任务", "medium", []string{"self", "org_subtree", "tenant"}, "1.0.0"},
}

// SeedIamPermissions 把权限目录播种进 permissions 表（幂等：已存在的 code 跳过）。
// 既有库（AutoMigrate=false）的目录由迁移脚本维护，不在启动期写库。
func SeedIamPermissions(db *gorm.DB) error {
	for _, s := range iamPermissionSeeds {
		scopesJSON, err := json.Marshal(s.Scopes)
		if err != nil {
			return err
		}
		row := model.Permission{
			Code:              s.Code,
			DomainName:        s.Domain,
			ModuleName:        s.Module,
			ResourceName:      s.Resource,
			ActionName:        s.Action,
			Name:              s.Name,
			Description:       s.Desc,
			RiskLevel:         s.Risk,
			ScopeModesJSON:    string(scopesJSON),
			Status:            "active",
			IntroducedVersion: s.Version,
			UpdatedAt:         time.Now().UTC(),
		}
		if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
			return fmt.Errorf("播种权限 %s: %w", s.Code, err)
		}
	}
	return nil
}
