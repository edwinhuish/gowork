package dto

// 本文件是 GET /api/dashboard/summary 的响应形状。
//
// 形状以 apps/web/src/modules/models.ts 的 DashboardSummary 为准，语义照搬 Node
// packages/backend/src/routes/reports.ts。字段一个都不能少：前端对每个字段都是
// 「读出来 → 直接渲染」，缺字段会在首屏 refreshAll 之后报错。

// DashboardSummary 是仪表盘摘要。
type DashboardSummary struct {
	Scope          string                            `json:"scope"`
	ScopeLabels    DashboardScopeLabels              `json:"scopeLabels"`
	UpdatedAt      string                            `json:"updatedAt"`
	Periods        map[string]DashboardPeriodSummary `json:"periods"`
	Briefing       DashboardBriefing                 `json:"briefing"`
	Metrics        DashboardMetrics                  `json:"metrics"`
	Schedule       []DashboardScheduleItem           `json:"schedule"`
	Quality        DashboardQuality                  `json:"quality"`
	LeadFunnel     DashboardLeadFunnel               `json:"leadFunnel"`
	PipelineHealth []DashboardPipelineStage          `json:"pipelineHealth"`
	TodoInsights   DashboardTodoInsights             `json:"todoInsights"`
	PriorityTasks  []DashboardPriorityTask           `json:"priorityTasks"`
}

// DashboardScopeLabels 是业务 / 待办两段作用域文案。
type DashboardScopeLabels struct {
	Business string `json:"business"`
	Todos    string `json:"todos"`
}

// DashboardExpectedAmount 是某币种的预计成交金额。
type DashboardExpectedAmount struct {
	Currency string  `json:"currency"`
	Amount   float64 `json:"amount"`
}

// DashboardPeriodBriefing 是周期卡片的五段文案。
type DashboardPeriodBriefing struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Basis       string `json:"basis"`
	Action      string `json:"action"`
	Impact      string `json:"impact"`
}

// DashboardPeriodSummary 是今日 / 本周 / 本月三张周期卡片之一。
type DashboardPeriodSummary struct {
	Label             string                    `json:"label"`
	Start             string                    `json:"start"`
	End               string                    `json:"end"`
	ExpectedDeals     int                       `json:"expectedDeals"`
	ExpectedAmounts   []DashboardExpectedAmount `json:"expectedAmounts"`
	PendingTodos      int                       `json:"pendingTodos"`
	HighPriorityTodos int                       `json:"highPriorityTodos"`
	NewLeads          int                       `json:"newLeads"`
	Briefing          DashboardPeriodBriefing   `json:"briefing"`
}

// DashboardBriefing 是顶部「今日建议」卡片。
type DashboardBriefing struct {
	Title          string  `json:"title"`
	Description    string  `json:"description"`
	Basis          string  `json:"basis"`
	Action         string  `json:"action"`
	Impact         string  `json:"impact"`
	RiskAmount     float64 `json:"riskAmount"`
	RiskLabel      string  `json:"riskLabel"`
	ClosableDeals  int     `json:"closableDeals"`
	ClosableAmount float64 `json:"closableAmount"`
	UnreadWecom    int     `json:"unreadWecom"`
}

// DashboardMetrics 是核心指标区。
type DashboardMetrics struct {
	Customers            int     `json:"customers"`
	RiskCustomers        int     `json:"riskCustomers"`
	Todos                int     `json:"todos"`
	OverdueTodos         int     `json:"overdueTodos"`
	ForecastAmount       float64 `json:"forecastAmount"`
	WecomBoundRate       int     `json:"wecomBoundRate"`
	PendingKnowledge     int     `json:"pendingKnowledge"`
	ExamPassRate         int     `json:"examPassRate"`
	UnfinishedExams      int     `json:"unfinishedExams"`
	CustomerCompleteness int     `json:"customerCompleteness"`
}

// DashboardScheduleItem 是日程面板的一条。
type DashboardScheduleItem struct {
	Time     string `json:"time"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	Tone     string `json:"tone"`
}

// DashboardQuality 是质量面板。
type DashboardQuality struct {
	FollowHealth     int     `json:"followHealth"`
	OverdueRate      int     `json:"overdueRate"`
	AvgResponseHours float64 `json:"avgResponseHours"`
}

// DashboardLeadFunnelStage 是线索漏斗的一层。
type DashboardLeadFunnelStage struct {
	Key            string `json:"key"`
	Label          string `json:"label"`
	Count          int    `json:"count"`
	ConversionRate int    `json:"conversionRate"`
}

// DashboardLeadFunnel 是线索漏斗整体。
type DashboardLeadFunnel struct {
	Stages             []DashboardLeadFunnelStage `json:"stages"`
	TodayAdded         int                        `json:"todayAdded"`
	FilteredOut        int                        `json:"filteredOut"`
	DealConversionRate int                        `json:"dealConversionRate"`
}

// DashboardPipelineStage 是管道健康度的一行。
type DashboardPipelineStage struct {
	Stage     string  `json:"stage"`
	Count     int     `json:"count"`
	Amount    float64 `json:"amount"`
	RiskCount int     `json:"riskCount"`
	Width     int     `json:"width"`
	Tone      string  `json:"tone"`
}

// DashboardTodoTypeRow 是待办类型分布的一行。
type DashboardTodoTypeRow struct {
	Type  string `json:"type"`
	Label string `json:"label"`
	Count int    `json:"count"`
	Risk  string `json:"risk"`
}

// DashboardWeekLoad 是「本周负荷」的一格。
type DashboardWeekLoad struct {
	Day   string `json:"day"`
	Count int    `json:"count"`
}

// DashboardTodoInsights 是待办洞察区。
type DashboardTodoInsights struct {
	Total          int                    `json:"total"`
	Overdue        int                    `json:"overdue"`
	CompletionRate int                    `json:"completionRate"`
	ImpactAmount   float64                `json:"impactAmount"`
	TypeRows       []DashboardTodoTypeRow `json:"typeRows"`
	WeekLoad       []DashboardWeekLoad    `json:"weekLoad"`
	HistoryCount   int                    `json:"historyCount"`
	HistoryAmount  float64                `json:"historyAmount"`
}

// DashboardPriorityTask 是「优先推进」列表的一条。
type DashboardPriorityTask struct {
	ID         string `json:"id"`
	CustomerID string `json:"customerId"`
	Title      string `json:"title"`
	Subtitle   string `json:"subtitle"`
	Score      int    `json:"score"`
	Reason     string `json:"reason"`
	Action     string `json:"action"`
	Tone       string `json:"tone"`
	Badge      string `json:"badge"`
}

// DashboardExamStats 是仪表盘需要的考试侧统计。
//
// 报告口径与 GET /api/exams 共用 ExamService.examReport / canAccessExam，
// 避免仪表盘与考试页对同一批作答算出两个通过率。
type DashboardExamStats struct {
	TotalAttempts  int `json:"totalAttempts"`
	PassedAttempts int `json:"passedAttempts"`
	Unfinished     int `json:"unfinished"`
}
