package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/infra/sse"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/authz"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// 本文件实现提醒写端点（契约 6h.1，迁移自 GoodJob routes/workspace.ts:1620-1761）：
//
//	POST   /api/reminders            新建规则
//	PATCH  /api/reminders/{id}       编辑规则
//	GET    /api/reminders/{id}/preview  预检（只算不落库）
//	POST   /api/reminders/{id}/run   手工运行（匹配 → 去重 → 建站内待办）
//	POST   /api/reminders/{id}/toggle 启用/停用
//
// 对拍口径（与 Node server-core.ts:6591-6767 逐条对齐）：
//   - 匹配基准时间用本地时间（Node 的 localMinuteText），不是 UTC；
//   - Node 的定时调度器（REMINDER_RULE_SCHEDULER）不移植，Go 侧只有手工 run；
//   - 手工 run 恒回写 reminder 统计（Node persistWhenNoChanges=true）；
//   - 权限：hasIamPermission("reminder.manage")（IAM 快照 / legacy 规则已在 Go 复刻）。
type reminderWriteService struct {
	*reminderService
	customers repository.CustomerRepository
	deals     repository.DealRepository
	todos     repository.TodoRepository
	txs       repository.TxManager
	// events 是 SSE 事件总线（infra/sse）；nil 表示未装配（测试环境可省）。
	// 放在 service 而不是 handler：事件产生于调度路径（无 HTTP 请求），
	// 只有业务层知道「发生了什么」，HTTP 层只负责把它写出去。
	events *sse.Hub
}

// NewReminderWriteService 构造提醒写服务；复用读服务的身份判断与映射。
// hub 传 nil 表示不发事件。
func NewReminderWriteService(base ReminderService, customers repository.CustomerRepository,
	deals repository.DealRepository, todos repository.TodoRepository, txs repository.TxManager,
	hub *sse.Hub) ReminderWriteService {
	return &reminderWriteService{
		reminderService: base.(*reminderService),
		customers:       customers,
		deals:           deals,
		todos:           todos,
		txs:             txs,
		events:          hub,
	}
}

// reminderSkipReasonDesc 是 lastSkipReasons 桶的对外形状（Node ReminderSkipReasonBucket）。
type reminderSkipReasonDesc struct {
	Reason    string   `json:"reason"`
	Count     int      `json:"count"`
	Customers []string `json:"customers"`
}

// reminderMatch 是 matchReminderRule 的一条匹配结果。
type reminderMatch struct {
	Customer   *model.Customer
	Deal       *model.Deal // 商机类规则才有；客户类恒 nil
	DueAt      string      // 本地分钟文本 "YYYY-MM-DD HH:MM"
	TriggerKey string      // 未拼 reminder.id 的原始键
}

// reminderRuleDurationMs 对齐 server-core.ts:6591-6594：
// minute 60s / hour 1h / week 7d / 其它（含 day）24h，乘以 days（缺省 3）。
func reminderRuleDurationMs(rule *model.Reminder) time.Duration {
	unit := time.Hour * 24
	switch derefString(rule.TimeUnit) {
	case "minute":
		unit = time.Minute
	case "hour":
		unit = time.Hour
	case "week":
		unit = 7 * time.Hour * 24
	}
	days := 3
	if rule.DaysCount != nil && *rule.DaysCount >= 0 {
		days = *rule.DaysCount
	}
	return time.Duration(days) * unit
}

// localMinuteText 对齐 Node localMinuteText（server-core.ts:6863-6866）：
// 本地时区的 "YYYY-MM-DD HH:MM"。
func localMinuteText(t time.Time) string {
	return t.Format("2006-01-02 15:04")
}

// reminderUnitKey 对齐 `${days}${timeUnit || "day"}`。
func reminderUnitKey(rule *model.Reminder) string {
	days := 3
	if rule.DaysCount != nil {
		days = *rule.DaysCount
	}
	unit := derefString(rule.TimeUnit)
	if unit == "" {
		unit = "day"
	}
	return strconv.Itoa(days) + unit
}

// matchReminderRule 对齐 Node matchReminderRule（server-core.ts:6596-6647）：
//
//	targetIdSet：targetCustomerIds 非空时只匹配这些客户；
//	scopedDeals：本人商机、客户在范围内、未归档；
//	stage 缺省「已报价」、ruleType 缺省 quote_no_reply；
//	三分支按商机取 stageChangedAt / nextActionAt，其它按客户取最新活动；
//	无活动 → 立即逾期（triggerKey 带 :never:），有活动 → base+duration，超过 now 跳过。
func (s *reminderWriteService) matchReminderRule(ctx context.Context, targetOwnerID string, rule *model.Reminder, now time.Time) ([]reminderMatch, error) {
	targetIDs := parseStringArray(rule.TargetCustomerIDsJSON)
	teamID := rule.TeamID
	var scoped []model.Customer
	var err error
	if teamID != "" {
		scoped, err = s.customers.ListByOwner(ctx, teamID, targetOwnerID)
		if err != nil {
			return nil, fmt.Errorf("读取客户列表: %w", err)
		}
	}
	customerSet := map[string]bool{}
	idToCustomer := map[string]*model.Customer{}
	filtered := make([]model.Customer, 0, len(scoped))
	for i := range scoped {
		c := &scoped[i]
		if len(targetIDs) > 0 && !contains(targetIDs, c.ID) {
			continue
		}
		filtered = append(filtered, *c)
		customerSet[c.ID] = true
		idToCustomer[c.ID] = c
	}
	scopedCustomers := filtered

	// 商机类规则只需要范围商机；客户类规则只用到 customers 本身。
	// Node 的 scopedDeals：deal.ownerId === targetOwnerId && customerMap.has(deal.customerId) && !deal.archivedAt。
	var scopedDeals []model.Deal
	teamDeals, err := s.deals.ListByTeam(ctx, teamID)
	if err != nil {
		return nil, fmt.Errorf("读取商机列表: %w", err)
	}
	scopedDeals = make([]model.Deal, 0, len(teamDeals))
	for i := range teamDeals {
		d := &teamDeals[i]
		if d.OwnerID != targetOwnerID || d.ArchivedAt != nil || !customerSet[d.CustomerID] {
			continue
		}
		scopedDeals = append(scopedDeals, *d)
	}

	stage := derefString(rule.TargetStage)
	if stage == "" {
		stage = "已报价"
	}
	ruleType := derefString(rule.RuleType)
	if ruleType == "" {
		ruleType = "quote_no_reply"
	}
	duration := reminderRuleDurationMs(rule)
	unitKey := reminderUnitKey(rule)

	result := make([]reminderMatch, 0)
	addDealMatches := func(source []model.Deal, dateValue func(*model.Deal) string) {
		for i := range source {
			deal := &source[i]
			customer := idToCustomer[deal.CustomerID]
			baseText := dateValue(deal)
			if customer == nil || baseText == "" {
				continue
			}
			base, err := parseLooseTime(baseText)
			if err != nil {
				continue
			}
			due := base.Add(duration)
			if due.After(now) {
				continue
			}
			result = append(result, reminderMatch{
				Customer: customer, Deal: deal,
				DueAt:      localMinuteText(due),
				TriggerKey: fmt.Sprintf("%s:%s:%s", deal.ID, baseText, unitKey),
			})
		}
	}

	switch ruleType {
	case "sample_feedback":
		var sample []model.Deal
		for i := range scopedDeals {
			if scopedDeals[i].Stage == "样品" {
				sample = append(sample, scopedDeals[i])
			}
		}
		addDealMatches(sample, func(d *model.Deal) string {
			if d.StageChangedAt == nil {
				return ""
			}
			return d.StageChangedAt.Format("2006-01-02T15:04:05")
		})
		return result, nil
	case "custom_due":
		var due []model.Deal
		for i := range scopedDeals {
			if scopedDeals[i].Stage == stage && scopedDeals[i].NextActionAt != "" {
				due = append(due, scopedDeals[i])
			}
		}
		addDealMatches(due, func(d *model.Deal) string { return d.NextActionAt })
		return result, nil
	case "quote_no_reply":
		var quote []model.Deal
		for i := range scopedDeals {
			if scopedDeals[i].Stage == "已报价" || scopedDeals[i].Stage == stage {
				quote = append(quote, scopedDeals[i])
			}
		}
		addDealMatches(quote, func(d *model.Deal) string {
			if d.StageChangedAt == nil {
				return ""
			}
			return d.StageChangedAt.Format("2006-01-02T15:04:05")
		})
		return result, nil
	}

	// 其它规则类型（inactive_customer / high_value_revisit）：按客户最新活动算。
	// high_value_revisit：amount < 30000 且 health >= 65 的客户不提醒（Node 口径）。
	for i := range scopedCustomers {
		customer := &scopedCustomers[i]
		if ruleType == "high_value_revisit" && customer.Amount < 30000 && customer.Health >= 65 {
			continue
		}
		activities, err := s.customers.ActivitiesByCustomer(ctx, []string{customer.ID})
		if err != nil {
			return nil, fmt.Errorf("读取客户活动: %w", err)
		}
		var latest *time.Time
		for j := range activities {
			at := activities[j].CreatedAt
			if latest == nil || at.After(*latest) {
				latest = &at
			}
		}
		if latest == nil {
			// 从未跟进过的客户：视为已逾期立即生成提醒；固定触发标识避免每次运行重复生成。
			result = append(result, reminderMatch{
				Customer:   customer,
				DueAt:      localMinuteText(now),
				TriggerKey: fmt.Sprintf("%s:never:%s", customer.ID, unitKey),
			})
			continue
		}
		baseText := localMinuteText(*latest)
		due := latest.Add(duration)
		if due.After(now) {
			continue
		}
		result = append(result, reminderMatch{
			Customer:   customer,
			DueAt:      localMinuteText(due),
			TriggerKey: fmt.Sprintf("%s:%s:%s", customer.ID, baseText, unitKey),
		})
	}
	return result, nil
}

// parseLooseTime 解析库里的时间文本：Node `new Date(text)` 兜得住的形状都试一遍。
// 商机列是 varchar（Node 原库），可能是 "2026-09-24 14:00" 或 ISO 文本；解析失败回 err。
func parseLooseTime(text string) (time.Time, error) {
	layouts := []string{
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
		time.RFC3339,
		"2006-01-02T15:04:05",
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, text, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("无法解析时间文本 %q", text)
}

// reminderSkipReason 对齐 Node reminderSkipReason（server-core.ts:6678-6694）：
// ⓪ generateTodo === false → generate-disabled（跳过全部建待办）；
// ① 同键待办存在「活的」（未完成、未归档、未取消）→ active-todo；
// ② 全部已完结 → 从最后一次完结时刻重新计时，冷却期内 → cooldown；
// ③ 过了阈值 → 不跳过（重建一条）。
func (s *reminderWriteService) reminderSkipReason(ctx context.Context, rule *model.Reminder, triggerKey string, now time.Time) (string, error) {
	if rule.GenerateTodo != nil && *rule.GenerateTodo == 0 {
		return "generate-disabled", nil
	}
	teamID := rule.TeamID
	if teamID == "" {
		return "", nil
	}
	all, err := s.todos.ListByTeam(ctx, teamID)
	if err != nil {
		return "", fmt.Errorf("读取待办列表: %w", err)
	}
	sameKey := make([]model.Todo, 0)
	for i := range all {
		if all[i].TriggerKey == triggerKey {
			sameKey = append(sameKey, all[i])
		}
	}
	if len(sameKey) == 0 {
		return "", nil
	}
	for i := range sameKey {
		t := &sameKey[i]
		if !t.Done && t.HistoryAt == nil && t.CancelledAt == nil {
			return "active-todo", nil
		}
	}
	var lastClosed time.Time
	for i := range sameKey {
		t := &sameKey[i]
		var raw time.Time
		if t.CompletedAt != nil {
			raw = *t.CompletedAt
		} else if t.HistoryAt != nil {
			raw = *t.HistoryAt
		} else {
			raw = t.CreatedAt
		}
		if raw.After(lastClosed) {
			lastClosed = raw
		}
	}
	if lastClosed.IsZero() {
		return "", nil
	}
	if now.Sub(lastClosed) < reminderRuleDurationMs(rule) {
		return "cooldown", nil
	}
	return "", nil
}

// reminderToTodoRow 把一条匹配结果转换成待办行。
//
// 对齐 Node runReminderRuleNow 的 created.push（server-core.ts:6733-6752）：
// id 形如 t_rem_<ts36>_<rand6>、title「<规则名>：<公司>」、type customer、
// status pending、sortOrder 取本人最小 sortOrder-1、ownerId/teamId/related 全取客户。
func (s *reminderWriteService) reminderToTodoRow(ctx context.Context, rule *model.Reminder, match reminderMatch, now time.Time) (*model.Todo, error) {
	// nextTodoSortOrder：本人最小 sortOrder-1（对齐 server-core.ts:6585-6588，恒为负递减）。
	min, ok, err := s.todos.MinSortOrder(ctx, match.Customer.OwnerID)
	if err != nil {
		return nil, err
	}
	if !ok || min > 0 {
		min = 0
	}
	sortOrder := min - 1
	priority := derefString(rule.Priority)
	if priority == "" {
		priority = "medium"
	}
	dealID := ""
	if match.Deal != nil {
		dealID = match.Deal.ID
	}
	amount := match.Customer.Amount
	return &model.Todo{
		ID:           fmt.Sprintf("t_rem_%x_%s", now.UnixMilli(), randomSuffix6()),
		Title:        fmt.Sprintf("%s：%s", rule.Title, match.Customer.Company),
		Type:         "customer",
		Priority:     priority,
		Status:       "pending",
		SortOrder:    sortOrder,
		DueAt:        match.DueAt,
		OwnerID:      match.Customer.OwnerID,
		TeamID:       match.Customer.TeamID,
		Related:      match.Customer.Company,
		Done:         false,
		ImpactAmount: &amount,
		CreatedAt:    now,
		CustomerID:   match.Customer.ID,
		DealID:       dealID,
		TriggerKey:   rule.ID + ":" + match.TriggerKey,
	}, nil
}

// skipReasonsJSON 把桶序列化成 last_skip_reasons 文本列。
func skipReasonsJSON(buckets []reminderSkipReasonDesc) *string {
	if len(buckets) == 0 {
		return nil
	}
	raw, err := json.Marshal(buckets)
	if err != nil {
		return nil
	}
	s := string(raw)
	return &s
}

// reminderWriteService 的对外接口（在 reminder.go 的 ReminderService 基础上扩展）。
type ReminderWriteService interface {
	ReminderService
	// Create 新建提醒规则。
	Create(ctx context.Context, actor *ctxs.Principal, req dto.ReminderCreateRequest) (*dto.ReminderResponse, error)
	// Update 编辑提醒规则。
	Update(ctx context.Context, actor *ctxs.Principal, id string, req dto.ReminderUpdateRequest) (*dto.ReminderResponse, error)
	// Preview 预检：只算不落库。
	Preview(ctx context.Context, actor *ctxs.Principal, id string) (*dto.ReminderPreviewResponse, error)
	// Run 手工运行：匹配 → 去重 → 建站内待办，并回写统计。
	Run(ctx context.Context, actor *ctxs.Principal, id string) (*dto.ReminderRunResponse, error)
	// Toggle 启用/停用。
	Toggle(ctx context.Context, actor *ctxs.Principal, id string) (*dto.ReminderResponse, error)
	// RunRuleNow 是调度器用的无身份运行：按给定规则与其目标负责人跑一轮
	// 匹配 → 去重 → 建站内待办并回写统计（Node runReminderRuleNow 的
	// persistWhenNoChanges=false 口径：没建待办就不回写统计）。
	RunRuleNow(ctx context.Context, rule *model.Reminder, targetOwnerID string, now time.Time) error
	// AllRules 返回全部提醒规则行（含停用的），供调度器扫描；无身份过滤。
	// 请求链路不使用它——只有 infra/scheduler 的任务体调用。
	AllRules(ctx context.Context) ([]model.Reminder, error)
}

// reminderRuleTypeEnum 是 ruleType 的合法值（zod enum）。
var reminderRuleTypeEnum = strSet("quote_no_reply", "sample_feedback", "inactive_customer", "high_value_revisit", "custom_due")

// reminderTimeUnitEnum 是 timeUnit 的合法值。
var reminderTimeUnitEnum = strSet("minute", "day", "hour", "week")

// reminderPriorityEnum 是 priority 的合法值。
var reminderPriorityEnum = strSet("high", "medium", "normal")

// validateReminderTimeUnit 校验 timeUnit：空值回 "day"（缺省），非法值报 400。
func validateReminderTimeUnit(unit string) (string, error) {
	if unit == "" {
		return "day", nil
	}
	if !reminderTimeUnitEnum[unit] {
		return "", errs.BadRequest("timeUnit 必须是 minute/day/hour/week 之一")
	}
	return unit, nil
}

// validateReminderRuleType 校验 ruleType：空值回缺省 quote_no_reply。
func validateReminderRuleType(t string) (string, error) {
	if t == "" {
		return "quote_no_reply", nil
	}
	if !reminderRuleTypeEnum[t] {
		return "", errs.BadRequest("ruleType 取值无效")
	}
	return t, nil
}

// validateReminderPriority 校验 priority：空值回缺省 medium。
func validateReminderPriority(p string) (string, error) {
	if p == "" {
		return "medium", nil
	}
	if !reminderPriorityEnum[p] {
		return "", errs.BadRequest("priority 取值无效")
	}
	return p, nil
}

// validateReminderDays 校验 days：zod int().min(0).max(365)。
func validateReminderDays(days int) error {
	if days < 0 || days > 365 {
		return errs.BadRequest("days 必须在 0-365 之间")
	}
	return nil
}

// reminderRuleTitle 对齐 Node reminderRuleTitle（routes/workspace.ts:237-246）。
func reminderRuleTitle(ruleType string) string {
	m := map[string]string{
		"quote_no_reply":     "报价阶段停滞提醒",
		"sample_feedback":    "样品阶段待确认",
		"inactive_customer":  "长期未联系提醒",
		"high_value_revisit": "高价值客户复访",
		"custom_due":         "商机下一动作到期提醒",
	}
	if t, ok := m[ruleType]; ok {
		return t
	}
	return "自定义跟进提醒"
}

// reminderTimeUnitText 对齐 Node reminderTimeUnitText（routes/workspace.ts:248-250）。
func reminderTimeUnitText(unit string) string {
	switch unit {
	case "minute":
		return "分钟"
	case "hour":
		return "小时"
	case "week":
		return "周"
	}
	return "天"
}

// reminderRuleText 对齐 Node reminderRuleText（routes/workspace.ts:252-261）。
func reminderRuleText(ruleType, targetStage string, days int, timeUnit string) string {
	unit := reminderTimeUnitText(timeUnit)
	stage := firstNonEmpty(targetStage, "已报价")
	switch ruleType {
	case "sample_feedback":
		return fmt.Sprintf("进入样品阶段 %d %s未更新时生成站内任务", days, unit)
	case "inactive_customer":
		return fmt.Sprintf("距离最后一次客户活动超过 %d %s时生成站内任务", days, unit)
	case "high_value_revisit":
		return fmt.Sprintf("高价值或低健康度客户超过 %d %s未活动时生成站内任务", days, unit)
	case "custom_due":
		return fmt.Sprintf("%s阶段商机下一动作到期后生成站内任务", stage)
	}
	return fmt.Sprintf("进入%s阶段 %d %s未更新时生成站内任务", stage, days, unit)
}

// resolveReminderTargetOwner 对齐 Node resolveReminderTargetOwner（routes/workspace.ts:263-270）：
// 请求者只能指派给自己（requested != user.id 直接回空），且目标用户必须本人可见。
func (s *reminderWriteService) resolveReminderTargetOwner(ctx context.Context, actor *ctxs.Principal, requested string) (string, error) {
	targetID := firstNonEmpty(requested, actor.UserID)
	if targetID != actor.UserID {
		return "", nil
	}
	return targetID, nil
}

// reminderFromBody 把创建请求转换成 model.Reminder（不含 ID / owner / team / 统计——由调用方补）。
func reminderFromBody(req dto.ReminderCreateRequest, now time.Time) (*model.Reminder, error) {
	dueAt := firstNonEmpty(derefString(req.DueAt), "今天 17:00")
	ruleType, err := validateReminderRuleType(derefString(req.RuleType))
	if err != nil {
		return nil, err
	}
	timeUnit, err := validateReminderTimeUnit(derefString(req.TimeUnit))
	if err != nil {
		return nil, err
	}
	priority, err := validateReminderPriority(derefString(req.Priority))
	if err != nil {
		return nil, err
	}
	days := 3
	if req.Days != nil {
		if err := validateReminderDays(*req.Days); err != nil {
			return nil, err
		}
		days = *req.Days
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	generateTodo := false
	if req.GenerateTodo != nil {
		generateTodo = *req.GenerateTodo
	}
	targetIDs := req.TargetCustomerIDs
	if targetIDs == nil {
		targetIDs = []string{}
	}

	return &model.Reminder{
		Title:                 firstNonEmpty(derefString(req.Title), reminderRuleTitle(ruleType)),
		RuleText:              ptrStrNonEmpty(firstNonEmpty(derefString(req.Rule), reminderRuleText(ruleType, derefString(req.TargetStage), days, timeUnit))),
		DueAt:                 ptrStrNonEmpty(dueAt),
		Enabled:               boolToIntPtr(enabled),
		RuleType:              ptrStrNonEmpty(ruleType),
		TargetStage:           ptrStrNonEmpty(firstNonEmpty(derefString(req.TargetStage), "已报价")),
		DaysCount:             &days,
		TimeUnit:              ptrStrNonEmpty(timeUnit),
		GenerateTodo:          boolToIntPtr(generateTodo),
		Priority:              ptrStrNonEmpty(priority),
		TargetCustomerIDsJSON: strPtrNonNil(targetIDs),
	}, nil
}

// strPtrNonNil 把 []string 序列化成 JSON 文本指针（空数组序列化成 "[]"，与 Node 一致）。
func strPtrNonNil(ids []string) *string {
	raw, _ := json.Marshal(ids)
	s := string(raw)
	return &s
}

// applyReminderUpdate 把编辑请求的指针字段逐个覆盖到已有行上（对齐 Node Object.assign）。
func (s *reminderWriteService) applyReminderUpdate(reminder *model.Reminder, req dto.ReminderUpdateRequest) error {
	if req.Title != nil && *req.Title != "" {
		reminder.Title = *req.Title
	}
	if req.Rule != nil && *req.Rule != "" {
		reminder.RuleText = ptrStrNonEmpty(*req.Rule)
	}
	if req.DueAt != nil && *req.DueAt != "" {
		reminder.DueAt = ptrStrNonEmpty(*req.DueAt)
	}
	if req.RuleType != nil {
		ruleType, err := validateReminderRuleType(*req.RuleType)
		if err != nil {
			return err
		}
		reminder.RuleType = ptrStrNonEmpty(ruleType)
	}
	if req.TargetStage != nil {
		reminder.TargetStage = ptrStrNonEmpty(*req.TargetStage)
	}
	if req.Days != nil {
		if err := validateReminderDays(*req.Days); err != nil {
			return err
		}
		reminder.DaysCount = intPtrV(*req.Days)
	}
	if req.TimeUnit != nil {
		unit, err := validateReminderTimeUnit(*req.TimeUnit)
		if err != nil {
			return err
		}
		reminder.TimeUnit = ptrStrNonEmpty(unit)
	}
	if req.TargetCustomerIDs != nil {
		reminder.TargetCustomerIDsJSON = strPtrNonNil(*req.TargetCustomerIDs)
	}
	if req.GenerateTodo != nil {
		reminder.GenerateTodo = boolToIntPtr(*req.GenerateTodo)
	}
	if req.Priority != nil {
		priority, err := validateReminderPriority(*req.Priority)
		if err != nil {
			return err
		}
		reminder.Priority = ptrStrNonEmpty(priority)
	}
	if req.Enabled != nil {
		reminder.Enabled = boolToIntPtr(*req.Enabled)
	}
	return nil
}

// reminderEnabledVal 把 enabled 列（*int）归一成布尔：NULL 视为启用。
func reminderEnabledVal(enabled *int) bool { return enabled == nil || *enabled != 0 }

// intPtrV 是 int → *int 的便捷转换（reminder 包内使用）。
func intPtrV(v int) *int { return &v }

// ownReminder 按 canSeeOwner 找规则，找不到/不可见统一 404（Node 同口径）。
func (s *reminderWriteService) ownReminder(ctx context.Context, actor *ctxs.Principal, id, notFoundMsg string) (*model.Reminder, error) {
	reminder, err := s.reminders.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, errs.ErrNotFound) {
			return nil, errs.ErrNotFound.WithMsg(notFoundMsg)
		}
		return nil, err
	}
	if !authz.CanSeeOwner(actor, reminder.OwnerID, reminder.TeamID) {
		return nil, errs.ErrNotFound.WithMsg(notFoundMsg)
	}
	return reminder, nil
}

// Create 新建提醒规则。
//
// 对齐 Node POST /api/reminders（routes/workspace.ts:1620-1668）：
//   - title / rule 缺省时按 ruleType 推导（reminderRuleTitle / reminderRuleText）；
//   - targetOwnerId 只能指派给自己，否则 400「提醒规则目标负责人无效」；
//   - generatedCount 创建时即按当前数据算一次。
func (s *reminderWriteService) Create(ctx context.Context, actor *ctxs.Principal, req dto.ReminderCreateRequest) (*dto.ReminderResponse, error) {
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return nil, err
	}
	targetOwnerID, err := s.resolveReminderTargetOwner(ctx, actor, derefString(req.TargetOwnerID))
	if err != nil {
		return nil, err
	}
	if targetOwnerID == "" {
		return nil, errs.BadRequest("提醒规则目标负责人无效")
	}
	reminder, err := reminderFromBody(req, time.Now())
	if err != nil {
		return nil, err
	}
	reminder.ID = fmt.Sprintf("r_%d", time.Now().UnixMilli())
	reminder.OwnerID = actor.UserID
	reminder.TeamID = actor.TeamID()
	reminder.TargetOwnerID = ptrStrNonEmpty(targetOwnerID)
	reminder.GeneratedCount = 0

	// 创建时按当前数据算一次命中数（Node matchReminderRule(...).length）。
	// 匹配失败不挡创建：对齐 Node 这里 match 不会抛错；Go 侧查库失败按错误上抛。
	now := time.Now()
	var out *dto.ReminderResponse
	err = s.txs.Transaction(ctx, func(ctx context.Context) error {
		matched, merr := s.matchReminderRule(ctx, targetOwnerID, reminder, now)
		if merr != nil {
			return merr
		}
		reminder.GeneratedCount = len(matched)
		if err := s.reminders.Create(ctx, reminder); err != nil {
			return err
		}
		resp := reminderToResponse(reminder)
		out = &resp
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Update 编辑提醒规则。
//
// 对齐 Node PATCH /api/reminders/:id（routes/workspace.ts:1670-1701）：
//   - channel 恒「站内」、enabled → status 推导；
//   - targetOwnerId 未传时保持旧值（旧值为空回落 ownerId），传了且不是本人 → 400；
//   - 编辑后重新算 generatedCount。
func (s *reminderWriteService) Update(ctx context.Context, actor *ctxs.Principal, id string, req dto.ReminderUpdateRequest) (*dto.ReminderResponse, error) {
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return nil, err
	}
	var out *dto.ReminderResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		reminder, ferr := s.ownReminder(ctx, actor, id, "提醒规则不存在")
		if ferr != nil {
			return ferr
		}
		targetOwnerID := derefString(reminder.TargetOwnerID)
		if targetOwnerID == "" {
			targetOwnerID = reminder.OwnerID
		}
		if req.TargetOwnerID != nil {
			resolved, rerr := s.resolveReminderTargetOwner(ctx, actor, *req.TargetOwnerID)
			if rerr != nil {
				return rerr
			}
			if resolved == "" {
				return errs.BadRequest("提醒规则目标负责人无效")
			}
			targetOwnerID = resolved
		}
		if err := s.applyReminderUpdate(reminder, req); err != nil {
			return err
		}
		// status 由 enabled 推导（含「没传 enabled 但原本就停用」的保持逻辑）。
		reminder.Enabled = boolToIntPtr(reminderEnabledVal(reminder.Enabled))
		if err := s.reminders.Update(ctx, reminder); err != nil {
			return err
		}
		matched, merr := s.matchReminderRule(ctx, targetOwnerID, reminder, time.Now())
		if merr != nil {
			return merr
		}
		reminder.GeneratedCount = len(matched)
		resp := reminderToResponse(reminder)
		out = &resp
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Preview 预检：只算不落库。
//
// 对齐 Node GET /api/reminders/:id/preview（routes/workspace.ts:1703-1718）：
// matched 前 5 条 + creatableCount（去掉会被跳过的）+ skippedCount。
func (s *reminderWriteService) Preview(ctx context.Context, actor *ctxs.Principal, id string) (*dto.ReminderPreviewResponse, error) {
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return nil, err
	}
	if !hasIamPermission(actor, "reminder.manage") {
		return nil, errs.ErrForbidden.WithMsg("当前账号没有维护提醒规则的权限")
	}
	reminder, err := s.ownReminder(ctx, actor, id, "提醒规则不存在")
	if err != nil {
		return nil, err
	}
	targetOwnerID := derefString(reminder.TargetOwnerID)
	if targetOwnerID == "" {
		targetOwnerID = reminder.OwnerID
	}
	matched, err := s.matchReminderRule(ctx, targetOwnerID, reminder, time.Now())
	if err != nil {
		return nil, err
	}
	skippedCount := 0
	for i := range matched {
		reason, rerr := s.reminderSkipReason(ctx, reminder, reminder.ID+":"+matched[i].TriggerKey, time.Now())
		if rerr != nil {
			return nil, rerr
		}
		if reason != "" {
			skippedCount++
		}
	}
	preview := make([]dto.ReminderPreviewRow, 0, len(matched))
	for i := range matched {
		if len(preview) >= 5 {
			break
		}
		row := dto.ReminderPreviewRow{
			CustomerID: matched[i].Customer.ID,
			Customer:   matched[i].Customer.Company,
			DueAt:      matched[i].DueAt,
		}
		if matched[i].Deal != nil {
			row.DealID = matched[i].Deal.ID
			row.Deal = matched[i].Deal.Title
		}
		preview = append(preview, row)
	}
	return &dto.ReminderPreviewResponse{
		MatchedCount:   len(matched),
		CreatableCount: len(matched) - skippedCount,
		SkippedCount:   skippedCount,
		Preview:        preview,
	}, nil
}

// Run 手工运行：匹配 → 去重 → 建站内待办，并回写统计。
//
// 对齐 Node POST /api/reminders/:id/run（routes/workspace.ts:1720-1744）与
// runReminderRuleNow（server-core.ts:6702-6767）：
//   - 停用规则 400「提醒规则已停用」；
//   - 跳过原因分桶（reason/count/最多 3 个公司名）；
//   - 客户无负责人 → failed + lastError「<公司> 未分配负责人」；
//   - 无论建没建，统计全部回写（persistWhenNoChanges=true）。
func (s *reminderWriteService) Run(ctx context.Context, actor *ctxs.Principal, id string) (*dto.ReminderRunResponse, error) {
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return nil, err
	}
	if !hasIamPermission(actor, "reminder.manage") {
		return nil, errs.ErrForbidden.WithMsg("当前账号没有维护提醒规则的权限")
	}
	var out *dto.ReminderRunResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		reminder, ferr := s.ownReminder(ctx, actor, id, "提醒规则不存在")
		if ferr != nil {
			return ferr
		}
		if reminder.Enabled != nil && *reminder.Enabled == 0 {
			return errs.BadRequest("提醒规则已停用")
		}
		targetOwnerID := derefString(reminder.TargetOwnerID)
		if targetOwnerID == "" {
			targetOwnerID = reminder.OwnerID
		}
		now := time.Now()
		matched, merr := s.matchReminderRule(ctx, targetOwnerID, reminder, now)
		if merr != nil {
			return merr
		}
		created := make([]*model.Todo, 0)
		bucketIndex := map[string]int{}
		buckets := make([]reminderSkipReasonDesc, 0)
		skippedCount := 0
		failedCount := 0
		lastError := ""
		for i := range matched {
			match := matched[i]
			triggerKey := reminder.ID + ":" + match.TriggerKey
			reason, rerr := s.reminderSkipReason(ctx, reminder, triggerKey, now)
			if rerr != nil {
				return rerr
			}
			if reason != "" {
				skippedCount++
				idx, ok := bucketIndex[reason]
				if !ok {
					idx = len(buckets)
					bucketIndex[reason] = idx
					buckets = append(buckets, reminderSkipReasonDesc{Reason: reason, Customers: []string{}})
				}
				buckets[idx].Count++
				if match.Customer.Company != "" && len(buckets[idx].Customers) < 3 && !contains(buckets[idx].Customers, match.Customer.Company) {
					buckets[idx].Customers = append(buckets[idx].Customers, match.Customer.Company)
				}
				continue
			}
			if match.Customer.OwnerID == "" {
				failedCount++
				lastError = fmt.Sprintf("%s 未分配负责人", match.Customer.Company)
				continue
			}
			todo, terr := s.reminderToTodoRow(ctx, reminder, match, now)
			if terr != nil {
				return terr
			}
			created = append(created, todo)
		}
		for i := range created {
			if err := s.todos.Create(ctx, created[i]); err != nil {
				return err
			}
		}
		// 统计回写：无论是否真的建了待办（手工运行恒落库，Node persistWhenNoChanges=true）。
		reminder.GeneratedCount = len(matched)
		reminder.LastRunBy = ptrStrNonEmpty(actor.UserID)
		reminder.LastRunAt = &now
		reminder.LastMatchedCount = len(matched)
		reminder.LastCreatedCount = len(created)
		reminder.LastSkippedCount = skippedCount
		reminder.LastFailedCount = failedCount
		reminder.LastError = ptrStrNonEmpty(lastError)
		reminder.LastSkipReasons = skipReasonsJSON(buckets)
		reminder.Enabled = boolToIntPtr(true) // Node runReminderRuleNow 里 reminder.status = "enabled"
		if err := s.reminders.Update(ctx, reminder); err != nil {
			return err
		}
		todos := make([]dto.TodoResponse, 0, len(created))
		for i := range created {
			todos = append(todos, todoToResponse(created[i]))
		}
		out = &dto.ReminderRunResponse{
			Reminder:     reminderToResponse(reminder),
			CreatedCount: len(created),
			MatchedCount: len(matched),
			SkippedCount: skippedCount,
			FailedCount:  failedCount,
			Todos:        todos,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Toggle 启用/停用。
//
// 对齐 Node runReminderRuleNow（server-core.ts:6702-6767，persistWhenNoChanges=false）：
//   - 没建任何待办时不回写统计（与手工 Run 的恒回写不同）；
//   - 单规则失败作为 error 上抛，由调度器逐条记日志（在 ReminderRuleTask 里）。
func (s *reminderWriteService) RunRuleNow(ctx context.Context, rule *model.Reminder, targetOwnerID string, now time.Time) error {
	var createdCount int
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		matched, merr := s.matchReminderRule(ctx, targetOwnerID, rule, now)
		if merr != nil {
			return merr
		}
		created := make([]*model.Todo, 0)
		for i := range matched {
			triggerKey := rule.ID + ":" + matched[i].TriggerKey
			reason, rerr := s.reminderSkipReason(ctx, rule, triggerKey, now)
			if rerr != nil {
				return rerr
			}
			if reason != "" || matched[i].Customer.OwnerID == "" {
				continue
			}
			todo, terr := s.reminderToTodoRow(ctx, rule, matched[i], now)
			if terr != nil {
				return terr
			}
			created = append(created, todo)
		}
		for i := range created {
			if err := s.todos.Create(ctx, created[i]); err != nil {
				return err
			}
		}
		createdCount = len(created)
		if createdCount == 0 {
			return nil // persistWhenNoChanges=false：没建就不回写
		}
		rule.GeneratedCount = len(matched)
		rule.LastRunBy = nil
		rule.LastRunAt = &now
		rule.LastMatchedCount = len(matched)
		rule.LastCreatedCount = createdCount
		rule.LastSkippedCount = len(matched) - createdCount
		rule.LastFailedCount = 0
		rule.LastError = nil
		rule.LastSkipReasons = nil
		return s.reminders.Update(ctx, rule)
	})
	if err != nil {
		return err
	}
	if createdCount > 0 {
		s.logInfo("提醒规则调度生成待办", "rule", rule.ID, "created", createdCount)
		// TODO D4：把「规则生成了待办」推给在线的负责人。负载只带定位字段，
		// 客户端收到后按需拉列表，事件本身不重复列表接口的形状。
		if s.events != nil {
			s.events.Publish(sse.Event{
				Type:    sse.EventTypeTodoCreated,
				OwnerID: targetOwnerID,
				TeamID:  rule.TeamID,
				Data: map[string]any{
					"ruleId":    rule.ID,
					"count":     createdCount,
					"source":    "reminder_rule",
					"createdAt": now.Format(time.RFC3339),
				},
			})
		}
	}
	return nil
}

// logInfo 是调度路径的日志出口：reminderWriteService 没有自带 logger，用默认的。
func (s *reminderWriteService) logInfo(msg string, args ...any) {
	slog.Info(msg, args...)
}

// Toggle 启用/停用。
//
// 对齐 Node POST /api/reminders/:id/toggle（routes/workspace.ts:1746-1761）：
// enabled 取反，status 同步；找不到/不可见 404「提醒不存在」（注意文案与其它端点不同）。
func (s *reminderWriteService) Toggle(ctx context.Context, actor *ctxs.Principal, id string) (*dto.ReminderResponse, error) {
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return nil, err
	}
	if !hasIamPermission(actor, "reminder.manage") {
		return nil, errs.ErrForbidden.WithMsg("当前账号没有维护提醒规则的权限")
	}
	var out *dto.ReminderResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		reminder, ferr := s.ownReminder(ctx, actor, id, "提醒不存在")
		if ferr != nil {
			return ferr
		}
		enabled := reminderEnabledVal(reminder.Enabled)
		reminder.Enabled = boolToIntPtr(!enabled)
		if err := s.reminders.Update(ctx, reminder); err != nil {
			return err
		}
		resp := reminderToResponse(reminder)
		out = &resp
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
