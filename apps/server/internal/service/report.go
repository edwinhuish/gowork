package service

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/authz"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// 本文件移植 Node packages/backend/src/routes/reports.ts 的其余四个端点：
// GET /api/dashboard/leaderboard、GET /api/dashboard/badges、
// POST /api/dashboard/priority-tasks/batch-process、GET /api/reports/executive
// 以及 PATCH /api/reports/executive/note（TODO D1）。
// 契约见 docs/contracts/api.md 8f 节，逐条对齐 Node 的过滤、四舍五入与文案。
//
// 已知降级：Go 尚未解析 iamDataScope，executive 的 scope 恒为
// self/「本人业务」、performanceTitle 恒「个人经营效率」（与 summary 同口径）；
// executive 的时区统一 Asia/Shanghai，Node 是服务器本地时区，差异已登记契约。

// ReportService 是报表与团队看板的业务入口。
type ReportService interface {
	// Leaderboard 返回当前身份可见成员的业绩排行。
	Leaderboard(ctx context.Context, actor *ctxs.Principal, period string) (dto.ReportLeaderboardResponse, error)
	// Badges 返回登录人本人的成就徽章。
	Badges(ctx context.Context, actor *ctxs.Principal) (dto.ReportBadgesResponse, error)
	// PriorityTasksBatch 为当前身份批量生成「跟进优先级」待办。
	PriorityTasksBatch(ctx context.Context, actor *ctxs.Principal) (dto.ReportPriorityBatchResponse, error)
	// Executive 返回经营快照。
	Executive(ctx context.Context, actor *ctxs.Principal) (dto.ReportExecutiveResponse, error)
	// SaveExecutiveNote 写入经营备注。
	SaveExecutiveNote(ctx context.Context, actor *ctxs.Principal, note string) (dto.ReportExecutiveNoteResponse, error)
}

type reportService struct {
	reports   repository.ReportRepository
	users     repository.UserRepository
	customers repository.CustomerRepository
	leads     repository.LeadRepository
	deals     repository.DealRepository
	todos     repository.TodoRepository
	mysqlOnly bool
}

// NewReportService 构造报表服务；mysqlOnly 为 true 时非 mysql 方言直接 501。
func NewReportService(
	reports repository.ReportRepository,
	users repository.UserRepository,
	customers repository.CustomerRepository,
	leads repository.LeadRepository,
	deals repository.DealRepository,
	todos repository.TodoRepository,
	mysqlOnly bool,
) ReportService {
	return &reportService{
		reports:   reports,
		users:     users,
		customers: customers,
		leads:     leads,
		deals:     deals,
		todos:     todos,
		mysqlOnly: mysqlOnly,
	}
}

var errDialectUnsupported = errs.New(501, "报表聚合仅支持 mysql 存储")

// leaderboardPeriods 对齐 Node PERIOD_CONFIG。
var leaderboardPeriods = map[string]struct {
	days  int
	label string
}{
	"week":    {7, "近7天"},
	"month":   {30, "近30天"},
	"quarter": {90, "近90天"},
	"year":    {365, "近365天"},
}

func (s *reportService) checkDialect() error {
	if s.mysqlOnly {
		return nil
	}
	return errDialectUnsupported
}

// ---- GET /api/dashboard/leaderboard ----

func (s *reportService) Leaderboard(ctx context.Context, actor *ctxs.Principal, period string) (dto.ReportLeaderboardResponse, error) {
	if err := s.checkDialect(); err != nil {
		return dto.ReportLeaderboardResponse{}, err
	}
	if actor == nil || actor.UserID == "" {
		return dto.ReportLeaderboardResponse{}, errs.ErrUnauthorized
	}
	cfg, ok := leaderboardPeriods[period]
	if !ok {
		// Node：String(req.query.period || "week")，非法值一律回退 7 天窗口，不报 400。
		cfg = leaderboardPeriods["week"]
	}

	teamID := actor.TeamID()
	members, err := s.users.ListActiveByTeam(ctx, teamID)
	if err != nil {
		return dto.ReportLeaderboardResponse{}, fmt.Errorf("读取团队成员: %w", err)
	}
	visible := make([]model.User, 0, len(members))
	for i := range members {
		if authz.CanSeeOwner(actor, members[i].ID, members[i].TeamID) {
			visible = append(visible, members[i])
		}
	}
	if len(visible) == 0 {
		// 团队过滤后为空（例如 owner 不可见）仍按本人兜底。
		visible = append(visible, model.User{ID: actor.UserID, Name: actor.Name, Avatar: nil})
	}

	now := time.Now()
	to := now
	from := now.AddDate(0, 0, -cfg.days)
	prevFrom := now.AddDate(0, 0, -cfg.days*2)

	ownerIDs := make([]string, 0, len(visible))
	for i := range visible {
		ownerIDs = append(ownerIDs, visible[i].ID)
	}
	cur, err := s.reports.LeaderboardWindow(ctx, ownerIDs, from, to)
	if err != nil {
		return dto.ReportLeaderboardResponse{}, err
	}
	prev, err := s.reports.LeaderboardWindow(ctx, ownerIDs, prevFrom, from)
	if err != nil {
		return dto.ReportLeaderboardResponse{}, err
	}
	curByID := make(map[string]repository.ReportOwnerWindowStat, len(cur))
	for _, row := range cur {
		curByID[row.OwnerID] = row
	}
	prevByID := make(map[string]repository.ReportOwnerWindowStat, len(prev))
	for _, row := range prev {
		prevByID[row.OwnerID] = row
	}

	entries := make([]dto.ReportLeaderboardEntry, 0, len(visible))
	for i := range visible {
		user := visible[i]
		row := curByID[user.ID]
		prevRow := prevByID[user.ID]

		conversionRate := 0
		if row.TotalDeals > 0 {
			conversionRate = int(math.Round(float64(row.WonTotal) / float64(row.TotalDeals) * 100))
		}
		score := int(math.Round(row.WonAmount/1000 +
			float64(row.WonCount)*200 +
			float64(row.NewCustomers)*500 +
			float64(row.FollowUps)*20))
		entries = append(entries, dto.ReportLeaderboardEntry{
			UserID:         user.ID,
			UserName:       user.Name,
			Avatar:         user.Avatar,
			WonAmount:      row.WonAmount,
			WonCount:       int(row.WonCount),
			NewCustomers:   int(row.NewCustomers),
			ConversionRate: conversionRate,
			FollowUps:      int(row.FollowUps),
			Score:          score,
			PrevWonAmount:  prevRow.WonAmount,
		})
	}

	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].WonAmount != entries[j].WonAmount {
			return entries[i].WonAmount > entries[j].WonAmount
		}
		if entries[i].NewCustomers != entries[j].NewCustomers {
			return entries[i].NewCustomers > entries[j].NewCustomers
		}
		return entries[i].Score > entries[j].Score
	})
	for i := range entries {
		entries[i].Rank = i + 1
	}

	canCompare := false
	for i := range entries {
		if entries[i].UserID != actor.UserID {
			canCompare = true
			break
		}
	}
	scope := "仅本人"
	if canCompare {
		scope = "授权范围"
	}
	if !canCompare {
		kept := make([]dto.ReportLeaderboardEntry, 0, 1)
		for i := range entries {
			if entries[i].UserID == actor.UserID {
				kept = append(kept, entries[i])
			}
		}
		entries = kept
	}
	return dto.ReportLeaderboardResponse{
		Scope:   scope,
		Period:  cfg.label,
		Entries: entries,
	}, nil
}

// ---- GET /api/dashboard/badges ----

func (s *reportService) Badges(ctx context.Context, actor *ctxs.Principal) (dto.ReportBadgesResponse, error) {
	if err := s.checkDialect(); err != nil {
		return dto.ReportBadgesResponse{}, err
	}
	if actor == nil || actor.UserID == "" {
		return dto.ReportBadgesResponse{}, errs.ErrUnauthorized
	}

	now := time.Now()
	st, err := s.reports.BadgeStat(ctx, actor.UserID, now.AddDate(0, 0, -7),
		time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, shanghai),
		time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, shanghai))
	if err != nil {
		return dto.ReportBadgesResponse{}, err
	}

	wonCount := int(st.WonCount)
	weekFollowUps := int(st.WeekFollowUps)
	monthWon := int(st.MonthWonCount)
	customerCount := int(st.CustomerCount)
	sampleCount := int(st.SampleCount)
	totalAmount := st.TotalAmount

	firstWon := wonCount >= 1
	streak7 := weekFollowUps >= 7
	monthlyChamp := monthWon >= 3
	explorer := customerCount >= 20
	sampleMaster := sampleCount >= 5
	millionaire := totalAmount >= 100000
	bigDeal := st.BigDealCount >= 1
	fastCloser := st.FastCloserDeals >= 1

	badges := []dto.ReportBadge{
		{ID: "first_won", Name: "首单达成", Icon: "🎯", Desc: "完成第一笔成交订单", Earned: firstWon,
			Progress: fmt.Sprintf("%d/1", wonCount)},
		{ID: "streak_7", Name: "持续跟进", Icon: "🔥", Desc: "连续7天有跟进记录", Earned: streak7,
			Progress: fmt.Sprintf("%d/7天", weekFollowUps)},
		{ID: "monthly_champ", Name: "月度之星", Icon: "⭐", Desc: "当月成交3笔以上", Earned: monthlyChamp,
			Progress: fmt.Sprintf("%d/3", monthWon)},
		{ID: "explorer", Name: "客户开拓者", Icon: "🧭", Desc: "名下客户达20个", Earned: explorer,
			Progress: fmt.Sprintf("%d/20", customerCount)},
		{ID: "sample_master", Name: "样品达人", Icon: "📦", Desc: "推动5个商机进入样品阶段", Earned: sampleMaster,
			Progress: fmt.Sprintf("%d/5", sampleCount)},
		{ID: "millionaire", Name: "十万俱乐部", Icon: "💰", Desc: "累计成交金额达$100K", Earned: millionaire,
			Progress: fmt.Sprintf("$%dK/$100K", int(math.Round(totalAmount/1000)))},
		{ID: "big_deal", Name: "大单猎手", Icon: "🏆", Desc: "单笔成交金额超$50K", Earned: bigDeal,
			Progress: boolProgress(bigDeal)},
		{ID: "fast_closer", Name: "闪电成交", Icon: "⚡", Desc: "7天内从创建到成交", Earned: fastCloser,
			Progress: boolProgress(fastCloser)},
	}

	earnedCount := 0
	for i := range badges {
		if badges[i].Earned {
			earnedCount++
		}
	}
	return dto.ReportBadgesResponse{
		Badges:      badges,
		EarnedCount: earnedCount,
		TotalCount:  8,
	}, nil
}

func boolProgress(earned bool) string {
	if earned {
		return "已达成"
	}
	return "未达成"
}

// ---- POST /api/dashboard/priority-tasks/batch-process ----

func (s *reportService) PriorityTasksBatch(ctx context.Context, actor *ctxs.Principal) (dto.ReportPriorityBatchResponse, error) {
	if actor == nil || actor.UserID == "" {
		return dto.ReportPriorityBatchResponse{}, errs.ErrUnauthorized
	}
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return dto.ReportPriorityBatchResponse{}, err
	}
	teamID := actor.TeamID()
	if teamID == "" {
		return dto.ReportPriorityBatchResponse{}, errs.ErrForbidden
	}

	customers, err := s.customers.ListByTeam(ctx, teamID)
	if err != nil {
		return dto.ReportPriorityBatchResponse{}, fmt.Errorf("读取客户: %w", err)
	}
	deals, err := s.deals.ListByTeam(ctx, teamID)
	if err != nil {
		return dto.ReportPriorityBatchResponse{}, fmt.Errorf("读取商机: %w", err)
	}
	todos, err := s.todos.ListByTeam(ctx, teamID)
	if err != nil {
		return dto.ReportPriorityBatchResponse{}, fmt.Errorf("读取待办: %w", err)
	}

	scopedCustomers := make([]model.Customer, 0, len(customers))
	for i := range customers {
		if authz.CanSeeOwner(actor, customers[i].OwnerID, customers[i].TeamID) {
			scopedCustomers = append(scopedCustomers, customers[i])
		}
	}
	scopedDeals := make([]model.Deal, 0, len(deals))
	for i := range deals {
		deal := deals[i]
		if !authz.CanSeeOwner(actor, deal.OwnerID, deal.TeamID) {
			continue
		}
		if deal.ArchivedAt != nil || deal.Stage == "成交" || deal.Stage == "丢单" {
			continue
		}
		scopedDeals = append(scopedDeals, deal)
	}
	scopedTodos := make([]model.Todo, 0, len(todos))
	for i := range todos {
		if authz.CanSeeOwner(actor, todos[i].OwnerID, todos[i].TeamID) {
			scopedTodos = append(scopedTodos, todos[i])
		}
	}
	pendingTodos := make([]model.Todo, 0, len(scopedTodos))
	for i := range scopedTodos {
		if !scopedTodos[i].Done && scopedTodos[i].HistoryAt == nil {
			pendingTodos = append(pendingTodos, scopedTodos[i])
		}
	}

	customerByID := make(map[string]*model.Customer, len(scopedCustomers))
	for i := range scopedCustomers {
		customerByID[scopedCustomers[i].ID] = &scopedCustomers[i]
	}
	tasks := buildPriorityTasks(scopedDeals, customerByID, pendingTodos)
	if len(tasks) > 3 {
		tasks = tasks[:3]
	}

	now := time.Now()
	created := make([]dto.TodoResponse, 0, len(tasks))
	for _, task := range tasks {
		// 查重：本人未完成且同标题去重（对齐 Node todos.some）。
		exists := false
		for j := range todos {
			t := todos[j]
			if t.OwnerID == actor.UserID && !t.Done && t.Related == task.deal.Title &&
				strings.Contains(t.Title, "跟进优先级") {
				exists = true
				break
			}
		}
		if exists {
			continue
		}
		priority := "normal"
		if task.score >= 80 {
			priority = "high"
		} else if task.score >= 60 {
			priority = "medium"
		}
		impact := task.deal.Amount
		// Node id 第三段是已创建数（created.length），不是循环下标。
		todo := &model.Todo{
			ID:           fmt.Sprintf("t_priority_%s_%d_%d", task.deal.ID, now.UnixMilli(), len(created)),
			Title:        "跟进优先级：" + task.action,
			Type:         "customer",
			Priority:     priority,
			Status:       "pending",
			SortOrder:    0,
			DueAt:        currentMinuteText(now),
			OwnerID:      actor.UserID,
			TeamID:       teamID,
			Related:      task.deal.Title,
			Done:         false,
			ImpactAmount: &impact,
			CreatedAt:    now,
			CustomerID:   task.deal.CustomerID,
		}
		if err := s.todos.Create(ctx, todo); err != nil {
			return dto.ReportPriorityBatchResponse{}, fmt.Errorf("写入跟进优先级待办: %w", err)
		}
		created = append(created, todoToResponse(todo))
	}

	processed := len(tasks)
	return dto.ReportPriorityBatchResponse{
		Created:   created,
		Processed: processed,
		Skipped:   processed - len(created),
	}, nil
}

// ---- GET /api/reports/executive ----

func (s *reportService) Executive(ctx context.Context, actor *ctxs.Principal) (dto.ReportExecutiveResponse, error) {
	if err := s.checkDialect(); err != nil {
		return dto.ReportExecutiveResponse{}, err
	}
	if actor == nil || actor.UserID == "" {
		return dto.ReportExecutiveResponse{}, errs.ErrUnauthorized
	}
	teamID := actor.TeamID()

	now := time.Now()
	today := chinaDateKey(now)
	periodStart := today[:7] + "-01"
	periodEnd := monthEnd(today)

	owner, err := s.users.FindByID(ctx, actor.UserID)
	if err != nil {
		return dto.ReportExecutiveResponse{}, fmt.Errorf("读取账号: %w", err)
	}

	customers, err := s.customers.ListByTeam(ctx, teamID)
	if err != nil {
		return dto.ReportExecutiveResponse{}, fmt.Errorf("读取客户: %w", err)
	}
	deals, err := s.deals.ListByTeam(ctx, teamID)
	if err != nil {
		return dto.ReportExecutiveResponse{}, fmt.Errorf("读取商机: %w", err)
	}

	// 可见性：客户过 canSeeOwner；商机必须客户可见（与 summary 的差异点）。
	scopedCustomers := make([]model.Customer, 0, len(customers))
	scopedCustomerIDs := make(map[string]bool, len(customers))
	for i := range customers {
		c := customers[i]
		if authz.CanSeeOwner(actor, c.OwnerID, c.TeamID) {
			scopedCustomers = append(scopedCustomers, c)
			scopedCustomerIDs[c.ID] = true
		}
	}
	scopedDeals := make([]model.Deal, 0, len(deals))
	for i := range deals {
		deal := deals[i]
		if !authz.CanSeeOwner(actor, deal.OwnerID, deal.TeamID) || !scopedCustomerIDs[deal.CustomerID] {
			continue
		}
		scopedDeals = append(scopedDeals, deal)
	}
	activeDeals := make([]model.Deal, 0, len(scopedDeals))
	for i := range scopedDeals {
		deal := scopedDeals[i]
		if deal.ArchivedAt != nil || deal.Stage == "成交" || deal.Stage == "丢单" {
			continue
		}
		activeDeals = append(activeDeals, deal)
	}

	customerByID := make(map[string]*model.Customer, len(scopedCustomers))
	for i := range scopedCustomers {
		customerByID[scopedCustomers[i].ID] = &scopedCustomers[i]
	}
	// Node userMap = store.users 全量：风险行与效率行的 owner 名按全量 users 取。
	allUsers, err := s.users.List(ctx)
	if err != nil {
		return dto.ReportExecutiveResponse{}, fmt.Errorf("读取账号列表: %w", err)
	}
	nameByID := make(map[string]string, len(allUsers))
	for i := range allUsers {
		nameByID[allUsers[i].ID] = allUsers[i].Name
	}

	// 本月已关闭（closedAt || stageChangedAt || '' 前 10 位 ∈ [periodStart, asOfDate]）。
	periodClosed := make([]model.Deal, 0, len(scopedDeals))
	for i := range scopedDeals {
		deal := scopedDeals[i]
		if deal.Stage != "成交" && deal.Stage != "丢单" {
			continue
		}
		key := dealClosedDateKey(deal)
		if key >= periodStart && key <= today {
			periodClosed = append(periodClosed, deal)
		}
	}
	wonDeals := make([]model.Deal, 0, len(periodClosed))
	for i := range periodClosed {
		if periodClosed[i].Stage == "成交" {
			wonDeals = append(wonDeals, periodClosed[i])
		}
	}

	// expectedThisMonth：expectedCloseAt 字符串直接比较（对齐 Node）。
	expectedThisMonth := make([]model.Deal, 0, len(activeDeals))
	for i := range activeDeals {
		d := activeDeals[i]
		if d.ExpectedCloseAt >= periodStart && d.ExpectedCloseAt <= periodEnd {
			expectedThisMonth = append(expectedThisMonth, d)
		}
	}

	// ── 风险行 ────────────────────────────────────────────────────────────
	riskRows := make([]dto.ReportExecutiveRiskRow, 0)
	riskDealIDs := make([]string, 0)
	for i := range activeDeals {
		deal := activeDeals[i]
		customer := customerByID[deal.CustomerID]
		reasons := make([]string, 0, 5)
		if customer != nil && strings.Contains(customer.NextReminder, "逾期") {
			reasons = append(reasons, "跟进已逾期")
		}
		if customer != nil && customer.Health < 60 {
			reasons = append(reasons, "客户健康度偏低")
		}
		if deal.ExpectedCloseAt != "" && deal.ExpectedCloseAt < today {
			reasons = append(reasons, "预计成交日已过")
		}
		if strings.TrimSpace(deal.NextAction) == "" {
			reasons = append(reasons, "缺少下一动作")
		}
		if strings.TrimSpace(deal.NextActionAt) == "" {
			reasons = append(reasons, "缺少动作日期")
		}
		if len(reasons) == 0 {
			continue
		}
		riskDealIDs = append(riskDealIDs, deal.ID)
		company := ""
		if customer != nil {
			company = customer.Company
		}
		if company == "" {
			company = "客户待确认"
		}
		ownerLabel := deal.OwnerID
		if name, ok := nameByID[deal.OwnerID]; ok && name != "" {
			ownerLabel = name
		}
		riskRows = append(riskRows, dto.ReportExecutiveRiskRow{
			ID:              deal.ID,
			CustomerID:      deal.CustomerID,
			Title:           deal.Title,
			Customer:        company,
			Owner:           ownerLabel,
			Stage:           deal.Stage,
			Amount:          deal.Amount,
			Currency:        deal.Currency,
			RiskReasons:     reasons,
			NextAction:      deal.NextAction,
			ExpectedCloseAt: deal.ExpectedCloseAt,
		})
	}

	// ── 漏斗 / 市场分布 / 加权预测 ─────────────────────────────────────────
	stageWeights := map[string]float64{
		"询盘": 0.05, "已联系": 0.1, "已报价": 0.3, "样品": 0.5, "谈判": 0.7,
	}
	stageOrder := []string{"询盘", "已联系", "已报价", "样品", "谈判"}
	stageRows := make(map[string][]model.Deal)
	for i := range activeDeals {
		stage := activeDeals[i].Stage
		if _, ok := stageWeights[stage]; !ok {
			continue
		}
		stageRows[stage] = append(stageRows[stage], activeDeals[i])
	}
	maxStageCount := 0
	for _, stage := range stageOrder {
		if len(stageRows[stage]) > maxStageCount {
			maxStageCount = len(stageRows[stage])
		}
	}
	funnelWidth := func(count int) int {
		if count == 0 {
			return 0
		}
		return int(math.Max(8, math.Round(float64(count)/float64(maxStageCount)*100)))
	}
	funnel := make([]dto.ReportExecutiveFunnelRow, 0, len(stageOrder)+1)
	for _, stage := range stageOrder {
		rows := stageRows[stage]
		amounts := reportMoneyRowsFrom(rows, func(d model.Deal) float64 { return d.Amount })
		funnel = append(funnel, dto.ReportExecutiveFunnelRow{
			Stage: stage, Count: len(rows), Amounts: amounts,
			RiskCount: countRisk(rows, riskDealIDs), Weight: stageWeights[stage], Width: funnelWidth(len(rows)),
		})
	}
	funnel = append(funnel, dto.ReportExecutiveFunnelRow{
		Stage: "本月成交", Count: len(wonDeals), Amounts: reportMoneyRowsFrom(wonDeals, func(d model.Deal) float64 { return d.Amount }),
		RiskCount: 0, Weight: 1, Width: funnelWidth(len(wonDeals)),
	})

	// 市场分布：按 reportRegion 归并（对齐 Node 关键词表，country 空时归「其他」）。
	regionByDeal := make(map[string]string, len(activeDeals))
	market := make([]dto.ReportExecutiveMarketRow, 0)
	marketIdx := map[string]int{}
	for i := range activeDeals {
		region := "其他"
		if c := customerByID[activeDeals[i].CustomerID]; c != nil && c.Country != "" {
			region = reportRegion(c.Country)
		}
		regionByDeal[activeDeals[i].ID] = region
		idx, ok := marketIdx[region]
		if !ok {
			idx = len(market)
			marketIdx[region] = idx
			market = append(market, dto.ReportExecutiveMarketRow{Region: region})
		}
		market[idx].Count++
	}
	for i := range market {
		rows := make([]model.Deal, 0)
		for j := range activeDeals {
			if regionByDeal[activeDeals[j].ID] == market[i].Region {
				rows = append(rows, activeDeals[j])
			}
		}
		market[i].Amounts = reportMoneyRowsFrom(rows, func(d model.Deal) float64 { return d.Amount })
		market[i].RiskCount = countRisk(rows, riskDealIDs)
		if len(activeDeals) > 0 {
			market[i].Share = int(math.Round(float64(market[i].Count) / float64(len(activeDeals)) * 100))
		}
	}
	sort.SliceStable(market, func(i, j int) bool {
		if market[i].Count != market[j].Count {
			return market[i].Count > market[j].Count
		}
		return market[i].Region < market[j].Region
	})

	forecastByStage := make([]dto.ReportExecutiveForecastRow, 0, len(stageOrder))
	for _, stage := range stageOrder {
		rows := stageRows[stage]
		forecastByStage = append(forecastByStage, dto.ReportExecutiveForecastRow{
			Stage: stage, Count: len(rows), Weight: stageWeights[stage],
			WeightedAmounts: reportMoneyRowsFrom(rows, func(d model.Deal) float64 { return d.Amount * stageWeights[stage] }),
		})
	}

	// ── 成员效率 ──────────────────────────────────────────────────────────
	visibleOwnerIDs := make([]string, 0)
	for i := range scopedCustomers {
		visibleOwnerIDs = appendUniqueOwner(visibleOwnerIDs, scopedCustomers[i].OwnerID)
	}
	for i := range scopedDeals {
		visibleOwnerIDs = appendUniqueOwner(visibleOwnerIDs, scopedDeals[i].OwnerID)
	}
	performance := make([]dto.ReportExecutivePerformanceRow, 0, len(visibleOwnerIDs))
	var activities []model.CustomerActivity
	for _, ownerID := range visibleOwnerIDs {
		ownerCustomers := make([]model.Customer, 0)
		for i := range scopedCustomers {
			if scopedCustomers[i].OwnerID == ownerID {
				ownerCustomers = append(ownerCustomers, scopedCustomers[i])
			}
		}
		ownerCustomerIDs := make([]string, 0, len(ownerCustomers))
		for i := range ownerCustomers {
			ownerCustomerIDs = append(ownerCustomerIDs, ownerCustomers[i].ID)
		}
		// Node 用 activity.createdAt.slice(0,10)（服务器本地）与字符串区间比较。
		if len(ownerCustomerIDs) > 0 {
			acts, err := s.customers.ActivitiesByCustomer(ctx, ownerCustomerIDs)
			if err != nil {
				return dto.ReportExecutiveResponse{}, fmt.Errorf("读取客户动态: %w", err)
			}
			activities = acts
		}
		followUps := 0
		for i := range activities {
			day := activities[i].CreatedAt.In(shanghai).Format("2006-01-02")
			if day >= periodStart && day <= today {
				followUps++
			}
		}
		ownerActive := make([]model.Deal, 0)
		for i := range activeDeals {
			if activeDeals[i].OwnerID == ownerID {
				ownerActive = append(ownerActive, activeDeals[i])
			}
		}
		riskCount := 0
		for i := range ownerActive {
			for _, id := range riskDealIDs {
				if ownerActive[i].ID == id {
					riskCount++
					break
				}
			}
		}
		riskLabel := fmt.Sprintf("%d 个风险商机", riskCount)
		if riskCount == 0 {
			riskLabel = "当前健康"
		}
		ownerName := ownerID
		if name, ok := nameByID[ownerID]; ok && name != "" {
			ownerName = name
		}
		performance = append(performance, dto.ReportExecutivePerformanceRow{
			OwnerID:         ownerID,
			Owner:           ownerName,
			CustomerCount:   len(ownerCustomers),
			FollowUpCount:   followUps,
			ActiveDealCount: len(ownerActive),
			ForecastAmounts: reportMoneyRowsFrom(ownerActive, func(d model.Deal) float64 {
				return d.Amount * stageWeights[d.Stage]
			}),
			RiskCount: riskCount,
			RiskLabel: riskLabel,
		})
	}
	sort.SliceStable(performance, func(i, j int) bool {
		if performance[i].ActiveDealCount != performance[j].ActiveDealCount {
			return performance[i].ActiveDealCount > performance[j].ActiveDealCount
		}
		return performance[i].FollowUpCount > performance[j].FollowUpCount
	})

	// ── 顶层汇总 ──────────────────────────────────────────────────────────
	winRate := (*int)(nil)
	closedCount := len(periodClosed)
	if closedCount > 0 {
		rate := int(math.Round(float64(len(wonDeals)) / float64(closedCount) * 100))
		winRate = &rate
	}
	weightedForecast := reportMoneyRowsFrom(activeDeals, func(d model.Deal) float64 {
		return d.Amount * stageWeights[d.Stage]
	})
	expectedRows := reportMoneyRowsFrom(expectedThisMonth, func(d model.Deal) float64 { return d.Amount })
	wonRows := reportMoneyRowsFrom(wonDeals, func(d model.Deal) float64 { return d.Amount })

	currencies := execCurrencySet(activeDeals)
	basisLabel := "多币种原币分列，不跨币种合计"
	if len(currencies) <= 1 {
		first := "无金额"
		if len(currencies) == 1 {
			first = currencies[0]
		}
		basisLabel = first + " 原币口径"
	}
	dataStatus := "数据不足"
	if len(activeDeals) > 0 || len(periodClosed) > 0 {
		dataStatus = "实时数据"
	}
	// headline（Node 逐字）。
	headline := fmt.Sprintf("当前有 %d 个活跃商机，本月尚无商机进入明确预计成交窗口。", len(activeDeals))
	if len(expectedThisMonth) > 0 {
		headline = fmt.Sprintf("本月共有 %d 个商机进入预计成交窗口，当前识别 %d 个风险商机。",
			len(expectedThisMonth), len(riskRows))
	}

	// busiestStage / topMarket（Node conclusions 与 actions 需要）。
	var busiestStage *dto.ReportExecutiveFunnelRow
	for i := range funnel[:len(funnel)-1] {
		row := funnel[i]
		if busiestStage == nil || row.Count > busiestStage.Count {
			busiestStage = &row
		}
	}
	lostCount := closedCount - len(wonDeals)

	conclusions := make([]dto.ReportExecutiveConclusion, 0, 4)
	if len(expectedThisMonth) > 0 {
		conclusions = append(conclusions, dto.ReportExecutiveConclusion{
			Title:  fmt.Sprintf("本月有 %d 个商机预计成交", len(expectedThisMonth)),
			Detail: "预测基于商机预计成交日期，并按原币分别展示。",
		})
	} else {
		conclusions = append(conclusions, dto.ReportExecutiveConclusion{
			Title:  "本月暂无明确预计成交商机",
			Detail: "建议补齐商机预计成交日期，避免预测遗漏。",
		})
	}
	if len(riskRows) > 0 {
		details := make([]string, 0, 2)
		for i := 0; i < len(riskRows) && i < 2; i++ {
			details = append(details, riskRows[i].Customer+"："+strings.Join(riskRows[i].RiskReasons, "、"))
		}
		conclusions = append(conclusions, dto.ReportExecutiveConclusion{
			Title:  fmt.Sprintf("%d 个风险商机需要处理", len(riskRows)),
			Detail: strings.Join(details, "；"),
		})
	} else {
		conclusions = append(conclusions, dto.ReportExecutiveConclusion{
			Title:  "当前未识别到风险商机",
			Detail: "风险规则包含逾期、低健康度、预计成交日已过和动作缺失。",
		})
	}
	if busiestStage != nil && busiestStage.Count > 0 {
		conclusions = append(conclusions, dto.ReportExecutiveConclusion{
			Title:  busiestStage.Stage + "阶段商机最多",
			Detail: fmt.Sprintf("%d 个商机处于该阶段，建议优先检查停留时间和下一动作。", busiestStage.Count),
		})
	} else {
		conclusions = append(conclusions, dto.ReportExecutiveConclusion{
			Title:  "当前漏斗暂无活跃商机",
			Detail: "新增或同步商机后，系统将自动生成漏斗快照。",
		})
	}
	if winRate == nil {
		conclusions = append(conclusions, dto.ReportExecutiveConclusion{
			Title:  "本月暂无可计算的赢单率",
			Detail: "赢单率仅按本月已关闭的成交与丢单商机计算。",
		})
	} else {
		conclusions = append(conclusions, dto.ReportExecutiveConclusion{
			Title:  fmt.Sprintf("本月商机赢单率 %d%%", *winRate),
			Detail: fmt.Sprintf("%d 个成交，%d 个丢单，分母为本月已关闭商机。", len(wonDeals), lostCount),
		})
	}

	actions := make([]dto.ReportExecutiveAction, 0, 3)
	if len(riskRows) > 0 {
		for i := 0; i < len(riskRows) && i < 3; i++ {
			r := riskRows[i]
			actions = append(actions, dto.ReportExecutiveAction{
				DealID:     r.ID,
				CustomerID: r.CustomerID,
				Title:      r.Customer + " · " + r.Stage,
				Detail:     strings.Join(r.RiskReasons, "、") + "；下一动作：" + fallback(r.NextAction, "待补充"),
			})
		}
	} else {
		for i := 0; i < len(expectedThisMonth) && i < 3; i++ {
			d := expectedThisMonth[i]
			company := ""
			if c := customerByID[d.CustomerID]; c != nil {
				company = c.Company
			}
			if company == "" {
				company = d.Title
			}
			actions = append(actions, dto.ReportExecutiveAction{
				DealID:     d.ID,
				CustomerID: d.CustomerID,
				Title:      company + " · " + d.Stage,
				Detail:     "预计 " + d.ExpectedCloseAt + " 成交；下一动作：" + fallback(d.NextAction, "待补充"),
			})
		}
	}

	resp := dto.ReportExecutiveResponse{
		Title: "外贸销售实时经营快照",
		Scope: dto.ReportExecutiveScope{Key: "self", Label: "本人业务"},
		Period: dto.ReportExecutivePeriod{
			Label:       fmt.Sprintf("%d 年 %d 月（截至 %s）", now.Year(), int(now.Month()), today),
			Start:       periodStart,
			End:         today,
			ForecastEnd: periodEnd,
			AsOf:        now.UTC().Format("2006-01-02T15:04:05.000Z07:00"),
			Timezone:    "服务器本地时区",
		},
		AmountBasis: dto.ReportExecutiveAmountBasis{
			Label:               basisLabel,
			Currencies:          currencies,
			ExchangeRateApplied: false,
		},
		DataStatus: dataStatus,
		Headline:   headline,
		Note:       "活跃漏斗为当前快照；本月成交、丢单和跟进按自然月统计；预计成交按预计成交日期判断。",
		ReportNote: owner.ReportNote,
		Metrics: dto.ReportExecutiveMetrics{
			ActiveDealCount:   len(activeDeals),
			ActivePipeline:    reportMoneyRowsFrom(activeDeals, func(d model.Deal) float64 { return d.Amount }),
			WeightedForecast:  weightedForecast,
			ExpectedThisMonth: expectedRows,
			WonThisMonth:      wonRows,
			RiskAmounts: reportMoneyRowsFrom(activeDeals, func(d model.Deal) float64 {
				for _, id := range riskDealIDs {
					if d.ID == id {
						return d.Amount
					}
				}
				return 0
			}),
			RiskDealCount: len(riskRows),
			WinRate:       winRate,
			ClosedCount:   closedCount,
		},
		Conclusions:      conclusions,
		Funnel:           funnel,
		Market:           market,
		ForecastByStage:  forecastByStage,
		PerformanceTitle: "个人经营效率",
		Performance:      performance,
		RiskRows:         riskRows,
		Actions:          actions,
		Definitions: []string{
			"活跃管道：未成交、未丢单且未归档的当前商机。",
			"阶段加权预测：询盘 5%、已联系 10%、已报价 30%、样品 50%、谈判 70%。",
			"本月赢单率：本月成交数 ÷ 本月已关闭商机数。",
			"风险商机：跟进逾期、客户健康度低于 60、预计成交日已过或下一动作信息缺失。",
			"金额未应用汇率，所有金额按原币分别展示。",
		},
	}
	return resp, nil
}

// dealClosedDateKey 取 (closedAt || stageChangedAt || ”) 的 YYYY-MM-DD 前 10 位。
func dealClosedDateKey(deal model.Deal) string {
	if deal.ClosedAt != nil {
		return deal.ClosedAt.In(shanghai).Format("2006-01-02")
	}
	if deal.StageChangedAt != nil {
		return deal.StageChangedAt.In(shanghai).Format("2006-01-02")
	}
	return ""
}

// ---- PATCH /api/reports/executive/note ----

func (s *reportService) SaveExecutiveNote(ctx context.Context, actor *ctxs.Principal, note string) (dto.ReportExecutiveNoteResponse, error) {
	if actor == nil || actor.UserID == "" {
		return dto.ReportExecutiveNoteResponse{}, errs.ErrUnauthorized
	}
	trimmed := strings.TrimSpace(note)
	if len([]rune(trimmed)) > 1000 {
		return dto.ReportExecutiveNoteResponse{}, errs.BadRequest("备注最长 1000 字")
	}
	if err := s.users.UpdateReportNote(ctx, actor.UserID, trimmed); err != nil {
		return dto.ReportExecutiveNoteResponse{}, fmt.Errorf("保存经营备注: %w", err)
	}
	return dto.ReportExecutiveNoteResponse{Note: trimmed}, nil
}

// ---- 小工具 ----

// reportMoneyRowsFrom 是 reportMoneyRows 的带 amountFor 版本（executive 加权需要）。
func reportMoneyRowsFrom(deals []model.Deal, amountFor func(model.Deal) float64) []dto.ReportMoneyRow {
	if len(deals) == 0 {
		return []dto.ReportMoneyRow{}
	}
	totals := map[string]float64{}
	order := make([]string, 0, len(deals))
	for i := range deals {
		currency := deals[i].Currency
		if currency == "" {
			currency = "未设置"
		}
		if _, ok := totals[currency]; !ok {
			order = append(order, currency)
		}
		totals[currency] += roundMoneyValue(amountFor(deals[i]))
	}
	rows := make([]dto.ReportMoneyRow, 0, len(order))
	for _, currency := range order {
		rows = append(rows, dto.ReportMoneyRow{Currency: currency, Amount: roundMoneyValue(totals[currency])})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Amount != rows[j].Amount {
			return rows[i].Amount > rows[j].Amount
		}
		return rows[i].Currency < rows[j].Currency
	})
	return rows
}

// mergeMoneyRows 把加权各行合并进累计行（币种对齐求和，结果保持排序）。
func mergeMoneyRows(base, add []dto.ReportMoneyRow) []dto.ReportMoneyRow {
	merged := append([]dto.ReportMoneyRow(nil), base...)
	idx := map[string]int{}
	for i := range merged {
		idx[merged[i].Currency] = i
	}
	for _, row := range add {
		if i, ok := idx[row.Currency]; ok {
			merged[i].Amount = roundMoneyValue(merged[i].Amount + row.Amount)
			continue
		}
		idx[row.Currency] = len(merged)
		merged = append(merged, row)
	}
	sort.SliceStable(merged, func(i, j int) bool {
		if merged[i].Amount != merged[j].Amount {
			return merged[i].Amount > merged[j].Amount
		}
		return merged[i].Currency < merged[j].Currency
	})
	return merged
}

func countRisk(deals []model.Deal, riskDealIDs []string) int {
	count := 0
	for i := range deals {
		for _, id := range riskDealIDs {
			if deals[i].ID == id {
				count++
				break
			}
		}
	}
	return count
}

// execCurrencySet 对齐 Node currencySet：currency 空时按「未设置」计入，排序输出。
func execCurrencySet(deals []model.Deal) []string {
	set := map[string]bool{}
	currencies := make([]string, 0, 4)
	for i := range deals {
		currency := deals[i].Currency
		if currency == "" {
			currency = "未设置"
		}
		if !set[currency] {
			set[currency] = true
			currencies = append(currencies, currency)
		}
	}
	sort.Strings(currencies)
	return currencies
}

// reportRegion 归并市场区域（对齐 Node reportRegion 的关键词表，小写包含匹配）。
func reportRegion(country string) string {
	value := strings.ToLower(country)
	contains := func(keys ...string) bool {
		for _, key := range keys {
			if strings.Contains(value, key) {
				return true
			}
		}
		return false
	}
	if contains("瑞典", "德国", "法国", "英国", "意大利", "西班牙", "荷兰", "波兰", "欧洲",
		"sweden", "germany", "france", "united kingdom", "italy", "spain", "netherlands", "poland") {
		return "欧洲"
	}
	if contains("美国", "加拿大", "墨西哥", "usa", "united states", "canada", "mexico") {
		return "北美"
	}
	if contains("阿联酋", "沙特", "卡塔尔", "科威特", "以色列", "土耳其", "中东",
		"uae", "saudi", "qatar", "kuwait", "israel", "turkey") {
		return "中东"
	}
	if contains("中国", "日本", "韩国", "新加坡", "印度", "泰国", "越南", "马来西亚", "亚洲",
		"china", "japan", "korea", "singapore", "india", "thailand", "vietnam", "malaysia") {
		return "亚洲"
	}
	return "其他"
}

func appendUniqueOwner(ids []string, ownerID string) []string {
	for _, id := range ids {
		if id == ownerID {
			return ids
		}
	}
	return append(ids, ownerID)
}

func fallback(value, fallbackValue string) string {
	if strings.TrimSpace(value) == "" {
		return fallbackValue
	}
	return value
}
