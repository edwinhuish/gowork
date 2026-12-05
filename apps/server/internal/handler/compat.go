package handler

import (
	"time"

	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/server/ctxs"
)

// CompatHandler 是「兼容层」：前端首屏 refreshAll 一次性并行拉取的业务端点。
//
// 阶段三只要求这些端点返回 200 且形状被前端接受——列表为空、计数为 0、可选对象为 null。
// 前端 refreshAll 的 Promise.all 没有 catch，任一请求失败都会让整页停住，
// 所以这里必须把每条路由都注册出来、一律返回成功空数据，而不是让它们落到 404。
//
// 后续接真实业务时，逐条把这里的空数据换成真实查询，路径与响应形状保持不变。
type CompatHandler struct{}

// NewCompatHandler 构造兼容层 handler。
func NewCompatHandler() *CompatHandler { return &CompatHandler{} }

// emptyList 是所有「空集合」端点的公共返回：一个空数组。
//
// 用 any 作元素类型：阶段三不定义这些业务模型，前端只遍历数组，空数组足够。
func emptyList() []any { return []any{} }

// Summary 处理 GET /api/dashboard/summary：返回全零摘要，让仪表盘渲染成空面板。
func (h *CompatHandler) Summary(c fuego.ContextNoBody) (dto.DashboardSummary, error) {
	p, _ := ctxs.ActorFrom(c.Request().Context())
	owner := ""
	if p != nil {
		owner = p.UserID
	}
	return emptySummary(owner, c.QueryParam("period")), nil
}

// emptySummary 返回一份全零的仪表盘摘要：所有分组都是空数组，计数为 0。
func emptySummary(owner, period string) dto.DashboardSummary {
	now := time.Now().UTC()
	return dto.DashboardSummary{
		Period:           period,
		From:             now.AddDate(0, 0, -30).Format("2006-01-02"),
		To:               now.Format("2006-01-02"),
		ScopedOwner:      owner,
		StageBreakdown:   []dto.DashboardStageCount{},
		SourceBreakdown:  []dto.DashboardSourceCount{},
		OwnerBreakdown:   []dto.DashboardOwnerCount{},
		Trend:            []dto.DashboardTrendPoint{},
		RecentActivities: []dto.DashboardActivityEntry{},
		UpcomingTasks:    []dto.DashboardUpcomingTask{},
		Leaderboard:      []dto.DashboardLeaderRow{},
	}
}

// Customers 处理 GET /api/customers（含 ?scope=public）：两个列表端点都返回空。
func (h *CompatHandler) Customers(c fuego.ContextNoBody) (dto.EmptyCustomers, error) {
	return dto.EmptyCustomers{Customers: emptyList()}, nil
}

// Leads 处理 GET /api/leads（含 ?trash=true）。
func (h *CompatHandler) Leads(c fuego.ContextNoBody) (dto.EmptyLeads, error) {
	return dto.EmptyLeads{Leads: emptyList()}, nil
}

// Todos 处理 GET /api/todos。
func (h *CompatHandler) Todos(c fuego.ContextNoBody) (dto.EmptyTodos, error) {
	return dto.EmptyTodos{Todos: emptyList()}, nil
}

// Deals 处理 GET /api/deals。
func (h *CompatHandler) Deals(c fuego.ContextNoBody) (dto.EmptyDeals, error) {
	return dto.EmptyDeals{Deals: emptyList(), Events: emptyList()}, nil
}

// Reminders 处理 GET /api/reminders。
func (h *CompatHandler) Reminders(c fuego.ContextNoBody) (dto.EmptyReminders, error) {
	return dto.EmptyReminders{Reminders: emptyList()}, nil
}

// Jobs 处理 GET /api/import-export/jobs。
func (h *CompatHandler) Jobs(c fuego.ContextNoBody) (dto.EmptyJobs, error) {
	return dto.EmptyJobs{Jobs: emptyList()}, nil
}

// TradeDocuments 处理 GET /api/trade-documents。
func (h *CompatHandler) TradeDocuments(c fuego.ContextNoBody) (dto.EmptyTradeDocuments, error) {
	return dto.EmptyTradeDocuments{Documents: emptyList()}, nil
}

// DocumentDefaults 处理 GET /api/document-defaults。
func (h *CompatHandler) DocumentDefaults(c fuego.ContextNoBody) (dto.EmptyDocumentDefaults, error) {
	return dto.EmptyDocumentDefaults{Profile: dto.DocumentDefaultProfile{}}, nil
}

// DocumentAssets 处理 GET /api/document-assets。
func (h *CompatHandler) DocumentAssets(c fuego.ContextNoBody) (dto.EmptyDocumentAssets, error) {
	return dto.EmptyDocumentAssets{
		Letterheads: emptyList(), Stamps: emptyList(), Signatures: emptyList(),
	}, nil
}

// WecomMessages 处理 GET /api/wecom/messages。
func (h *CompatHandler) WecomMessages(c fuego.ContextNoBody) (dto.EmptyWecomMessages, error) {
	return dto.EmptyWecomMessages{Messages: emptyList()}, nil
}

// KnowledgeAssets 处理 GET /api/knowledge/assets。
func (h *CompatHandler) KnowledgeAssets(c fuego.ContextNoBody) (dto.EmptyKnowledgeAssets, error) {
	return dto.EmptyKnowledgeAssets{Assets: emptyList()}, nil
}

// Exams 处理 GET /api/exams。
func (h *CompatHandler) Exams(c fuego.ContextNoBody) (dto.EmptyExams, error) {
	return dto.EmptyExams{
		Exams:      emptyList(),
		Candidates: emptyList(),
		Report:     dto.ExamReport{CategoryRows: emptyList()},
	}, nil
}

// OcrJobCurrent 处理 GET /api/tools/ocr/jobs/current：没有进行中任务时 job 为 null。
func (h *CompatHandler) OcrJobCurrent(c fuego.ContextNoBody) (dto.EmptyOcrJob, error) {
	return dto.EmptyOcrJob{}, nil
}

// WebsiteOpportunities 处理 GET /api/tools/website-opportunities。
func (h *CompatHandler) WebsiteOpportunities(c fuego.ContextNoBody) (dto.EmptyWebsiteOpportunities, error) {
	return dto.EmptyWebsiteOpportunities{Opportunities: emptyList()}, nil
}

// ProspectAssignees 处理 GET /api/prospect-list/assignees。
func (h *CompatHandler) ProspectAssignees(c fuego.ContextNoBody) (dto.EmptyProspectAssignees, error) {
	return dto.EmptyProspectAssignees{Assignees: emptyList()}, nil
}

// AiConfig 处理 GET /api/tools/ai-config。
func (h *CompatHandler) AiConfig(c fuego.ContextNoBody) (dto.AiConfigResponse, error) {
	return dto.AiConfigResponse{Configs: emptyList()}, nil
}

// Problems 处理 GET /api/problems。
func (h *CompatHandler) Problems(c fuego.ContextNoBody) (dto.EmptyProblems, error) {
	return dto.EmptyProblems{Problems: emptyList()}, nil
}

// Memos 处理 GET /api/memos（含 ?trash=true）。
func (h *CompatHandler) Memos(c fuego.ContextNoBody) (dto.EmptyMemos, error) {
	return dto.EmptyMemos{Memos: emptyList()}, nil
}

// PlanTasks 处理 GET /api/plan-tasks。
func (h *CompatHandler) PlanTasks(c fuego.ContextNoBody) (dto.EmptyPlanTasks, error) {
	return dto.EmptyPlanTasks{Tasks: emptyList()}, nil
}

// PlanTemplates 处理 GET /api/plan-templates。
func (h *CompatHandler) PlanTemplates(c fuego.ContextNoBody) (dto.EmptyPlanTemplates, error) {
	return dto.EmptyPlanTemplates{Templates: emptyList()}, nil
}

// Competitors 处理 GET /api/competitors。
func (h *CompatHandler) Competitors(c fuego.ContextNoBody) (dto.EmptyCompetitors, error) {
	return dto.EmptyCompetitors{Competitors: emptyList()}, nil
}

// Peers 处理 GET /api/peers。
func (h *CompatHandler) Peers(c fuego.ContextNoBody) (dto.PeersResponse, error) {
	return dto.PeersResponse{Peers: emptyList()}, nil
}

// CaseStudies 处理 GET /api/case-studies。
func (h *CompatHandler) CaseStudies(c fuego.ContextNoBody) (dto.EmptyCaseStudies, error) {
	return dto.EmptyCaseStudies{CaseStudies: emptyList()}, nil
}

// CommissionProducts 处理 GET /api/commission/products。
func (h *CompatHandler) CommissionProducts(c fuego.ContextNoBody) (dto.CommissionProductsResponse, error) {
	return dto.CommissionProductsResponse{Products: emptyList(), Rules: emptyList(), Owners: emptyList()}, nil
}

// CommissionSalesRecords 处理 GET /api/commission/sales-records。
func (h *CompatHandler) CommissionSalesRecords(c fuego.ContextNoBody) (dto.CommissionSalesRecordsResponse, error) {
	return dto.CommissionSalesRecordsResponse{
		Records:         emptyList(),
		Owners:          emptyList(),
		SelectedOwnerID: c.QueryParam("ownerId"),
	}, nil
}

// CommissionCalculations 处理 GET /api/commission/calculations。
func (h *CompatHandler) CommissionCalculations(c fuego.ContextNoBody) (dto.CommissionCalculationsResponse, error) {
	return dto.CommissionCalculationsResponse{
		Calculations:    emptyList(),
		Items:           emptyList(),
		Owners:          emptyList(),
		SelectedOwnerID: c.QueryParam("ownerId"),
	}, nil
}

// ToolsProducts 处理 GET /api/tools/products（前端带 .catch，失败也会继续）。
func (h *CompatHandler) ToolsProducts(c fuego.ContextNoBody) (dto.EmptyProducts, error) {
	return dto.EmptyProducts{Products: emptyList(), Categories: []string{}}, nil
}

// ToolsShipments 处理 GET /api/tools/shipments（前端带 .catch）。
func (h *CompatHandler) ToolsShipments(c fuego.ContextNoBody) (dto.EmptyShipments, error) {
	return dto.EmptyShipments{Shipments: emptyList()}, nil
}
