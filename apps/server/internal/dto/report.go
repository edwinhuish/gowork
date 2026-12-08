package dto

// 本文件是报表与团队看板（TODO D1）的对外形状，移植 Node
// packages/backend/src/routes/reports.ts 的 leaderboard / badges /
// priority-tasks/batch-process / executive 四组端点。契约见
// docs/contracts/api.md 8f 节；金额一律原币分列，不跨币种合计。

// ---- GET /api/dashboard/leaderboard ----

// ReportLeaderboardEntry 是排行榜单行。
type ReportLeaderboardEntry struct {
	UserID         string  `json:"userId"`
	UserName       string  `json:"userName"`
	Avatar         *string `json:"avatar"`
	WonAmount      float64 `json:"wonAmount"`
	WonCount       int     `json:"wonCount"`
	NewCustomers   int     `json:"newCustomers"`
	ConversionRate int     `json:"conversionRate"`
	FollowUps      int     `json:"followUps"`
	Score          int     `json:"score"`
	PrevWonAmount  float64 `json:"prevWonAmount"`
	Rank           int     `json:"rank"`
}

// ReportLeaderboardResponse 是排行榜响应。
type ReportLeaderboardResponse struct {
	Scope   string                   `json:"scope"`
	Period  string                   `json:"period"`
	Entries []ReportLeaderboardEntry `json:"entries"`
}

// ---- GET /api/dashboard/badges ----

// ReportBadge 是单枚成就徽章。
type ReportBadge struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Icon     string `json:"icon"`
	Desc     string `json:"desc"`
	Earned   bool   `json:"earned"`
	Progress string `json:"progress"`
}

// ReportBadgesResponse 是徽章响应。
type ReportBadgesResponse struct {
	Badges      []ReportBadge `json:"badges"`
	EarnedCount int           `json:"earnedCount"`
	TotalCount  int           `json:"totalCount"`
}

// ---- POST /api/dashboard/priority-tasks/batch-process ----

// ReportPriorityBatchResponse 是批量生成跟进优先级待办的响应。
type ReportPriorityBatchResponse struct {
	Created   []TodoResponse `json:"created"`
	Processed int            `json:"processed"`
	Skipped   int            `json:"skipped"`
}

// ---- GET /api/reports/executive ----

// ReportMoneyRow 是按币种分列的金额行（与 DashboardExpectedAmount 同形，
// executive 的派生口径里 amountFor 可加权，独立定义避免复用产生歧义）。
type ReportMoneyRow struct {
	Currency string  `json:"currency"`
	Amount   float64 `json:"amount"`
}

// ReportExecutiveScope 是数据范围说明。
type ReportExecutiveScope struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// ReportExecutivePeriod 是统计周期说明。
type ReportExecutivePeriod struct {
	Label       string `json:"label"`
	Start       string `json:"start"`
	End         string `json:"end"`
	ForecastEnd string `json:"forecastEnd"`
	AsOf        string `json:"asOf"`
	Timezone    string `json:"timezone"`
}

// ReportExecutiveAmountBasis 是金额口径说明。
type ReportExecutiveAmountBasis struct {
	Label               string   `json:"label"`
	Currencies          []string `json:"currencies"`
	ExchangeRateApplied bool     `json:"exchangeRateApplied"`
}

// ReportExecutiveMetrics 是顶层核心指标。
type ReportExecutiveMetrics struct {
	ActiveDealCount   int              `json:"activeDealCount"`
	ActivePipeline    []ReportMoneyRow `json:"activePipeline"`
	WeightedForecast  []ReportMoneyRow `json:"weightedForecast"`
	ExpectedThisMonth []ReportMoneyRow `json:"expectedThisMonth"`
	WonThisMonth      []ReportMoneyRow `json:"wonThisMonth"`
	RiskAmounts       []ReportMoneyRow `json:"riskAmounts"`
	RiskDealCount     int              `json:"riskDealCount"`
	WinRate           *int             `json:"winRate"`
	ClosedCount       int              `json:"closedCount"`
}

// ReportExecutiveConclusion 是一条结论卡。
type ReportExecutiveConclusion struct {
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

// ReportExecutiveFunnelRow 是漏斗一行。
type ReportExecutiveFunnelRow struct {
	Stage     string           `json:"stage"`
	Count     int              `json:"count"`
	Amounts   []ReportMoneyRow `json:"amounts"`
	RiskCount int              `json:"riskCount"`
	Weight    float64          `json:"weight"`
	Width     int              `json:"width"`
}

// ReportExecutiveMarketRow 是市场分布一行。
type ReportExecutiveMarketRow struct {
	Region    string           `json:"region"`
	Count     int              `json:"count"`
	Share     int              `json:"share"`
	Amounts   []ReportMoneyRow `json:"amounts"`
	RiskCount int              `json:"riskCount"`
}

// ReportExecutiveForecastRow 是按阶段加权预测一行。
type ReportExecutiveForecastRow struct {
	Stage           string           `json:"stage"`
	Count           int              `json:"count"`
	Weight          float64          `json:"weight"`
	WeightedAmounts []ReportMoneyRow `json:"weightedAmounts"`
}

// ReportExecutivePerformanceRow 是成员经营效率一行。
type ReportExecutivePerformanceRow struct {
	OwnerID         string           `json:"ownerId"`
	Owner           string           `json:"owner"`
	CustomerCount   int              `json:"customerCount"`
	FollowUpCount   int              `json:"followUpCount"`
	ActiveDealCount int              `json:"activeDealCount"`
	ForecastAmounts []ReportMoneyRow `json:"forecastAmounts"`
	RiskCount       int              `json:"riskCount"`
	RiskLabel       string           `json:"riskLabel"`
}

// ReportExecutiveRiskRow 是一条风险商机行。
type ReportExecutiveRiskRow struct {
	ID              string   `json:"id"`
	CustomerID      string   `json:"customerId"`
	Title           string   `json:"title"`
	Customer        string   `json:"customer"`
	Owner           string   `json:"owner"`
	Stage           string   `json:"stage"`
	Amount          float64  `json:"amount"`
	Currency        string   `json:"currency"`
	RiskReasons     []string `json:"riskReasons"`
	NextAction      string   `json:"nextAction"`
	ExpectedCloseAt string   `json:"expectedCloseAt"`
}

// ReportExecutiveAction 是一条建议动作。
type ReportExecutiveAction struct {
	DealID     string `json:"dealId"`
	CustomerID string `json:"customerId"`
	Title      string `json:"title"`
	Detail     string `json:"detail"`
}

// ReportExecutiveResponse 是经营快照响应（顶层字段顺序对齐 Node res.json）。
type ReportExecutiveResponse struct {
	Title            string                          `json:"title"`
	Scope            ReportExecutiveScope            `json:"scope"`
	Period           ReportExecutivePeriod           `json:"period"`
	AmountBasis      ReportExecutiveAmountBasis      `json:"amountBasis"`
	DataStatus       string                          `json:"dataStatus"`
	Headline         string                          `json:"headline"`
	Note             string                          `json:"note"`
	ReportNote       string                          `json:"reportNote"`
	Metrics          ReportExecutiveMetrics          `json:"metrics"`
	Conclusions      []ReportExecutiveConclusion     `json:"conclusions"`
	Funnel           []ReportExecutiveFunnelRow      `json:"funnel"`
	Market           []ReportExecutiveMarketRow      `json:"market"`
	ForecastByStage  []ReportExecutiveForecastRow    `json:"forecastByStage"`
	PerformanceTitle string                          `json:"performanceTitle"`
	Performance      []ReportExecutivePerformanceRow `json:"performance"`
	RiskRows         []ReportExecutiveRiskRow        `json:"riskRows"`
	Actions          []ReportExecutiveAction         `json:"actions"`
	Definitions      []string                        `json:"definitions"`
}

// ---- PATCH /api/reports/executive/note ----

// ReportExecutiveNoteRequest 是经营备注请求体。
type ReportExecutiveNoteRequest struct {
	Note string `json:"note"`
}

// ReportExecutiveNoteResponse 是经营备注响应。
type ReportExecutiveNoteResponse struct {
	Note string `json:"note"`
}
