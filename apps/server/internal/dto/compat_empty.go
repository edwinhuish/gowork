package dto

import "time"

// 本文件是「兼容层」的响应形状：前端 refreshAll 一次性并行拉取的端点（dashboard/summary
// 与二十余个列表）。阶段三只要求这些端点返回 200 且形状被前端接受——列表为空、
// 计数为 0、可选对象为 null。前端对每一项都是「取字段 → 存 state → 渲染」，
// 空集合不会报错，只是面板显示为空。

// ---------------------------------------------------------------------------
// 空集合响应的通用形状
// ---------------------------------------------------------------------------

// EmptyCustomers 对应 GET /api/customers 与 ?scope=public。
type EmptyCustomers struct {
	Customers   []any `json:"customers"`
	MineCount   int   `json:"mineCount"`
	PublicCount int   `json:"publicCount"`
}

// EmptyLeads 对应 GET /api/leads 与 ?trash=true。
type EmptyLeads struct {
	Leads []any `json:"leads"`
}

// EmptyTodos 对应 GET /api/todos。
type EmptyTodos struct {
	Todos []any `json:"todos"`
}

// EmptyDeals 对应 GET /api/deals：deals 与事件流一起返回。
type EmptyDeals struct {
	Deals  []any `json:"deals"`
	Events []any `json:"events"`
}

// EmptyReminders 对应 GET /api/reminders。
type EmptyReminders struct {
	Reminders []any `json:"reminders"`
}

// EmptyJobs 对应 GET /api/import-export/jobs。
type EmptyJobs struct {
	Jobs []any `json:"jobs"`
}

// EmptyTradeDocuments 对应 GET /api/trade-documents。
type EmptyTradeDocuments struct {
	Documents []any `json:"documents"`
}

// EmptyDocumentDefaults 对应 GET /api/document-defaults：profile 不可为空对象，
// 前端直接读它的字段（seller / bankInfo 等），这里给一个零值 profile。
type EmptyDocumentDefaults struct {
	Profile   DocumentDefaultProfile `json:"profile"`
	CanManage bool                   `json:"canManage"`
}

// DocumentDefaultProfile 是单证默认抬头。字段是前端 models.ts 的 DocumentDefaultProfile。
type DocumentDefaultProfile struct {
	TeamID               string `json:"teamId"`
	Seller               string `json:"seller"`
	BrandMarkText        string `json:"brandMarkText"`
	SellerAddress        string `json:"sellerAddress"`
	SellerContact        string `json:"sellerContact"`
	SellerPhone          string `json:"sellerPhone"`
	SellerEmail          string `json:"sellerEmail"`
	SellerWebsite        string `json:"sellerWebsite"`
	SellerTaxNo          string `json:"sellerTaxNo"`
	BankInfo             string `json:"bankInfo"`
	ValidityDays         int    `json:"validityDays"`
	Notes                string `json:"notes"`
	Language             string `json:"language"`
	TemplateStyle        string `json:"templateStyle"`
	LetterheadID         string `json:"letterheadId"`
	StampID              string `json:"stampId"`
	SignatureID          string `json:"signatureId"`
	IncludeProductImages bool   `json:"includeProductImages"`
	UpdatedBy            string `json:"updatedBy"`
	UpdatedAt            string `json:"updatedAt"`
}

// EmptyDocumentAssets 对应 GET /api/document-assets。
type EmptyDocumentAssets struct {
	Letterheads []any `json:"letterheads"`
	Stamps      []any `json:"stamps"`
	Signatures  []any `json:"signatures"`
	CanManage   bool  `json:"canManage"`
}

// EmptyWecomMessages 对应 GET /api/wecom/messages。
type EmptyWecomMessages struct {
	Messages []any `json:"messages"`
}

// EmptyKnowledgeAssets 对应 GET /api/knowledge/assets。
type EmptyKnowledgeAssets struct {
	Assets []any `json:"assets"`
}

// EmptyExams 对应 GET /api/exams：report 是对象，不能为 null，给零值。
type EmptyExams struct {
	Exams      []any      `json:"exams"`
	Report     ExamReport `json:"report"`
	CanManage  bool       `json:"canManage"`
	Candidates []any      `json:"candidates"`
}

// ExamReport 是考试报表的零值形状（前端 models.ts 的 ExamReport）。
type ExamReport struct {
	TotalAttempts  int   `json:"totalAttempts"`
	PassedAttempts int   `json:"passedAttempts"`
	RetakeAttempts int   `json:"retakeAttempts"`
	AverageScore   int   `json:"averageScore"`
	QuestionCount  int   `json:"questionCount"`
	CategoryRows   []any `json:"categoryRows"`
}

// EmptyOcrJob 对应 GET /api/tools/ocr/jobs/current：没有进行中的任务时 job 为 null，
// 前端读 ocr.job 存进 state.ocrJob，null 是合法值。
type EmptyOcrJob struct {
	Job *OcrJobStub `json:"job"`
}

// OcrJobStub 占位类型，阶段三不返回进行中的 OCR 任务。
type OcrJobStub struct{}

// EmptyWebsiteOpportunities 对应 GET /api/tools/website-opportunities。
type EmptyWebsiteOpportunities struct {
	Opportunities []any `json:"opportunities"`
}

// EmptyProspectAssignees 对应 GET /api/prospect-list/assignees。
type EmptyProspectAssignees struct {
	Assignees []any `json:"assignees"`
}

// AiConfigResponse 对应 GET /api/tools/ai-config：没有配置时 config 为 null，
// configs 为空数组（前端会退回 [config] 或空）。
type AiConfigResponse struct {
	Config  *AiModelConfig `json:"config"`
	Configs []any          `json:"configs"`
}

// AiModelConfig 占位：阶段三没有 AI 配置。
type AiModelConfig struct{}

// EmptyProblems 对应 GET /api/problems。
type EmptyProblems struct {
	Problems []any `json:"problems"`
}

// EmptyMemos 对应 GET /api/memos 与 ?trash=true。
type EmptyMemos struct {
	Memos []any `json:"memos"`
}

// EmptyPlanTasks 对应 GET /api/plan-tasks。
type EmptyPlanTasks struct {
	Tasks []any `json:"tasks"`
}

// EmptyPlanTemplates 对应 GET /api/plan-templates。
type EmptyPlanTemplates struct {
	Templates []any `json:"templates"`
}

// EmptyCompetitors 对应 GET /api/competitors。
type EmptyCompetitors struct {
	Competitors []any `json:"competitors"`
}

// PeersResponse 对应 GET /api/peers：三个计数都给 0。
type PeersResponse struct {
	Peers           []any `json:"peers"`
	MineCount       int   `json:"mineCount"`
	SharedCount     int   `json:"sharedCount"`
	SharedByMeCount int   `json:"sharedByMeCount"`
}

// EmptyCaseStudies 对应 GET /api/case-studies。
type EmptyCaseStudies struct {
	CaseStudies []any `json:"caseStudies"`
}

// CommissionProductsResponse 对应 GET /api/commission/products。
type CommissionProductsResponse struct {
	Products       []any `json:"products"`
	Rules          []any `json:"rules"`
	CanManage      bool  `json:"canManage"`
	CanSelectOwner bool  `json:"canSelectOwner"`
	Owners         []any `json:"owners"`
}

// CommissionSalesRecordsResponse 对应 GET /api/commission/sales-records。
type CommissionSalesRecordsResponse struct {
	Records         []any  `json:"records"`
	Owners          []any  `json:"owners"`
	CanSelectOwner  bool   `json:"canSelectOwner"`
	SelectedOwnerID string `json:"selectedOwnerId"`
}

// CommissionCalculationsResponse 对应 GET /api/commission/calculations。
type CommissionCalculationsResponse struct {
	Calculations    []any  `json:"calculations"`
	Items           []any  `json:"items"`
	CanReview       bool   `json:"canReview"`
	CanSelectOwner  bool   `json:"canSelectOwner"`
	Owners          []any  `json:"owners"`
	SelectedOwnerID string `json:"selectedOwnerId"`
}

// EmptyProducts 对应 GET /api/tools/products（前端带 .catch，可失败）。
type EmptyProducts struct {
	Products   []any    `json:"products"`
	Categories []string `json:"categories"`
}

// EmptyShipments 对应 GET /api/tools/shipments（前端带 .catch，可失败）。
type EmptyShipments struct {
	Shipments []any `json:"shipments"`
}

// emptySummary 返回一份全零的仪表盘摘要。
func emptySummary(owner, period string) DashboardSummary {
	now := time.Now().UTC()
	return DashboardSummary{
		Period:           period,
		From:             now.AddDate(0, 0, -30).Format("2006-01-02"),
		To:               now.Format("2006-01-02"),
		ScopedOwner:      owner,
		StageBreakdown:   []DashboardStageCount{},
		SourceBreakdown:  []DashboardSourceCount{},
		OwnerBreakdown:   []DashboardOwnerCount{},
		Trend:            []DashboardTrendPoint{},
		RecentActivities: []DashboardActivityEntry{},
		UpcomingTasks:    []DashboardUpcomingTask{},
		Leaderboard:      []DashboardLeaderRow{},
	}
}
