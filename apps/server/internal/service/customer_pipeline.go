package service

import (
	"sort"
	"time"

	"example.com/app/internal/model"
)

// 本文件移植 GoodJob 的 customerWithPipeline（packages/backend/src/server-core.ts:2445-2515）：
// 在客户原始行上补派生字段，供列表与详情共用。
//
// 本层不查库：关联数据由调用方一次性取好传入（T4 的 handler 负责编排），
// 这样派生逻辑可以脱离 MySQL 单独验证。
//
// 注意：CustomerView 直接嵌了 model.Customer，但**不要**拿它直接 json.Marshal——
// Grade 会遮蔽内嵌字段（有意），而 Lifecycle 与 LifecycleStatus 会同时出现。
// 对外形状由 T4 的 dto 显式映射，不依赖结构体反射。

// pipelineStageRank 是活跃商机的阶段优先级，数值越大越靠后。
// 不在表里的阶段按 0 处理，因此不会成为「最高阶段」。
var pipelineStageRank = map[string]int{
	"询盘":  1,
	"已联系": 2,
	"已报价": 3,
	"样品":  4,
	"谈判":  5,
	"成交":  6,
}

// 与 Node / 界面约定的固定文案，不要在多处各写一份。
const (
	noActiveDealStage     = "暂无活跃商机"
	unassignedOwner       = "未分配"
	unknownOperator       = "未知操作人"
	defaultActivityType   = "note"
	dealStageWon          = "成交"
	dealStageLost         = "丢单"
	customerLifecycleOpen = "open"
)

// CustomerGradeFromHealth 按健康分推算客户等级：≥85 A、≥70 B、≥55 C，其余 D。
func CustomerGradeFromHealth(health int) string {
	switch {
	case health >= 85:
		return "A"
	case health >= 70:
		return "B"
	case health >= 55:
		return "C"
	default:
		return "D"
	}
}

// CustomerRelations 是本次请求已取到的关联数据。
//
// Users 按 id 索引；其余按 customer_id 分组。分组时会按 createdAt 倒序稳定排序，
// 与 Node 的 localeCompare 倒序结果一致。
type CustomerRelations struct {
	Users       map[string]model.User
	Activities  map[string][]model.CustomerActivity
	Deals       map[string][]model.Deal
	Bindings    map[string]model.WhatsAppBinding
	Suggestions map[string][]model.CustomerIntelligenceSuggestion
}

// NewCustomerRelations 把仓储返回的平铺切片整理成按客户分组的索引。
//
// 传 nil 切片是合法输入（没有关联数据），返回的关系集各项为空 map。
func NewCustomerRelations(
	users []model.User,
	activities []model.CustomerActivity,
	deals []model.Deal,
	bindings []model.WhatsAppBinding,
	suggestions []model.CustomerIntelligenceSuggestion,
) CustomerRelations {
	rel := CustomerRelations{
		Users:       make(map[string]model.User, len(users)),
		Activities:  make(map[string][]model.CustomerActivity),
		Deals:       make(map[string][]model.Deal),
		Bindings:    make(map[string]model.WhatsAppBinding),
		Suggestions: make(map[string][]model.CustomerIntelligenceSuggestion),
	}
	for _, user := range users {
		rel.Users[user.ID] = user
	}
	for _, activity := range activities {
		rel.Activities[activity.CustomerID] = append(rel.Activities[activity.CustomerID], activity)
	}
	for _, deal := range deals {
		rel.Deals[deal.CustomerID] = append(rel.Deals[deal.CustomerID], deal)
	}
	for _, binding := range bindings {
		// customer_id 在库里有唯一索引，重复时保留先到的一条即可。
		if _, exists := rel.Bindings[binding.CustomerID]; !exists {
			rel.Bindings[binding.CustomerID] = binding
		}
	}
	for _, suggestion := range suggestions {
		rel.Suggestions[suggestion.CustomerID] = append(rel.Suggestions[suggestion.CustomerID], suggestion)
	}
	// 仓储已按倒序查回，但分组后顺序依赖入参；这里再排一次，避免调用方换个查询就静默改变输出。
	for id, list := range rel.Activities {
		rel.Activities[id] = sortByCreatedAtDesc(list, func(a model.CustomerActivity) time.Time { return a.CreatedAt })
	}
	for id, list := range rel.Suggestions {
		rel.Suggestions[id] = sortByCreatedAtDesc(list, func(s model.CustomerIntelligenceSuggestion) time.Time { return s.CreatedAt })
	}
	return rel
}

// sortByCreatedAtDesc 稳定地按创建时间倒序；时间相同保持入参顺序（对齐 V8 的稳定排序）。
func sortByCreatedAtDesc[T any](list []T, created func(T) time.Time) []T {
	sort.SliceStable(list, func(i, j int) bool { return created(list[i]).After(created(list[j])) })
	return list
}

// CustomerActivityView 是追加了操作人姓名的跟进记录。
type CustomerActivityView struct {
	ID           string
	CustomerID   string
	Type         string
	Content      string
	OperatorID   string
	OperatorName string
	NextReminder string
	CreatedAt    string
	// UpdatedAt / EditedBy 为 nil 表示「从未编辑过」。
	// Node 对这两项是 `|| undefined`，空值直接省略；不要退化成空串，
	// 否则界面会显示一个空署名。
	UpdatedAt *string
	EditedBy  *string
}

// CustomerView 是客户 + 派生字段。字段名保持 Go 习惯，JSON 形状由 T4 的 dto 决定。
type CustomerView struct {
	model.Customer

	WhatsappPhone     string
	OwnerName         string
	PreviousOwnerName string
	ReleasedByName    string
	Activities        []CustomerActivityView
	LastActivityAt    string

	// Grade 有意遮蔽 model.Customer.Grade：库里为空时按健康分推算。
	Grade                    string
	LifecycleStatus          string
	HasWonDeal               bool
	WonDealCount             int
	WonDealAmount            float64
	LastWonAt                string
	PipelineStage            string
	PipelineAmount           float64
	ActiveDealCount          int
	PendingIntelligence      []model.CustomerIntelligenceSuggestion
	PendingIntelligenceCount int
}

// BuildCustomerViews 对每个客户组装派生字段，顺序保持不变。
func BuildCustomerViews(customers []model.Customer, rel CustomerRelations) []CustomerView {
	out := make([]CustomerView, 0, len(customers))
	for i := range customers {
		out = append(out, buildCustomerView(&customers[i], rel))
	}
	return out
}

func buildCustomerView(customer *model.Customer, rel CustomerRelations) CustomerView {
	activities := rel.Activities[customer.ID]
	activeDeals, wonDeals := splitDeals(rel.Deals[customer.ID])
	pending := pendingSuggestionsFor(customer, rel.Suggestions[customer.ID])

	return CustomerView{
		Customer:                 *customer,
		WhatsappPhone:            whatsappPhone(customer, rel.Bindings[customer.ID]),
		OwnerName:                userName(rel.Users, customer.OwnerID, unassignedOwner),
		PreviousOwnerName:        userName(rel.Users, customer.PreviousOwnerID, ""),
		ReleasedByName:           userName(rel.Users, customer.ReleasedBy, ""),
		Activities:               activityViews(activities, rel.Users),
		LastActivityAt:           firstActivityAt(activities),
		Grade:                    effectiveGrade(customer),
		LifecycleStatus:          effectiveLifecycle(customer),
		HasWonDeal:               customer.Lifecycle == "won",
		WonDealCount:             len(wonDeals),
		WonDealAmount:            sumDealAmount(wonDeals),
		LastWonAt:                lastWonAt(customer, wonDeals),
		PipelineStage:            highestStage(activeDeals),
		PipelineAmount:           sumDealAmount(activeDeals),
		ActiveDealCount:          len(activeDeals),
		PendingIntelligence:      pending,
		PendingIntelligenceCount: len(pending),
	}
}

// whatsappPhone：客户自己登记的号码优先，缺失时用 WhatsApp 绑定的来电号码兜底。
func whatsappPhone(customer *model.Customer, binding model.WhatsAppBinding) string {
	if customer.Whatsapp != "" {
		return customer.Whatsapp
	}
	return binding.PhoneNumber
}

// userName 按 id 查姓名；查不到（或姓名为空）时用 fallback。
// Node 里 owner 用「未分配」，其余为空串。
func userName(users map[string]model.User, id, fallback string) string {
	if user, ok := users[id]; ok && user.Name != "" {
		return user.Name
	}
	return fallback
}

// activityViews 给每条跟进记录补操作人姓名，并对空值做与 Node 相同的兜底。
func activityViews(activities []model.CustomerActivity, users map[string]model.User) []CustomerActivityView {
	out := make([]CustomerActivityView, 0, len(activities))
	for _, activity := range activities {
		view := CustomerActivityView{
			ID:           activity.ID,
			CustomerID:   activity.CustomerID,
			Type:         defaultIfEmpty(activity.Type, defaultActivityType),
			Content:      activity.Content,
			OperatorID:   activity.OperatorID,
			OperatorName: userName(users, activity.OperatorID, unknownOperator),
			NextReminder: activity.NextReminder,
			CreatedAt:    formatJSONTime(activity.CreatedAt),
		}
		if activity.UpdatedAt != nil {
			s := formatJSONTime(*activity.UpdatedAt)
			view.UpdatedAt = &s
		}
		if activity.EditedBy != "" {
			s := activity.EditedBy
			view.EditedBy = &s
		}
		out = append(out, view)
	}
	return out
}

func defaultIfEmpty(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func firstActivityAt(activities []model.CustomerActivity) string {
	if len(activities) == 0 {
		return ""
	}
	return formatJSONTime(activities[0].CreatedAt)
}

// effectiveGrade：库里已有 A/B/C/D 就用库里的，否则按健康分推算。
func effectiveGrade(customer *model.Customer) string {
	if customer.Grade != "" {
		return customer.Grade
	}
	return CustomerGradeFromHealth(customer.Health)
}

// effectiveLifecycle：空值视为 "open"。
func effectiveLifecycle(customer *model.Customer) string {
	if customer.Lifecycle != "" {
		return customer.Lifecycle
	}
	return customerLifecycleOpen
}

// splitDeals 把商机分成「活跃」与「成交」两组。
//
// 活跃 = 未归档 且 阶段不是「丢单」「成交」；成交只按键名判定，不看归档位
// （Node 的 wonDeals 同样没有 archivedAt 条件）。
func splitDeals(deals []model.Deal) (active, won []model.Deal) {
	for _, deal := range deals {
		if deal.Stage == dealStageWon {
			won = append(won, deal)
			continue
		}
		if deal.ArchivedAt != nil || deal.Stage == dealStageLost {
			continue
		}
		active = append(active, deal)
	}
	return active, won
}

func sumDealAmount(deals []model.Deal) float64 {
	var sum float64
	for _, deal := range deals {
		sum += deal.Amount
	}
	return sum
}

// highestStage 取活跃商机里优先级最高的阶段；没有可识别阶段时给固定文案。
func highestStage(active []model.Deal) string {
	best, bestRank := "", 0
	for _, deal := range active {
		if rank := pipelineStageRank[deal.Stage]; rank > bestRank {
			best, bestRank = deal.Stage, rank
		}
	}
	if best == "" {
		return noActiveDealStage
	}
	return best
}

// lastWonAt：客户自身 wonAt 优先；否则取成交商机 closedAt / stageChangedAt 的最大值。
func lastWonAt(customer *model.Customer, wonDeals []model.Deal) string {
	if customer.WonAt != nil {
		return formatJSONTime(*customer.WonAt)
	}
	var latest *time.Time
	for _, deal := range wonDeals {
		at := deal.ClosedAt
		if at == nil {
			at = deal.StageChangedAt
		}
		if at == nil {
			continue
		}
		if latest == nil || at.After(*latest) {
			latest = at
		}
	}
	if latest == nil {
		return ""
	}
	return formatJSONTime(*latest)
}

// pendingSuggestionsFor 保留属于该客户、且团队与归属人都对得上的待处理建议。
//
// 仓储已按 customer_id + suggestion_status = pending 查过，这里重复判 team/owner 是
// 照抄 Node 的四条件过滤：它能挡住「客户换过归属人但旧建议还挂着」的历史数据。
func pendingSuggestionsFor(customer *model.Customer, suggestions []model.CustomerIntelligenceSuggestion) []model.CustomerIntelligenceSuggestion {
	out := make([]model.CustomerIntelligenceSuggestion, 0, len(suggestions))
	for _, suggestion := range suggestions {
		if suggestion.TeamID != customer.TeamID ||
			suggestion.OwnerID != customer.OwnerID ||
			suggestion.CustomerID != customer.ID ||
			suggestion.Status != "pending" {
			continue
		}
		out = append(out, suggestion)
	}
	return out
}

// formatJSONTime 输出与 JS `Date.prototype.toISOString()` 同形的 UTC 时间：
// 毫秒精度、以 Z 结尾。前端直接用 new Date(...) 解析，格式必须能被它接受。
func formatJSONTime(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}
