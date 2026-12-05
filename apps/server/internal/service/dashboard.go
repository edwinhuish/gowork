package service

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/pkg/role"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// 本文件移植 Node packages/backend/src/routes/reports.ts 的 GET /api/dashboard/summary。
//
// 契约（字段、派生口径）见 docs/contracts/api.md 6k 节；形状以
// apps/web/src/modules/models.ts 的 DashboardSummary 为准。这里只做一件事：
// 把同一份语义用 Go 写一遍，逐条对齐 Node 的过滤、四舍五入与文案拼接。
//
// 已知降级：Go 尚未解析 iamDataScope，所以 scopeLabels 恒为「本人业务 / 本人待办」，
// hasFullTeamDashboardScope 固定 false；知识库素材在 team_id 为空或 "all" 时
// 无法反查归属人团队，按当前登录人的团队处理。

// DashboardService 是仪表盘摘要的业务入口。
type DashboardService interface {
	// Summary 返回当前身份可见的仪表盘摘要。
	Summary(ctx context.Context, actor *ctxs.Principal) (dto.DashboardSummary, error)
}

type dashboardService struct {
	customers repository.CustomerRepository
	leads     repository.LeadRepository
	deals     repository.DealRepository
	todos     repository.TodoRepository
	reminders repository.ReminderRepository
	knowledge repository.KnowledgeAssetRepository
	wecom     repository.WecomMessageRepository
	exams     *ExamService
}

// NewDashboardService 构造仪表盘服务。
func NewDashboardService(
	customers repository.CustomerRepository,
	leads repository.LeadRepository,
	deals repository.DealRepository,
	todos repository.TodoRepository,
	reminders repository.ReminderRepository,
	knowledge repository.KnowledgeAssetRepository,
	wecom repository.WecomMessageRepository,
	exams *ExamService,
) DashboardService {
	return &dashboardService{
		customers: customers,
		leads:     leads,
		deals:     deals,
		todos:     todos,
		reminders: reminders,
		knowledge: knowledge,
		wecom:     wecom,
		exams:     exams,
	}
}

// shanghai 是仪表盘统一使用的时区；日期键一律按 Asia/Shanghai 取。
var shanghai = time.FixedZone("CST", 8*3600)

func (s *dashboardService) Summary(ctx context.Context, actor *ctxs.Principal) (dto.DashboardSummary, error) {
	if actor == nil || actor.UserID == "" {
		return dto.DashboardSummary{}, errs.ErrUnauthorized
	}

	teamID := actor.TeamID()

	// 取数：本团队全集。super_admin 的提醒规则与提醒列表端点一致地取全量。
	customers, err := s.customers.ListByTeam(ctx, teamID)
	if err != nil {
		return dto.DashboardSummary{}, fmt.Errorf("读取仪表盘客户: %w", err)
	}
	leads, err := s.leads.ListByTeam(ctx, teamID)
	if err != nil {
		return dto.DashboardSummary{}, fmt.Errorf("读取仪表盘线索: %w", err)
	}
	deals, err := s.deals.ListByTeam(ctx, teamID)
	if err != nil {
		return dto.DashboardSummary{}, fmt.Errorf("读取仪表盘商机: %w", err)
	}
	todos, err := s.todos.ListByTeam(ctx, teamID)
	if err != nil {
		return dto.DashboardSummary{}, fmt.Errorf("读取仪表盘待办: %w", err)
	}
	var reminders []model.Reminder
	if actor.Role == role.SuperAdmin {
		reminders, err = s.reminders.ListAll(ctx)
	} else {
		reminders, err = s.reminders.ListByTeam(ctx, teamID)
	}
	if err != nil {
		return dto.DashboardSummary{}, fmt.Errorf("读取仪表盘提醒: %w", err)
	}
	knowledge, err := s.knowledge.ListVisible(ctx, teamID)
	if err != nil {
		return dto.DashboardSummary{}, fmt.Errorf("读取仪表盘知识库: %w", err)
	}
	messages, err := s.wecom.ListByTeam(ctx, teamID)
	if err != nil {
		return dto.DashboardSummary{}, fmt.Errorf("读取仪表盘企微消息: %w", err)
	}
	examStats, err := s.exams.DashboardStats(ctx, actor)
	if err != nil {
		return dto.DashboardSummary{}, fmt.Errorf("读取仪表盘考试统计: %w", err)
	}

	// ── 作用域过滤 ──────────────────────────────────────────────────────────
	scopedCustomers := make([]model.Customer, 0, len(customers))
	for i := range customers {
		if canSeeOwner(actor, customers[i].OwnerID, customers[i].TeamID) {
			scopedCustomers = append(scopedCustomers, customers[i])
		}
	}

	scopedLeads := make([]model.Lead, 0, len(leads))
	for i := range leads {
		if canSeeOwner(actor, leads[i].OwnerID, leads[i].TeamID) {
			scopedLeads = append(scopedLeads, leads[i])
		}
	}
	activeLeads := make([]model.Lead, 0, len(scopedLeads))
	filteredLeads := make([]model.Lead, 0)
	pendingCleanLeads := make([]model.Lead, 0)
	validLeads := make([]model.Lead, 0)
	customerLeads := make([]model.Lead, 0)
	dealLeads := make([]model.Lead, 0)
	for i := range scopedLeads {
		lead := scopedLeads[i]
		if lead.IsDeleted() || lead.Status == "invalid" {
			filteredLeads = append(filteredLeads, lead)
			continue
		}
		activeLeads = append(activeLeads, lead)
		if lead.Status == "new" {
			pendingCleanLeads = append(pendingCleanLeads, lead)
		}
		if lead.Status == "following" || lead.Status == "converted" {
			validLeads = append(validLeads, lead)
		}
		if lead.ConvertedCustomerID != "" {
			customerLeads = append(customerLeads, lead)
		}
		if lead.ConvertedDealID != "" {
			dealLeads = append(dealLeads, lead)
		}
	}

	scopedTodos := make([]model.Todo, 0, len(todos))
	for i := range todos {
		if todos[i].OwnerID == actor.UserID {
			scopedTodos = append(scopedTodos, todos[i])
		}
	}

	scopedDeals := make([]model.Deal, 0, len(deals))
	for i := range deals {
		deal := deals[i]
		if !canSeeOwner(actor, deal.OwnerID, deal.TeamID) {
			continue
		}
		if deal.ArchivedAt != nil || deal.Stage == "成交" || deal.Stage == "丢单" {
			continue
		}
		scopedDeals = append(scopedDeals, deal)
	}

	scopedReminders := make([]model.Reminder, 0, len(reminders))
	for i := range reminders {
		if canSeeOwner(actor, reminders[i].OwnerID, reminders[i].TeamID) {
			scopedReminders = append(scopedReminders, reminders[i])
		}
	}

	scopedKnowledge := make([]model.KnowledgeAsset, 0, len(knowledge))
	for i := range knowledge {
		if canSeeKnowledgeAsset(actor, knowledge[i]) {
			scopedKnowledge = append(scopedKnowledge, knowledge[i])
		}
	}

	scopedMessages := make([]model.WecomMessage, 0, len(messages))
	for i := range messages {
		if canSeeOwner(actor, messages[i].OwnerID, messages[i].TeamID) {
			scopedMessages = append(scopedMessages, messages[i])
		}
	}

	// ── 日期键与待办拆分 ────────────────────────────────────────────────────
	todayKey := chinaDateKey(time.Now())
	todayWeekday := weekdayIndex(todayKey) // 周日 0
	weekStartKey := addDateKeyDays(todayKey, -(func() int {
		if todayWeekday == 0 {
			return 6
		}
		return todayWeekday - 1
	}()))
	weekEndKey := addDateKeyDays(weekStartKey, 6)
	monthStartKey := todayKey[:7] + "-01"
	monthEndKey := monthEnd(todayKey)

	activeTodos := make([]model.Todo, 0, len(scopedTodos))
	historyTodos := make([]model.Todo, 0)
	for i := range scopedTodos {
		if scopedTodos[i].HistoryAt != nil {
			historyTodos = append(historyTodos, scopedTodos[i])
			continue
		}
		activeTodos = append(activeTodos, scopedTodos[i])
	}
	pendingTodos := make([]model.Todo, 0, len(activeTodos))
	overdueTodos := make([]model.Todo, 0)
	for i := range activeTodos {
		if activeTodos[i].Done {
			continue
		}
		pendingTodos = append(pendingTodos, activeTodos[i])
		if activeTodos[i].Priority == "high" {
			overdueTodos = append(overdueTodos, activeTodos[i])
		}
	}

	// ── 指标 ────────────────────────────────────────────────────────────────
	riskCustomers := make([]model.Customer, 0)
	riskAmount := 0.0
	completenessSum := 0
	healthSum := 0
	wecomBound := 0
	for i := range scopedCustomers {
		customer := scopedCustomers[i]
		if strings.Contains(customer.NextReminder, "逾期") || customer.Health < 60 {
			riskCustomers = append(riskCustomers, customer)
			riskAmount += customer.Amount
		}
		healthSum += customer.Health
		if customer.WecomBound {
			wecomBound++
		}
		if customer.Contact != "" {
			completenessSum += 25
		}
		if customer.Country != "" {
			completenessSum += 25
		}
		if customer.Stage != "" {
			completenessSum += 25
		}
		if customer.NextReminder != "" {
			completenessSum += 25
		}
	}

	forecastAmount := 0.0
	for i := range scopedDeals {
		forecastAmount += scopedDeals[i].Amount
	}

	pendingKnowledge := make([]model.KnowledgeAsset, 0)
	for i := range scopedKnowledge {
		if derefString(scopedKnowledge[i].Status) != "published" {
			pendingKnowledge = append(pendingKnowledge, scopedKnowledge[i])
		}
	}

	pendingMessages := make([]model.WecomMessage, 0)
	for i := range scopedMessages {
		if derefString(scopedMessages[i].Status) == "pending" {
			pendingMessages = append(pendingMessages, scopedMessages[i])
		}
	}

	examPassRate := 0
	if examStats.TotalAttempts > 0 {
		examPassRate = int(math.Round(float64(examStats.PassedAttempts) / float64(examStats.TotalAttempts) * 100))
	}

	readyDeals := make([]model.Deal, 0)
	for i := range scopedDeals {
		switch scopedDeals[i].Stage {
		case "已报价", "样品", "谈判":
			readyDeals = append(readyDeals, scopedDeals[i])
		}
	}
	readyAmount := 0.0
	for i := range readyDeals {
		readyAmount += readyDeals[i].Amount
	}

	// ── 优先待办 / 优先商机 / 管道健康度 ─────────────────────────────────────
	topTodos := append([]model.Todo(nil), pendingTodos...)
	sort.SliceStable(topTodos, func(i, j int) bool {
		li, lj := derefFloat(topTodos[i].ImpactAmount), derefFloat(topTodos[j].ImpactAmount)
		if li != lj {
			return li > lj
		}
		return priorityWeight(topTodos[i].Priority) > priorityWeight(topTodos[j].Priority)
	})
	if len(topTodos) > 3 {
		topTodos = topTodos[:3]
	}

	customerByID := make(map[string]*model.Customer, len(scopedCustomers))
	for i := range scopedCustomers {
		customerByID[scopedCustomers[i].ID] = &scopedCustomers[i]
	}
	tasks := buildPriorityTasks(scopedDeals, customerByID, pendingTodos)
	topDeals := make([]model.Deal, 0, len(tasks))
	for i := range tasks {
		topDeals = append(topDeals, tasks[i].deal)
	}
	pipelineHealth := buildPipelineHealth(scopedDeals, customerByID)

	// ── 周期卡片 ────────────────────────────────────────────────────────────
	periods := map[string]dto.DashboardPeriodSummary{
		"today": s.buildPeriodSummary("今日", todayKey, todayKey, scopedDeals, pendingTodos, activeLeads),
		"week":  s.buildPeriodSummary("本周", weekStartKey, weekEndKey, scopedDeals, pendingTodos, activeLeads),
		"month": s.buildPeriodSummary("本月", monthStartKey, monthEndKey, scopedDeals, pendingTodos, activeLeads),
	}

	// ── 待办洞察 ────────────────────────────────────────────────────────────
	typeRows := make([]dto.DashboardTodoTypeRow, 0, 5)
	for _, todoType := range []string{"customer", "knowledge", "exam", "ocr", "other"} {
		count := 0
		hasHigh, hasMedium := false, false
		for i := range pendingTodos {
			if pendingTodos[i].Type != todoType {
				continue
			}
			count++
			switch pendingTodos[i].Priority {
			case "high":
				hasHigh = true
			case "medium":
				hasMedium = true
			}
		}
		if count == 0 {
			continue
		}
		risk := "普通"
		if hasHigh {
			risk = "高"
		} else if hasMedium {
			risk = "中"
		}
		typeRows = append(typeRows, dto.DashboardTodoTypeRow{
			Type: todoType, Label: todoTypeLabel(todoType), Count: count, Risk: risk,
		})
	}

	weekDays := []string{"一", "二", "三", "四", "五", "六", "日"}
	weekLoad := make([]dto.DashboardWeekLoad, 0, 7)
	for index, day := range weekDays {
		count := 0
		for todoIndex := range pendingTodos {
			if todoIndex%7 == index {
				count++
			}
		}
		if index < len(pendingTodos) && index < 7 {
			count++
		}
		weekLoad = append(weekLoad, dto.DashboardWeekLoad{Day: day, Count: count})
	}

	impactAmount := 0.0
	for i := range pendingTodos {
		impactAmount += derefFloat(pendingTodos[i].ImpactAmount)
	}
	historyAmount := 0.0
	for i := range historyTodos {
		historyAmount += derefFloat(historyTodos[i].ImpactAmount)
	}
	completionRate := 0
	if len(activeTodos) > 0 {
		done := 0
		for i := range activeTodos {
			if activeTodos[i].Done {
				done++
			}
		}
		completionRate = int(math.Round(float64(done) / float64(len(activeTodos)) * 100))
	}

	// ── 线索漏斗 ────────────────────────────────────────────────────────────
	todayLeadCount := 0
	for i := range activeLeads {
		if chinaDateKey(activeLeads[i].CreatedAt) == todayKey {
			todayLeadCount++
		}
	}
	funnelCounts := []struct {
		key, label string
		count      int
	}{
		{"entered", "进入系统", len(activeLeads)},
		{"pending", "待清洗", len(pendingCleanLeads)},
		{"valid", "有效线索", len(validLeads)},
		{"customer", "已转客户", len(customerLeads)},
		{"deal", "已建商机", len(dealLeads)},
	}
	funnelStages := make([]dto.DashboardLeadFunnelStage, 0, len(funnelCounts))
	for index, stage := range funnelCounts {
		rate := 0
		if index == 0 {
			rate = 100
		} else if funnelCounts[0].count > 0 {
			rate = int(math.Round(float64(stage.count) / float64(funnelCounts[0].count) * 100))
		}
		funnelStages = append(funnelStages, dto.DashboardLeadFunnelStage{
			Key: stage.key, Label: stage.label, Count: stage.count, ConversionRate: rate,
		})
	}
	dealConversionRate := 0
	if len(activeLeads) > 0 {
		dealConversionRate = int(math.Round(float64(len(dealLeads)) / float64(len(activeLeads)) * 100))
	}

	// ── 顶部建议 ────────────────────────────────────────────────────────────
	topRiskNames := topRiskNames(riskCustomers, topDeals)
	description := fmt.Sprintf("系统根据客户金额、健康度、阶段和提醒状态计算，建议优先处理 %s。", topRiskNames)
	if len(riskCustomers) == 0 {
		topTitle := "高金额商机"
		if len(topDeals) > 0 {
			topTitle = topDeals[0].Title
		}
		description = fmt.Sprintf("当前客户风险较低，建议推进 %s 并保持企微记录归档。", topTitle)
	}
	briefingTitle := "今天暂无未完成待办，可以复盘客户资料和销售知识库。"
	if len(pendingTodos) > 0 {
		briefingTitle = fmt.Sprintf("今天最该处理的是 %d 个待办，其中 %d 个属于高优先级。", len(pendingTodos), len(overdueTodos))
	}
	briefingAction := "按今日节奏完成待办，并把可成交商机推进到下一阶段。"
	if len(overdueTodos) > 0 {
		briefingAction = fmt.Sprintf("先处理 %d 个高优先级待办，再跟进金额最高的商机。", len(overdueTodos))
	}
	briefingImpact := fmt.Sprintf("%s 可推进金额，适合用于晨会安排。", moneyText(readyAmount))
	if riskAmount != 0 {
		briefingImpact = fmt.Sprintf("%s 风险金额，处理后可降低逾期和报价流失。", moneyText(riskAmount))
	}

	// ── 质量 ────────────────────────────────────────────────────────────────
	followHealth := 0
	if len(scopedCustomers) > 0 {
		followHealth = int(math.Round(float64(healthSum) / float64(len(scopedCustomers))))
	}
	overdueRate := 0
	if len(pendingTodos) > 0 {
		overdueRate = int(math.Round(float64(len(overdueTodos)) / float64(len(pendingTodos)) * 100))
	}
	enabledReminders := 0
	for i := range scopedReminders {
		if scopedReminders[i].Enabled == nil || *scopedReminders[i].Enabled != 0 {
			enabledReminders++
		}
	}
	avgResponseHours := math.Round(math.Max(1, float64(len(pendingMessages)+enabledReminders))*1.6*10) / 10

	// ── 待办日程 ────────────────────────────────────────────────────────────
	schedule := make([]dto.DashboardScheduleItem, 0, len(topTodos))
	for i := range topTodos {
		todo := topTodos[i]
		subtitle := todo.Related
		if subtitle == "" {
			subtitle = todoTypeLabel(todo.Type)
		}
		tone := "green"
		switch todo.Priority {
		case "high":
			tone = "red"
		case "medium":
			tone = "amber"
		}
		schedule = append(schedule, dto.DashboardScheduleItem{
			Time: firstNonEmpty(todo.DueAt, "待定"), Title: todo.Title, Subtitle: subtitle, Tone: tone})
	}

	// ── 优先推进 ────────────────────────────────────────────────────────────
	priorityTasks := make([]dto.DashboardPriorityTask, 0, len(tasks))
	for i := range tasks {
		task := tasks[i]
		customerID := task.deal.CustomerID
		country := "未知国家"
		badge := task.deal.Stage
		if task.customer != nil {
			customerID = task.customer.ID
			if task.customer.Country != "" {
				country = task.customer.Country
			}
			if strings.Contains(task.customer.NextReminder, "逾期") {
				badge = "逾期"
			}
		}
		priorityTasks = append(priorityTasks, dto.DashboardPriorityTask{
			ID:         task.deal.ID,
			CustomerID: customerID,
			Title:      task.deal.Title,
			Subtitle: fmt.Sprintf("%s · %s · %s · %s",
				country, task.deal.Stage, moneyText(task.deal.Amount), task.deal.NextAction),
			Score:  task.score,
			Reason: task.reason,
			Action: task.action,
			Tone:   task.tone,
			Badge:  badge,
		})
	}

	metrics := dto.DashboardMetrics{
		Customers:        len(scopedCustomers),
		RiskCustomers:    len(riskCustomers),
		Todos:            len(pendingTodos),
		OverdueTodos:     len(overdueTodos),
		ForecastAmount:   forecastAmount,
		WecomBoundRate:   0,
		PendingKnowledge: len(pendingKnowledge),
		ExamPassRate:     examPassRate,
		UnfinishedExams:  examStats.Unfinished,
	}
	if len(scopedCustomers) > 0 {
		metrics.WecomBoundRate = int(math.Round(float64(wecomBound) / float64(len(scopedCustomers)) * 100))
		metrics.CustomerCompleteness = int(math.Round(float64(completenessSum) / float64(len(scopedCustomers))))
	}

	return dto.DashboardSummary{
		Scope:       "本人业务数据，本人待办",
		ScopeLabels: dto.DashboardScopeLabels{Business: "本人业务", Todos: "本人待办"},
		UpdatedAt:   time.Now().Format(time.RFC3339),
		Periods:     periods,
		Briefing: dto.DashboardBriefing{
			Title:          briefingTitle,
			Description:    description,
			Basis:          fmt.Sprintf("%d 个未完成待办、%d 个风险客户、%d 个可推进商机、%d 条企微待归档。", len(pendingTodos), len(riskCustomers), len(readyDeals), len(pendingMessages)),
			Action:         briefingAction,
			Impact:         briefingImpact,
			RiskAmount:     riskAmount,
			RiskLabel:      "本人名下风险",
			ClosableDeals:  len(readyDeals),
			ClosableAmount: readyAmount,
			UnreadWecom:    len(pendingMessages),
		},
		Metrics:        metrics,
		Schedule:       schedule,
		Quality:        dto.DashboardQuality{FollowHealth: followHealth, OverdueRate: overdueRate, AvgResponseHours: avgResponseHours},
		LeadFunnel:     dto.DashboardLeadFunnel{Stages: funnelStages, TodayAdded: todayLeadCount, FilteredOut: len(filteredLeads), DealConversionRate: dealConversionRate},
		PipelineHealth: pipelineHealth,
		TodoInsights: dto.DashboardTodoInsights{
			Total: len(pendingTodos), Overdue: len(overdueTodos), CompletionRate: completionRate,
			ImpactAmount: impactAmount, TypeRows: typeRows, WeekLoad: weekLoad,
			HistoryCount: len(historyTodos), HistoryAmount: historyAmount,
		},
		PriorityTasks: priorityTasks,
	}, nil
}

// canSeeKnowledgeAsset 对齐 server-core.ts canSeeKnowledgeAsset。
//
// team_id 为空或 "all" 时 Node 会反查归属人团队；Go 侧没有把 users 表一起取回，
// 这里退化为「按当前登录人团队」判断，已在契约 6k 节登记为已知降级。
func canSeeKnowledgeAsset(actor *ctxs.Principal, asset model.KnowledgeAsset) bool {
	if actor == nil || IsPlatformIdentity(actor) {
		return false
	}
	teamID := derefString(asset.TeamID)
	if teamID == "" || teamID == "all" {
		teamID = actor.TeamID()
	}
	if teamID != actor.TeamID() {
		return false
	}
	if derefString(asset.Status) == "published" {
		return true
	}
	return canSeeOwner(actor, asset.OwnerID, teamID)
}

// ── 纯函数：逐条对齐 reports.ts ────────────────────────────────────────────

type priorityTask struct {
	deal     model.Deal
	customer *model.Customer
	score    int
	reason   string
	action   string
	tone     string
}

func priorityWeight(priority string) int {
	switch priority {
	case "high":
		return 3
	case "medium":
		return 2
	default:
		return 1
	}
}

func buildPriorityTasks(deals []model.Deal, customers map[string]*model.Customer, todos []model.Todo) []priorityTask {
	maxAmount := 1.0
	for i := range deals {
		if deals[i].Amount > maxAmount {
			maxAmount = deals[i].Amount
		}
	}
	tasks := make([]priorityTask, 0, len(deals))
	for i := range deals {
		deal := deals[i]
		if deal.ArchivedAt != nil || deal.Stage == "成交" || deal.Stage == "丢单" {
			continue
		}
		customer := customers[deal.CustomerID]
		amountScore := int(math.Round(deal.Amount / maxAmount * 35))
		stageScore := stagePriorityScore(deal.Stage)

		riskScore := 0
		if customer != nil {
			if strings.Contains(customer.NextReminder, "逾期") {
				riskScore = 25
			} else if customer.Health < 60 {
				riskScore = 18
			}
		}

		todoScore := 0
		for j := range todos {
			key := deal.Title
			if customer != nil && customer.Company != "" {
				key = customer.Company
			}
			if strings.Contains(todos[j].Related, key) || strings.Contains(todos[j].Related, deal.Title) {
				todoScore = 10
				break
			}
		}

		score := amountScore + stageScore + riskScore + todoScore
		if score > 100 {
			score = 100
		}
		reasons := []string{
			fmt.Sprintf("金额权重 %d", amountScore),
			fmt.Sprintf("阶段权重 %d", stageScore),
			"风险权重 0",
			"暂无关联待办",
		}
		if riskScore != 0 {
			reasons[2] = fmt.Sprintf("风险权重 %d", riskScore)
		}
		if todoScore != 0 {
			reasons[3] = "已有待办推动"
		}
		tone := "brand"
		if score >= 80 {
			tone = "red"
		} else if score >= 60 {
			tone = "amber"
		}
		tasks = append(tasks, priorityTask{
			deal: deal, customer: customer, score: score,
			reason: strings.Join(reasons, " · "),
			action: nextPriorityAction(deal, customer),
			tone:   tone,
		})
	}
	sort.SliceStable(tasks, func(i, j int) bool {
		if tasks[i].score != tasks[j].score {
			return tasks[i].score > tasks[j].score
		}
		return tasks[i].deal.Amount > tasks[j].deal.Amount
	})
	if len(tasks) > 3 {
		tasks = tasks[:3]
	}
	return tasks
}

func buildPipelineHealth(deals []model.Deal, customers map[string]*model.Customer) []dto.DashboardPipelineStage {
	stages := []string{"询盘", "已联系", "已报价", "样品", "谈判"}
	active := make([]model.Deal, 0, len(deals))
	for i := range deals {
		if deals[i].ArchivedAt != nil || deals[i].Stage == "丢单" || deals[i].Stage == "成交" {
			continue
		}
		active = append(active, deals[i])
	}
	maxCount := 1
	counts := make(map[string]int, len(stages))
	for _, stage := range stages {
		n := 0
		for i := range active {
			if active[i].Stage == stage {
				n++
			}
		}
		counts[stage] = n
		if n > maxCount {
			maxCount = n
		}
	}
	out := make([]dto.DashboardPipelineStage, 0, len(stages))
	for _, stage := range stages {
		count := counts[stage]
		amount := 0.0
		riskCount := 0
		for i := range active {
			if active[i].Stage != stage {
				continue
			}
			amount += active[i].Amount
			if customer := customers[active[i].CustomerID]; customer != nil {
				if strings.Contains(customer.NextReminder, "逾期") || customer.Health < 60 {
					riskCount++
				}
			}
		}
		width := 0
		if count > 0 {
			width = int(math.Round(float64(count) / float64(maxCount) * 100))
			if width < 8 {
				width = 8
			}
		}
		tone := "aqua"
		if riskCount > 0 {
			tone = "amber"
		}
		out = append(out, dto.DashboardPipelineStage{
			Stage: stage, Count: count, Amount: amount, RiskCount: riskCount, Width: width, Tone: tone,
		})
	}
	return out
}

func stagePriorityScore(stage string) int {
	switch stage {
	case "谈判":
		return 30
	case "样品":
		return 24
	case "已报价":
		return 20
	case "已联系":
		return 12
	case "询盘":
		return 8
	default:
		return 6
	}
}

func nextPriorityAction(deal model.Deal, customer *model.Customer) string {
	if customer != nil && strings.Contains(customer.NextReminder, "逾期") {
		return fmt.Sprintf("二次跟进 %s 并确认 %s", customer.Company, deal.NextAction)
	}
	if customer == nil || customer.Health < 60 {
		name := deal.Title
		if customer != nil && customer.Company != "" {
			name = customer.Company
		}
		return fmt.Sprintf("补齐 %s 的风险资料并同步主管", name)
	}
	switch deal.Stage {
	case "谈判":
		return fmt.Sprintf("确认 %s 的价格、账期和成交条件", deal.Title)
	case "样品":
		return fmt.Sprintf("确认 %s 的样品反馈和复购时间", deal.Title)
	case "已报价":
		return fmt.Sprintf("发送 %s 的报价二次确认", deal.Title)
	default:
		return fmt.Sprintf("推进 %s 的下一步：%s", deal.Title, deal.NextAction)
	}
}

func todoTypeLabel(todoType string) string {
	switch todoType {
	case "customer":
		return "客户跟进"
	case "knowledge":
		return "资料维护"
	case "exam":
		return "在线考试"
	case "ocr":
		return "OCR 线索"
	case "other":
		return "其它"
	default:
		return "其它"
	}
}

func moneyText(value float64) string {
	return "$" + strconv.Itoa(int(math.Round(value/1000))) + "k"
}

func topRiskNames(riskCustomers []model.Customer, topDeals []model.Deal) string {
	if len(riskCustomers) > 0 {
		limit := len(riskCustomers)
		if limit > 3 {
			limit = 3
		}
		names := make([]string, 0, limit)
		for i := 0; i < limit; i++ {
			names = append(names, riskCustomers[i].Company)
		}
		if joined := strings.Join(names, "、"); joined != "" {
			return joined
		}
	}
	if len(topDeals) > 0 {
		limit := len(topDeals)
		if limit > 2 {
			limit = 2
		}
		names := make([]string, 0, limit)
		for i := 0; i < limit; i++ {
			names = append(names, topDeals[i].Title)
		}
		if joined := strings.Join(names, "、"); joined != "" {
			return joined
		}
	}
	return "暂无高风险客户"
}

// buildPeriodSummary 生成一张周期卡片（今日 / 本周 / 本月）。
func (s *dashboardService) buildPeriodSummary(
	label, start, end string, deals []model.Deal, pendingTodos []model.Todo, activeLeads []model.Lead,
) dto.DashboardPeriodSummary {
	expectedDeals := make([]model.Deal, 0)
	for i := range deals {
		if deals[i].ExpectedCloseAt == "" {
			continue
		}
		key := chinaDateKeyString(deals[i].ExpectedCloseAt)
		if key >= start && key <= end {
			expectedDeals = append(expectedDeals, deals[i])
		}
	}
	periodTodos := make([]model.Todo, 0)
	for i := range pendingTodos {
		key := todoDueDateKey(pendingTodos[i].DueAt)
		if key >= start && key <= end && key != "" {
			periodTodos = append(periodTodos, pendingTodos[i])
		}
	}
	highPriorityTodos := make([]model.Todo, 0)
	for i := range periodTodos {
		if periodTodos[i].Priority == "high" {
			highPriorityTodos = append(highPriorityTodos, periodTodos[i])
		}
	}
	newLeads := make([]model.Lead, 0)
	for i := range activeLeads {
		key := chinaDateKey(activeLeads[i].CreatedAt)
		if key >= start && key <= end {
			newLeads = append(newLeads, activeLeads[i])
		}
	}
	expectedAmounts := reportMoneyRows(expectedDeals)

	var topExpectedDeal *model.Deal
	for i := range expectedDeals {
		if topExpectedDeal == nil || expectedDeals[i].Amount > topExpectedDeal.Amount {
			topExpectedDeal = &expectedDeals[i]
		}
	}

	title := fmt.Sprintf("%s暂无预计成交商机，建议优先补充线索、推进报价并校准成交日期。", label)
	if len(highPriorityTodos) > 0 {
		title = fmt.Sprintf("%s最该优先处理 %d 个高优先级待办，并跟进 %d 个预计成交商机。", label, len(highPriorityTodos), len(expectedDeals))
	} else if len(expectedDeals) > 0 {
		title = fmt.Sprintf("%s有 %d 个预计成交商机，建议围绕成交节点集中推进。", label, len(expectedDeals))
	}

	description := fmt.Sprintf("%s暂未形成新的成交节点，建议检查活跃商机是否缺少预计成交日期。", label)
	if topExpectedDeal != nil {
		description = fmt.Sprintf("金额最高的是“%s”，预计成交金额为 %s %s。",
			topExpectedDeal.Title, topExpectedDeal.Currency, formatIntUS(topExpectedDeal.Amount))
	} else if len(newLeads) > 0 {
		description = fmt.Sprintf("%s新增 %d 条线索，可优先完成清洗并转入客户或商机。", label, len(newLeads))
	}

	action := "清洗新增线索、推进有效报价，并为活跃商机补全预计成交日期。"
	if len(highPriorityTodos) > 0 {
		action = fmt.Sprintf("先完成 %d 个高优先级待办，再逐一确认预计成交商机的决策人、付款条件和下一步。", len(highPriorityTodos))
	} else if len(expectedDeals) > 0 {
		action = fmt.Sprintf("逐一核对 %d 个预计成交商机的关键人、报价反馈和下一步时间。", len(expectedDeals))
	}

	impact := fmt.Sprintf("%s暂无预计成交金额，补齐商机日期和推进动作后才能形成可靠预测。", label)
	if len(expectedDeals) > 0 {
		impact = fmt.Sprintf("%s预计成交 %s，应优先降低成交日期延误风险。", label, periodMoneyText(expectedAmounts))
	}

	return dto.DashboardPeriodSummary{
		Label:             label,
		Start:             start,
		End:               end,
		ExpectedDeals:     len(expectedDeals),
		ExpectedAmounts:   expectedAmounts,
		PendingTodos:      len(periodTodos),
		HighPriorityTodos: len(highPriorityTodos),
		NewLeads:          len(newLeads),
		Briefing: dto.DashboardPeriodBriefing{
			Title: title, Description: description,
			Basis: fmt.Sprintf("%d 个周期待办、%d 个高优先级待办、%d 条新增线索、%d 个预计成交商机。",
				len(periodTodos), len(highPriorityTodos), len(newLeads), len(expectedDeals)),
			Action: action, Impact: impact,
		},
	}
}

// reportMoneyRows 按币种累加金额，返回金额倒序、同额按币种升序的结果。
func reportMoneyRows(deals []model.Deal) []dto.DashboardExpectedAmount {
	totals := make(map[string]float64, len(deals))
	order := make([]string, 0, len(deals))
	for i := range deals {
		currency := deals[i].Currency
		if currency == "" {
			currency = "未设置"
		}
		if _, ok := totals[currency]; !ok {
			order = append(order, currency)
		}
		totals[currency] = roundMoneyValue(totals[currency] + deals[i].Amount)
	}
	rows := make([]dto.DashboardExpectedAmount, 0, len(order))
	for _, currency := range order {
		rows = append(rows, dto.DashboardExpectedAmount{Currency: currency, Amount: totals[currency]})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Amount != rows[j].Amount {
			return rows[i].Amount > rows[j].Amount
		}
		return rows[i].Currency < rows[j].Currency
	})
	return rows
}

func periodMoneyText(rows []dto.DashboardExpectedAmount) string {
	if len(rows) == 0 {
		return "暂无预计成交金额"
	}
	parts := make([]string, 0, len(rows))
	for i := range rows {
		parts = append(parts, fmt.Sprintf("%s %s", rows[i].Currency, formatIntUS(rows[i].Amount)))
	}
	return strings.Join(parts, "、")
}

// todoDueDateKey 解析待办文案里的日期，对齐 reports.ts 的 todoDueDateKey。
func todoDueDateKey(dueAt string) string {
	value := strings.TrimSpace(dueAt)
	if len(value) >= 10 && value[4] == '-' && value[7] == '-' {
		return value[:10]
	}
	if strings.Contains(value, "后天") {
		return addDateKeyDays(chinaDateKey(time.Now()), 2)
	}
	if strings.Contains(value, "明天") {
		return addDateKeyDays(chinaDateKey(time.Now()), 1)
	}
	if strings.Contains(value, "今天") || isClockText(value) {
		return chinaDateKey(time.Now())
	}
	for _, marker := range []struct {
		text string
		days int
	}{{"本周一", 0}, {"本周二", 1}, {"本周三", 2}, {"本周四", 3}, {"本周五", 4}, {"本周六", 5}, {"本周日", 6}, {"本周天", 6}} {
		if strings.Contains(value, marker.text) {
			return addDateKeyDays(weekStartKey(time.Now()), marker.days)
		}
	}
	return ""
}

// isClockText 判断形如 "9:30" / "09:30" 的时间文案。
func isClockText(value string) bool {
	if len(value) < 4 || len(value) > 5 || value[len(value)-3] != ':' {
		return false
	}
	digits := strings.Replace(value, ":", "", 1)
	for _, r := range digits {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// roundMoneyValue 保留两位小数，对齐 server-core.ts roundMoneyValue。
func roundMoneyValue(value float64) float64 {
	return math.Round(value*100) / 100
}

// chinaDateKey 把时间转成 Asia/Shanghai 的 YYYY-MM-DD。
func chinaDateKey(t time.Time) string {
	return t.In(shanghai).Format("2006-01-02")
}

// chinaDateKeyString 解析库里的字符串日期并取上海时区的日期键。
//
// 纯日期串（"2025-03-15"）直接取前 10 位：JS 把它当 UTC 零点，转上海仍是同一天。
func chinaDateKeyString(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return ""
	}
	if len(value) >= 10 && value[4] == '-' && value[7] == '-' {
		return value[:10]
	}
	for _, layout := range []string{
		time.RFC3339Nano, time.RFC3339,
		"2006-01-02 15:04:05", "2006-01-02T15:04", "2006-01-02 15:04", "2006/01/02",
	} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return chinaDateKey(parsed)
		}
	}
	if len(value) >= 10 {
		return value[:10]
	}
	return ""
}

// addDateKeyDays 在日期键上加减天数（按 UTC 计算，避免时区影响）。
func addDateKeyDays(dateKey string, days int) string {
	parsed, err := time.Parse("2006-01-02", dateKey)
	if err != nil {
		return dateKey
	}
	return parsed.AddDate(0, 0, days).Format("2006-01-02")
}

// weekdayIndex 返回日期键的星期（周日为 0），对齐 JS getUTCDay。
func weekdayIndex(dateKey string) int {
	parsed, err := time.Parse("2006-01-02", dateKey)
	if err != nil {
		return 0
	}
	return int(parsed.Weekday())
}

// weekStartKey 返回本周周一。
func weekStartKey(now time.Time) string {
	key := chinaDateKey(now)
	weekday := weekdayIndex(key)
	if weekday == 0 {
		return addDateKeyDays(key, -6)
	}
	return addDateKeyDays(key, -(weekday - 1))
}

// monthEnd 返回给定日期键所在月份的最后一天。
func monthEnd(dateKey string) string {
	parsed, err := time.Parse("2006-01-02", dateKey)
	if err != nil {
		return dateKey
	}
	first := time.Date(parsed.Year(), parsed.Month(), 1, 0, 0, 0, 0, time.UTC)
	return first.AddDate(0, 1, 0).AddDate(0, 0, -1).Format("2006-01-02")
}

// formatIntUS 复刻 toLocaleString("en-US") 的千分位整数格式。
func formatIntUS(value float64) string {
	rounded := int64(math.Round(value))
	negative := rounded < 0
	if negative {
		rounded = -rounded
	}
	digits := strconv.FormatInt(rounded, 10)
	head := len(digits) % 3
	if head == 0 {
		head = 3
	}
	var builder strings.Builder
	if negative {
		builder.WriteByte('-')
	}
	builder.WriteString(digits[:head])
	for i := head; i < len(digits); i += 3 {
		builder.WriteByte(',')
		builder.WriteString(digits[i : i+3])
	}
	return builder.String()
}
