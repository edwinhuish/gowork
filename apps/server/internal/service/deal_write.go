package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/authz"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/pkg/role"
	"example.com/app/internal/server/ctxs"
)

// 商机写端点（契约 6b.2，Node routes/deals.ts:170-306）。
// 本文件只放 POST /api/deals 与 PATCH /api/deals/{id}；列表在 deal.go。

// dealCurrencyRE 是 currency 的合法形状（Node z.string().regex(/^[A-Z]{3}$/)）。
var dealCurrencyRE = regexp.MustCompile(`^[A-Z]{3}$`)

// dealNotFoundMsg 与 Node 的 404 文案一致。
const dealNotFoundMsg = "商机不存在"

// Create 新建商机。可见性走 findWritableCustomer；派生字段（product 汇总、金额、
// 归属）都在这里算；落库与事件在同一事务。
func (s *dealService) Create(ctx context.Context, actor *ctxs.Principal, req dto.DealCreateRequest) (*dto.DealCreateResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}

	// recommendationId 当前透传忽略：商机建议引擎（dismiss/link-deal）属批次⑥，
	// Node 的 404/409 分支与 linkRecommendationToDeal 届时再补。
	_ = req.RecommendationID

	now := time.Now().UTC()
	rawItems := req.Items
	items := normalizeDealWriteItems(req.Product, req.Quantity, req.UnitPrice, req.Items)
	amount, err := dealWriteAmount(req.Amount, req.Quantity, req.UnitPrice, rawItems)
	if err != nil {
		return nil, err
	}
	currency := "USD"
	if req.Currency != nil {
		currency = strings.TrimSpace(*req.Currency)
		if !dealCurrencyRE.MatchString(currency) {
			return nil, errs.BadRequest("currency 格式无效")
		}
	}

	var out *dto.DealCreateResponse
	err = s.txs.Transaction(ctx, func(ctx context.Context) error {
		customer, err := s.findCustomerForDeal(ctx, actor, req.CustomerID)
		if err != nil {
			return err
		}
		deal := &model.Deal{
			ID:         fmt.Sprintf("d_%d_%s", now.UnixMilli(), randomSuffix6()),
			CustomerID: customer.ID,
			Title:      req.Title,
			Stage:      dealStageInquiry(),
			Product:    dealProductSummary(items),
			Quantity:   dealQuantitySum(items),
			UnitPrice:  dealUnitPriceOf(items),
			ItemsJSON:  encodeDealItems(items),
			Amount:     amount,
			Currency:   currency,
			AmountType: "estimate",
			OwnerID:    customer.OwnerID,
			TeamID:     customer.TeamID,

			NextAction:      req.NextAction,
			NextActionAt:    req.NextActionAt,
			ExpectedCloseAt: req.ExpectedCloseAt,
			StageChangedAt:  &now,
			UpdatedAt:       now,
		}
		if req.PackagingPlanID != nil {
			deal.PackagingPlanID = strings.TrimSpace(*req.PackagingPlanID)
		}
		if err := s.deals.Create(ctx, deal); err != nil {
			return err
		}
		if err := s.deals.CreateEvent(ctx, &model.DealEvent{
			ID:           fmt.Sprintf("de_%d_%s", now.UnixMilli(), randomSuffix6()),
			DealID:       deal.ID,
			Type:         "created",
			Content:      fmt.Sprintf("创建商机并关联客户 %s", customer.Company),
			OperatorID:   actor.UserID,
			ToStage:      ptrS(dealStageInquiry()),
			NextAction:   ptrS(deal.NextAction),
			NextActionAt: ptrS(deal.NextActionAt),
			CreatedAt:    now,
		}); err != nil {
			return err
		}
		out = &dto.DealCreateResponse{Deal: dealToResponse(deal)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Update 编辑商机（PATCH）。校验顺序对齐 Node：404 → 400 已归档 → 客户可写（新客户也查）
// → 全量更新 → 有变化才建 updated 事件。
func (s *dealService) Update(ctx context.Context, actor *ctxs.Principal, id string, req dto.DealUpdateRequest) (*dto.DealUpdateResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}

	var out *dto.DealUpdateResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		deal, err := s.deals.GetByID(ctx, id)
		if err != nil {
			return errs.ErrNotFound.WithMsg(dealNotFoundMsg)
		}
		if !authz.CanSeeOwner(actor, deal.OwnerID, deal.TeamID) {
			return errs.ErrNotFound.WithMsg(dealNotFoundMsg)
		}
		if deal.ArchivedAt != nil {
			return errs.BadRequest("已归档商机不能编辑")
		}
		if err := s.ensureDealCustomerWritable(ctx, actor, deal.CustomerID); err != nil {
			return err
		}
		customer, err := s.findCustomerForDeal(ctx, actor, req.CustomerID)
		if err != nil {
			return err
		}

		items := normalizeDealWriteItems(req.Product, req.Quantity, req.UnitPrice, req.Items)
		amount, err := dealWriteAmount(req.Amount, req.Quantity, req.UnitPrice, req.Items)
		if err != nil {
			return err
		}
		currency := "USD"
		if req.Currency != nil {
			currency = strings.TrimSpace(*req.Currency)
			if !dealCurrencyRE.MatchString(currency) {
				return errs.BadRequest("currency 格式无效")
			}
		}

		beforeCustomerID := deal.CustomerID
		beforeAmount := deal.Amount
		beforeCurrency := deal.Currency
		beforeNextAction := deal.NextAction
		beforeNextActionAt := deal.NextActionAt

		deal.CustomerID = customer.ID
		deal.Title = req.Title
		deal.Product = dealProductSummary(items)
		deal.Quantity = dealQuantitySum(items)
		deal.UnitPrice = dealUnitPriceOf(items)
		deal.ItemsJSON = encodeDealItems(items)
		deal.Amount = amount
		deal.Currency = currency
		deal.OwnerID = customer.OwnerID
		deal.TeamID = customer.TeamID
		deal.NextAction = req.NextAction
		deal.NextActionAt = req.NextActionAt
		deal.ExpectedCloseAt = req.ExpectedCloseAt
		// packagingPlanId 只有明确传了才改；undefined 表示这次编辑没动它（Node deals.ts:288）。
		if req.PackagingPlanID != nil {
			deal.PackagingPlanID = strings.TrimSpace(*req.PackagingPlanID)
		}
		deal.UpdatedAt = time.Now().UTC()

		if err := s.deals.Update(ctx, deal); err != nil {
			return err
		}

		if changes := dealUpdateChanges(deal, customer.Company,
			beforeCustomerID, beforeAmount, beforeCurrency, beforeNextAction, beforeNextActionAt); changes != "" {
			if err := s.deals.CreateEvent(ctx, &model.DealEvent{
				ID:           fmt.Sprintf("de_%d_%s", deal.UpdatedAt.UnixMilli(), randomSuffix6()),
				DealID:       deal.ID,
				Type:         "updated",
				Content:      changes,
				OperatorID:   actor.UserID,
				NextAction:   ptrS(deal.NextAction),
				NextActionAt: ptrS(deal.NextActionAt),
				CreatedAt:    deal.UpdatedAt,
			}); err != nil {
				return err
			}
		}

		out = &dto.DealUpdateResponse{Deal: dealToResponse(deal)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ---- 写端点内部工具 ----

// findCustomerForDeal 复用客户域的可写校验口径（404/409 文案一致）。
// dealService 单独注入 CustomerRepository，不 import customerService。
func (s *dealService) findCustomerForDeal(ctx context.Context, actor *ctxs.Principal, id string) (*model.Customer, error) {
	team, err := s.dealTeamCustomers(ctx, actor)
	if err != nil {
		return nil, err
	}
	return findWritableCustomerIn(actor, team, id)
}

// dealTeamCustomers 取当前身份团队的全部客户（与 customerService.teamCustomers 同口径）。
func (s *dealService) dealTeamCustomers(ctx context.Context, actor *ctxs.Principal) ([]model.Customer, error) {
	if authz.IsPlatformIdentity(actor) || actor.TeamID() == "" {
		return nil, nil
	}
	list, err := s.customers.ListByTeam(ctx, actor.TeamID())
	if err != nil {
		return nil, fmt.Errorf("查询团队客户: %w", err)
	}
	return list, nil
}

// ensureDealCustomerWritable 校验商机当前客户仍可写（编辑换客户前的门槛）。
func (s *dealService) ensureDealCustomerWritable(ctx context.Context, actor *ctxs.Principal, customerID string) error {
	_, err := s.findCustomerForDeal(ctx, actor, customerID)
	return err
}

// findWritableCustomerIn 是 findWritableCustomer 的纯函数版：在给定客户全集里
// 做「存在 → 非公池（或公池跨团队 404）→ canSeeOwner」三段校验。
// 客户域与商机域共用同一口径；错误文案与 Node server-core.ts:1588-1616 一致。
func findWritableCustomerIn(actor *ctxs.Principal, team []model.Customer, id string) (*model.Customer, error) {
	for i := range team {
		if team[i].ID != id {
			continue
		}
		c := &team[i]
		if IsPublicCustomer(c) {
			if !authz.IsPlatformIdentity(actor) && c.TeamID == actor.TeamID() {
				return nil, errs.ErrConflict.WithMsg(customerPublicReadonly)
			}
			return nil, errs.ErrNotFound.WithMsg(customerNotFoundMsg)
		}
		if !authz.CanSeeOwner(actor, c.OwnerID, c.TeamID) {
			return nil, errs.ErrNotFound.WithMsg(customerNotFoundMsg)
		}
		return c, nil
	}
	return nil, errs.ErrNotFound.WithMsg(customerNotFoundMsg)
}

// normalizeDealWriteItems 对齐 Node 的 normalizedDealItems（deals.ts:63-75）：
// items 有值用 items，否则用单条 product/quantity/unitPrice；逐项 trim、
// 缺 id 补 deal_item_<ts>_<序号>。
func normalizeDealWriteItems(product string, quantity *int, unitPrice *float64, items []dto.DealItemInput) []dto.DealItemInput {
	if len(items) == 0 {
		q := 0.0
		if quantity != nil {
			q = float64(*quantity)
		}
		p := 0.0
		if unitPrice != nil {
			p = *unitPrice
		}
		items = []dto.DealItemInput{{
			Product:   product,
			Quantity:  q,
			UnitPrice: p,
		}}
	}
	now := time.Now().UTC().UnixMilli()
	out := make([]dto.DealItemInput, 0, len(items))
	for i, it := range items {
		id := strings.TrimSpace(it.ID)
		if id == "" {
			id = fmt.Sprintf("deal_item_%d_%d", now, i+1)
		}
		out = append(out, dto.DealItemInput{
			ID:        id,
			ProductID: strings.TrimSpace(it.ProductID),
			Product:   strings.TrimSpace(it.Product),
			Model:     strings.TrimSpace(it.Model),
			Quantity:  math.Max(it.Quantity, 0),
			UnitPrice: math.Max(it.UnitPrice, 0),
		})
	}
	return out
}

// dealWriteAmount 对齐 calculatedDealAmount（deals.ts:77-81）：
// 请求里带 items → round2(Σ q*p)；否则提交了 amount → round2(amount)；否则 round2(q*p)。
// 兜底分支的 q/p 是 body 顶层的 quantity/unitPrice。
func dealWriteAmount(amount *float64, quantity *int, unitPrice *float64, rawItems []dto.DealItemInput) (float64, error) {
	if len(rawItems) > 0 {
		sum := 0.0
		for _, it := range rawItems {
			sum += it.Quantity * it.UnitPrice
		}
		return roundMoney(sum), nil
	}
	if amount != nil {
		return roundMoney(*amount), nil
	}
	q := 0.0
	if quantity != nil {
		q = float64(*quantity)
	}
	p := 0.0
	if unitPrice != nil {
		p = *unitPrice
	}
	return roundMoney(q * p), nil
}

// dealQuantitySum 对齐 Node 的 quantity = items.reduce(Σ quantity)。
func dealQuantitySum(items []dto.DealItemInput) int {
	sum := 0
	for _, it := range items {
		sum += int(it.Quantity)
	}
	return sum
}

// dealUnitPriceOf 对齐 Node 的 unitPrice = items.length === 1 ? items[0].unitPrice : 0。
func dealUnitPriceOf(items []dto.DealItemInput) float64 {
	if len(items) == 1 {
		return items[0].UnitPrice
	}
	return 0
}

// dealProductSummary 对齐 Node server-core.ts:3858-3862：product 去重保序；
// ≤2 个 join「、」；>2 个取前 2 名加「 等 N 项」；整体截 200。
func dealProductSummary(items []dto.DealItemInput) string {
	seen := map[string]struct{}{}
	names := make([]string, 0, len(items))
	for _, it := range items {
		name := strings.TrimSpace(it.Product)
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		names = append(names, name)
	}
	var summary string
	if len(names) <= 2 {
		summary = strings.Join(names, "、")
	} else {
		summary = fmt.Sprintf("%s 等 %d 项", strings.Join(names[:2], "、"), len(names))
	}
	// Node 是按 UTF-16 code unit slice(0,200)，Go 无等价简写；实际数据远短于 200，
	// 这里按 rune 截断并在注释登记差异（批次⑦核对）。
	if runes := []rune(summary); len(runes) > 200 {
		summary = string(runes[:200])
	}
	return summary
}

// encodeDealItems 把 items 序列化进 items_json（读路径 decodeDealItems 的逆操作）。
func encodeDealItems(items []dto.DealItemInput) string {
	raw := make([]rawDealItem, 0, len(items))
	for _, it := range items {
		raw = append(raw, rawDealItem{
			ID:        it.ID,
			ProductID: it.ProductID,
			Product:   it.Product,
			Model:     it.Model,
			Quantity:  int(it.Quantity),
			UnitPrice: it.UnitPrice,
		})
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return "[]"
	}
	return string(b)
}

// roundMoney 对齐 Node 的 Math.round(x*100)/100。
func roundMoney(v float64) float64 {
	return math.Round(v*100) / 100
}

// dealUpdateChanges 对齐 Node 的 changes 数组（deals.ts:289-293）：
// 三段文案按顺序 join「；」，全空返回空串（不建事件）。
func dealUpdateChanges(deal *model.Deal, customerCompany string,
	beforeCustomerID string, beforeAmount float64, beforeCurrency string,
	beforeNextAction string, beforeNextActionAt string) string {
	parts := make([]string, 0, 3)
	if beforeCustomerID != deal.CustomerID {
		parts = append(parts, fmt.Sprintf("客户改为 %s", customerCompany))
	}
	if beforeAmount != deal.Amount || beforeCurrency != deal.Currency {
		parts = append(parts, fmt.Sprintf("金额更新为 %s %s", deal.Currency, formatMoney(deal.Amount)))
	}
	if beforeNextAction != deal.NextAction || beforeNextActionAt != deal.NextActionAt {
		parts = append(parts, fmt.Sprintf("下一动作更新为“%s”（%s）", deal.NextAction, deal.NextActionAt))
	}
	return strings.Join(parts, "；")
}

// formatMoney 商机金额的展示口径。Node 直接用 JS 数字模板（12.5 → "12.5"、12 → "12"），
// Go 的 strconv.FormatFloat(f, 'g', -1, 64) 与之同形。
func formatMoney(v float64) string {
	return strconv.FormatFloat(v, 'g', -1, 64)
}

// ---- 阶段流转（PATCH /:id/stage）与丢单（POST /:id/lost） ----

// dealActiveStages 是前 6 个活跃阶段（Node 的 dealStages.slice(0, 6)）；
// 「成交」「丢单」是终态，不在推进序列里。
var dealActiveStages = [6]string{"询盘", "已联系", "已报价", "样品", "谈判", "成交"}

// dealStageIndex 返回活跃阶段下标，不在前 6 个里返回 -1。
func dealStageIndex(stage string) int {
	for i, s := range dealActiveStages {
		if s == stage {
			return i
		}
	}
	return -1
}

// dealEventTypeForStage 对齐 Node deals.ts:83-89 的阶段事件类型。
func dealEventTypeForStage(stage string) string {
	switch stage {
	case "已报价":
		return "quote"
	case "样品":
		return "sample"
	case "谈判":
		return "negotiation"
	case "成交":
		return "won"
	default:
		return "stage"
	}
}

// dealHasStageOverride 复刻 hasIamScope(user, "deal.stage.override", ["org_subtree","tenant"])
// （auth.ts:256-267 + iam-foundation.ts）：
//   - 带 IAM 快照：看快照里该权限的 scope 是否含 org_subtree/tenant；
//   - 带了快照但没有该权限、或 super_admin 无快照 → false（收紧）；
//   - legacy：admin 全放行；manager 因 deal.stage.override 在 managerExtraPermissions
//     里（scopeModes=[org_subtree,tenant]）得到 org_subtree → 放行；sales 不在两个集合里 → 拒绝。
func dealHasStageOverride(actor *ctxs.Principal) bool {
	if actor == nil || actor.User == nil {
		return false
	}
	if actor.HasIamPermissions() {
		scopes := actor.User.IamPermissions["deal.stage.override"]
		for _, s := range scopes {
			if s == "org_subtree" || s == "tenant" {
				return true
			}
		}
		return false
	}
	switch actor.Role {
	case role.Admin:
		return true
	case role.Manager:
		return true
	default:
		return false
	}
}

// Stage 推进商机阶段（Node deals.ts:345-448）。校验顺序：
// 404 → 客户可写 → 400 已归档 → 400 终态/丢单 → 400 同阶段 →
// 跨阶段需 override+原因 → 回退需原因 → 报价起需预计成交日期 → 成交需依据。
// 成交时同步客户（lifecycle/wonAt/wonByDealId）并落 won 事件。
// Node 的 recordAcquisitionOutcomeFeedback / ensureOrderForWonDeal 拆 F 不实现。
func (s *dealService) Stage(ctx context.Context, actor *ctxs.Principal, id string, req dto.DealStageRequest) (*dto.DealStageResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}

	var out *dto.DealStageResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		deal, err := s.deals.GetByID(ctx, id)
		if err != nil {
			return errs.ErrNotFound.WithMsg(dealNotFoundMsg)
		}
		if !authz.CanSeeOwner(actor, deal.OwnerID, deal.TeamID) {
			return errs.ErrNotFound.WithMsg(dealNotFoundMsg)
		}
		if err := s.ensureDealCustomerWritable(ctx, actor, deal.CustomerID); err != nil {
			return err
		}
		if deal.ArchivedAt != nil {
			return errs.BadRequest("已归档商机不能推进阶段")
		}
		if deal.Stage == "成交" || deal.Stage == "丢单" || req.Stage == "丢单" {
			return errs.BadRequest("关闭商机不能继续推进；丢单请使用丢单复盘")
		}

		fromIndex := dealStageIndex(deal.Stage)
		toIndex := dealStageIndex(req.Stage)
		distance := toIndex - fromIndex
		canOverride := dealHasStageOverride(actor)
		if distance == 0 {
			return errs.BadRequest("请选择不同的目标阶段")
		}
		if absInt(distance) > 1 && (!canOverride || strings.TrimSpace(req.TransitionReason) == "") {
			return errs.BadRequest("默认只能相邻推进；具备跨阶段权限的人员跳阶段必须填写原因")
		}
		if distance < 0 && strings.TrimSpace(req.TransitionReason) == "" {
			return errs.BadRequest("阶段回退必须填写原因")
		}
		if toIndex >= 2 && strings.TrimSpace(req.ExpectedCloseAt) == "" {
			return errs.BadRequest("进入已报价及后续阶段必须填写预计成交日期")
		}
		if req.Stage == "成交" && strings.TrimSpace(req.WonReason) == "" {
			return errs.BadRequest("确认成交必须填写客户确认依据")
		}

		fromStage := deal.Stage
		now := time.Now().UTC()
		deal.Stage = req.Stage
		deal.StageChangedAt = &now
		deal.NextAction = req.NextAction
		deal.NextActionAt = req.NextActionAt
		if strings.TrimSpace(req.ExpectedCloseAt) != "" {
			deal.ExpectedCloseAt = req.ExpectedCloseAt
		}
		if toIndex >= 2 {
			deal.AmountType = "quoted"
		}
		isWon := req.Stage == "成交"
		if isWon {
			deal.AmountType = "won"
			deal.ClosedAt = &now
			deal.WonReason = req.WonReason
		}
		if err := s.deals.Update(ctx, deal); err != nil {
			return err
		}

		content := req.Result
		if reason := strings.TrimSpace(req.TransitionReason); reason != "" {
			content += fmt.Sprintf("；变更原因：%s", reason)
		}
		if won := strings.TrimSpace(req.WonReason); won != "" {
			content += fmt.Sprintf("；成交依据：%s", won)
		}
		if err := s.deals.CreateEvent(ctx, &model.DealEvent{
			ID:           fmt.Sprintf("de_%d_%s", now.UnixMilli(), randomSuffix6()),
			DealID:       deal.ID,
			Type:         dealEventTypeForStage(req.Stage),
			Content:      content,
			OperatorID:   actor.UserID,
			FromStage:    ptrS(fromStage),
			ToStage:      ptrS(req.Stage),
			NextAction:   ptrS(deal.NextAction),
			NextActionAt: ptrS(deal.NextActionAt),
			CreatedAt:    now,
		}); err != nil {
			return err
		}

		// 成交同步客户：lifecycle=won、wonAt/wonByDealId 只在为空时补（Node ||=）。
		// Node 缺客户时静默跳过（if customer），这里同样不报错。
		var customerView *dto.CustomerResponse
		if customer, err := s.dealCustomerByTeam(ctx, deal.CustomerID, deal.TeamID); err == nil && customer != nil {
			if isWon {
				customer.Lifecycle = "won"
				if customer.WonAt == nil {
					customer.WonAt = &now
				}
				if customer.WonByDealID == "" {
					customer.WonByDealID = deal.ID
				}
				if err := s.customers.Update(ctx, customer); err != nil {
					return err
				}
			}
		}
		// 响应里的 customer 是完整派生视图（Node customerWithPipeline），缺客户时为 null。
		if customer, err := s.dealCustomerByTeam(ctx, deal.CustomerID, deal.TeamID); err == nil && customer != nil {
			view, err := s.buildCustomerView(ctx, customer)
			if err != nil {
				return err
			}
			customerView = view
		}

		out = &dto.DealStageResponse{Deal: dealToResponse(deal), Customer: customerView}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Lost 标记丢单（Node deals.ts:630-681）。丢单不需要 override，也不动客户。
// recordAcquisitionOutcomeFeedback 拆 F 不实现。
func (s *dealService) Lost(ctx context.Context, actor *ctxs.Principal, id string, req dto.DealLostRequest) (*dto.DealLostResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}

	var out *dto.DealLostResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		deal, err := s.deals.GetByID(ctx, id)
		if err != nil {
			return errs.ErrNotFound.WithMsg(dealNotFoundMsg)
		}
		if !authz.CanSeeOwner(actor, deal.OwnerID, deal.TeamID) {
			return errs.ErrNotFound.WithMsg(dealNotFoundMsg)
		}
		if deal.ArchivedAt != nil {
			return errs.BadRequest("已归档商机不能重复丢单")
		}
		if deal.Stage == "成交" {
			return errs.BadRequest("成交商机请归档，不能标记丢单")
		}

		fromStage := deal.Stage
		now := time.Now().UTC()
		revisit := strings.TrimSpace(req.RevisitAt)
		deal.Stage = "丢单"
		deal.StageChangedAt = &now
		deal.ClosedAt = &now
		deal.LostReasonCategory = req.Category
		deal.LostReason = req.Reason
		deal.RevisitAt = revisit
		if revisit != "" {
			deal.NextAction = "按复访日期重新评估需求"
			deal.NextActionAt = revisit
		} else {
			deal.NextAction = "完成丢单复盘"
			deal.NextActionAt = ""
		}
		if err := s.deals.Update(ctx, deal); err != nil {
			return err
		}

		content := fmt.Sprintf("%s：%s", req.Category, req.Reason)
		if revisit != "" {
			content += fmt.Sprintf("；计划 %s 复访", revisit)
		}
		if err := s.deals.CreateEvent(ctx, &model.DealEvent{
			ID:           fmt.Sprintf("de_%d_%s", now.UnixMilli(), randomSuffix6()),
			DealID:       deal.ID,
			Type:         "lost",
			Content:      content,
			OperatorID:   actor.UserID,
			FromStage:    ptrS(fromStage),
			ToStage:      ptrS("丢单"),
			NextAction:   ptrS(deal.NextAction),
			NextActionAt: ptrS(deal.NextActionAt),
			CreatedAt:    now,
		}); err != nil {
			return err
		}

		out = &dto.DealLostResponse{Deal: dealToResponse(deal)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// dealCustomerByTeam 按 id+team 双条件取客户（对齐 Node 的 find 条件），查不到返回 nil。
func (s *dealService) dealCustomerByTeam(ctx context.Context, id, teamID string) (*model.Customer, error) {
	customer, err := s.customers.GetByID(ctx, id)
	if err != nil || customer.TeamID != teamID {
		return nil, fmt.Errorf("客户不存在")
	}
	return customer, nil
}

// buildCustomerView 组装单个客户的完整派生视图（Node customerWithPipeline 的等价物）。
func (s *dealService) buildCustomerView(ctx context.Context, customer *model.Customer) (*dto.CustomerResponse, error) {
	activities, err := s.customers.ActivitiesByCustomer(ctx, []string{customer.ID})
	if err != nil {
		return nil, err
	}
	deals, err := s.customers.DealsByCustomer(ctx, []string{customer.ID})
	if err != nil {
		return nil, err
	}
	bindings, err := s.customers.WhatsAppBindingsByCustomer(ctx, []string{customer.ID})
	if err != nil {
		return nil, err
	}
	suggestions, err := s.customers.PendingSuggestionsByCustomer(ctx, []string{customer.ID})
	if err != nil {
		return nil, err
	}
	users, err := s.users.ListByIDs(ctx, ownerIDsOf([]model.Customer{*customer}, activities))
	if err != nil {
		return nil, fmt.Errorf("查询相关账号: %w", err)
	}
	rel := NewCustomerRelations(users, activities, deals, bindings, suggestions)
	views := BuildCustomerViews([]model.Customer{*customer}, rel)
	return ptr(customerResponse(&views[0])), nil
}

// absInt 小工具：阶段距离取绝对值。
func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// dealScoped 按可见性取一条商机（404 口径统一：不存在与不可见同文案）。
func (s *dealService) dealScoped(ctx context.Context, actor *ctxs.Principal, id string) (*model.Deal, error) {
	deal, err := s.deals.GetByID(ctx, id)
	if err != nil {
		return nil, errs.ErrNotFound.WithMsg(dealNotFoundMsg)
	}
	if !authz.CanSeeOwner(actor, deal.OwnerID, deal.TeamID) {
		return nil, errs.ErrNotFound.WithMsg(dealNotFoundMsg)
	}
	return deal, nil
}

// Archive 归档成交商机（Node deals.ts:486-509）：只有成交可以归档；
// 只改 archivedAt 并记 archived 事件，阶段与关联数据不动。
func (s *dealService) Archive(ctx context.Context, actor *ctxs.Principal, id string) (*dto.DealActionResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	var out *dto.DealActionResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		deal, err := s.dealScoped(ctx, actor, id)
		if err != nil {
			return err
		}
		if deal.Stage != "成交" {
			return errs.BadRequest("只有成交商机可以归档")
		}
		now := time.Now().UTC()
		deal.ArchivedAt = &now
		deal.UpdatedAt = now
		if err := s.deals.Update(ctx, deal); err != nil {
			return err
		}
		if err := s.deals.CreateEvent(ctx, &model.DealEvent{
			ID:           fmt.Sprintf("de_%d_%s", now.UnixMilli(), randomSuffix6()),
			DealID:       deal.ID,
			Type:         "archived",
			Content:      "成交商机已归档",
			OperatorID:   actor.UserID,
			FromStage:    ptrS(deal.Stage),
			ToStage:      ptrS(deal.Stage),
			NextAction:   ptrS(deal.NextAction),
			NextActionAt: ptrS(deal.NextActionAt),
			CreatedAt:    now,
		}); err != nil {
			return err
		}
		out = &dto.DealActionResponse{Deal: dealToResponse(deal)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Restore 恢复归档商机（Node deals.ts:513-539）：只取消归档标记，
// 阶段保持不变（仍是成交/丢单），佣金/客户状态/报表口径一律不动。
func (s *dealService) Restore(ctx context.Context, actor *ctxs.Principal, id string) (*dto.DealActionResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	var out *dto.DealActionResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		deal, err := s.dealScoped(ctx, actor, id)
		if err != nil {
			return err
		}
		if deal.ArchivedAt == nil {
			return errs.BadRequest("该商机不在归档状态")
		}
		now := time.Now().UTC()
		deal.ArchivedAt = nil
		deal.UpdatedAt = now
		if err := s.deals.Update(ctx, deal); err != nil {
			return err
		}
		if err := s.deals.CreateEvent(ctx, &model.DealEvent{
			ID:           fmt.Sprintf("de_%d_%s", now.UnixMilli(), randomSuffix6()),
			DealID:       deal.ID,
			Type:         "restored",
			Content:      "归档商机已恢复（仅取消归档，阶段与关联数据未变更）",
			OperatorID:   actor.UserID,
			FromStage:    ptrS(deal.Stage),
			ToStage:      ptrS(deal.Stage),
			NextAction:   ptrS(deal.NextAction),
			NextActionAt: ptrS(deal.NextActionAt),
			CreatedAt:    now,
		}); err != nil {
			return err
		}
		out = &dto.DealActionResponse{Deal: dealToResponse(deal)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Duplicate 复制商机（Node deals.ts:542-599）：明细重发新 id、标题加（副本）截 200、
// 阶段回询盘、amountType=estimate、终态字段清空；归档商机不能复制。
func (s *dealService) Duplicate(ctx context.Context, actor *ctxs.Principal, id string) (*dto.DealActionResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	var out *dto.DealActionResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		deal, err := s.dealScoped(ctx, actor, id)
		if err != nil {
			return err
		}
		if deal.ArchivedAt != nil {
			return errs.BadRequest("已归档商机不能复制，请先在关闭商机列表恢复")
		}
		if err := s.ensureDealCustomerWritable(ctx, actor, deal.CustomerID); err != nil {
			return err
		}
		now := time.Now().UTC()
		// 明细：有 items 用 items；否则用主字段拼一条。id 全部重发（独立记录）。
		var items []dto.DealItemInput
		if err := json.Unmarshal([]byte(deal.ItemsJSON), &items); err != nil || len(items) == 0 {
			items = []dto.DealItemInput{{
				Product:   deal.Product,
				Quantity:  float64(deal.Quantity),
				UnitPrice: deal.UnitPrice,
			}}
		}
		for i := range items {
			items[i].ID = fmt.Sprintf("deal_item_%d_%d", now.UnixMilli(), i+1)
		}

		copyDeal := *deal
		copyDeal.ID = fmt.Sprintf("d_%d_%s", now.UnixMilli(), randomSuffix6())
		copyDeal.Title = truncateRunes(deal.Title+"（副本）", 200)
		copyDeal.Stage = dealStageInquiry()
		copyDeal.Product = dealProductSummary(items)
		copyDeal.Quantity = dealQuantitySum(items)
		copyDeal.UnitPrice = dealUnitPriceOf(items)
		copyDeal.ItemsJSON = encodeDealItems(items)
		copyDeal.AmountType = "estimate"
		if copyDeal.NextAction == "" {
			copyDeal.NextAction = "跟进商机"
		}
		if copyDeal.NextActionAt == "" {
			copyDeal.NextActionAt = now.Format("2006-01-02")
		}
		copyDeal.StageChangedAt = &now
		copyDeal.ClosedAt = nil
		copyDeal.WonReason = ""
		copyDeal.LostReason = ""
		copyDeal.LostReasonCategory = ""
		copyDeal.RevisitAt = ""
		copyDeal.ArchivedAt = nil
		copyDeal.UpdatedAt = now
		if err := s.deals.Create(ctx, &copyDeal); err != nil {
			return err
		}
		if err := s.deals.CreateEvent(ctx, &model.DealEvent{
			ID:           fmt.Sprintf("de_%d_%s", now.UnixMilli(), randomSuffix6()),
			DealID:       copyDeal.ID,
			Type:         "created",
			Content:      fmt.Sprintf("复制自商机「%s」，从询盘重新开始；原商机的时间线与单据不随复制", deal.Title),
			OperatorID:   actor.UserID,
			ToStage:      ptrS(dealStageInquiry()),
			NextAction:   ptrS(copyDeal.NextAction),
			NextActionAt: ptrS(copyDeal.NextActionAt),
			CreatedAt:    now,
		}); err != nil {
			return err
		}
		out = &dto.DealActionResponse{Deal: dealToResponse(&copyDeal)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ClosedList 关闭商机列表（Node deals.ts:768-801）：成交+丢单，keyword/status/stage/month
// 过滤、按 closedAt||archivedAt 倒序分页，counts 基于过滤后的全集。
// keyword 匹配标题/产品/客户公司/客户国家/丢单分类（需客户信息，走团队客户列表）。
func (s *dealService) ClosedList(ctx context.Context, actor *ctxs.Principal, q dto.DealClosedQuery) (*dto.DealClosedListResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	all, err := s.deals.ListByTeam(ctx, actor.TeamID())
	if err != nil {
		return nil, fmt.Errorf("读取商机列表: %w", err)
	}
	// keyword 需要客户公司/国家：一次取团队客户建索引。
	customerIndex := map[string]model.Customer{}
	if q.Keyword != "" {
		team, err := s.dealTeamCustomers(ctx, actor)
		if err != nil {
			return nil, err
		}
		for i := range team {
			customerIndex[team[i].ID] = team[i]
		}
	}

	filtered := make([]model.Deal, 0, len(all))
	won, lost, revisit, archived := 0, 0, 0, 0
	for i := range all {
		d := &all[i]
		if !authz.CanSeeOwner(actor, d.OwnerID, d.TeamID) {
			continue
		}
		if d.Stage != "成交" && d.Stage != "丢单" {
			continue
		}
		if q.Status != "" && q.Status != "all" && d.Stage != q.Status &&
			!(q.Status == "archived" && d.ArchivedAt != nil) {
			continue
		}
		if q.Stage != "" && q.Stage != "all" && d.Stage != q.Stage {
			continue
		}
		if q.Keyword != "" {
			c := customerIndex[d.CustomerID]
			text := strings.ToLower(d.Title + " " + d.Product + " " + c.Company + " " + c.Country + " " + d.LostReasonCategory)
			if !strings.Contains(text, strings.ToLower(q.Keyword)) {
				continue
			}
		}
		monthKey := ""
		if d.ClosedAt != nil {
			monthKey = d.ClosedAt.Format("2006-01")
		} else if d.ArchivedAt != nil {
			monthKey = d.ArchivedAt.Format("2006-01")
		}
		if q.Month != "" && monthKey != q.Month {
			continue
		}
		filtered = append(filtered, *d)
		switch d.Stage {
		case "成交":
			won++
		case "丢单":
			lost++
			if d.RevisitAt != "" {
				revisit++
			}
		}
		if d.ArchivedAt != nil {
			archived++
		}
	}
	// 倒序：closedAt || archivedAt。
	sort.Slice(filtered, func(i, j int) bool {
		return closedKeyOf(&filtered[i]) > closedKeyOf(&filtered[j])
	})

	page := q.Page
	if page < 1 {
		page = 1
	}
	pageSize := q.PageSize
	if pageSize < 5 {
		pageSize = 5
	}
	if pageSize > 50 {
		pageSize = 50
	}
	start := (page - 1) * pageSize
	end := start + pageSize
	if start > len(filtered) {
		start = len(filtered)
	}
	if end > len(filtered) {
		end = len(filtered)
	}
	items := make([]dto.DealResponse, 0, end-start)
	for i := start; i < end; i++ {
		items = append(items, dealToResponse(&filtered[i]))
	}
	return &dto.DealClosedListResponse{
		Deals:    items,
		Total:    len(filtered),
		Page:     page,
		PageSize: pageSize,
		Counts: dto.DealClosedCounts{
			Won: won, Lost: lost, Revisit: revisit, Archived: archived,
		},
	}, nil
}

// closedKeyOf 排序键：closedAt || archivedAt，RFC3339 字符串比较（对齐 Node localeCompare）。
func closedKeyOf(d *model.Deal) string {
	if d.ClosedAt != nil {
		return d.ClosedAt.UTC().Format(time.RFC3339Nano)
	}
	if d.ArchivedAt != nil {
		return d.ArchivedAt.UTC().Format(time.RFC3339Nano)
	}
	return ""
}

// truncateRunes 按 rune 截断（标题（副本）上限 200）。
func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// Delete 删除商机（Node deals.ts:602-628）。校验：404 → 有关联单据 400
// （列出前 3 份的「type 编号」）；级联删除事件流与挂在该商机上的待办；
// quote_history 在本库无对应表（登记差异），removed 里不含 quoteHistory。
func (s *dealService) Delete(ctx context.Context, actor *ctxs.Principal, id string) (*dto.DealDeleteResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	var out *dto.DealDeleteResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		deal, err := s.dealScoped(ctx, actor, id)
		if err != nil {
			return err
		}
		docs, err := s.deals.TradeDocumentsByDeal(ctx, deal.ID)
		if err != nil {
			return err
		}
		if len(docs) > 0 {
			labels := make([]string, 0, 3)
			for i := 0; i < len(docs) && i < 3; i++ {
				labels = append(labels, docs[i].DocType+" "+docs[i].DocNumber)
			}
			more := ""
			if len(docs) > 3 {
				more = " 等"
			}
			return errs.BadRequest(fmt.Sprintf(
				"该商机关联了 %d 份单据（%s%s），请先处理关联单据再删除商机",
				len(docs), strings.Join(labels, "、"), more))
		}
		if err := s.deals.DeleteEventsByDeal(ctx, deal.ID); err != nil {
			return err
		}
		todos, err := s.deals.DeleteTodosByDeal(ctx, deal.ID)
		if err != nil {
			return err
		}
		if err := s.deals.Delete(ctx, deal.ID); err != nil {
			return err
		}
		out = &dto.DealDeleteResponse{
			OK: true,
			Removed: dto.DealRemovedCounts{
				Events: 0, Todos: int(todos), QuoteHistory: 0,
			},
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// SetPackagingPlan 关联/解除包装方案（Node deals.ts:310-343）。planId 空串=解除；
// 有值时查方案库——本库无包装方案库，恒 503「包装方案库不可用」（与 Node 仓储缺失同口径）；
// 关联值变化才记 updated 事件。
func (s *dealService) SetPackagingPlan(ctx context.Context, actor *ctxs.Principal, id string, req dto.DealPackagingPlanRequest) (*dto.DealActionResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	var out *dto.DealActionResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		deal, err := s.dealScoped(ctx, actor, id)
		if err != nil {
			return err
		}
		if deal.ArchivedAt != nil {
			return errs.BadRequest("已归档商机不能编辑")
		}
		if err := s.ensureDealCustomerWritable(ctx, actor, deal.CustomerID); err != nil {
			return err
		}
		planID := strings.TrimSpace(req.PlanID)
		planName := ""
		if planID != "" {
			planName, err = s.deals.GetPackagingPlan(ctx, actor.TeamID(), planID)
			if err != nil {
				return err // 503 包装方案库不可用（本库无方案库）
			}
		}
		previous := deal.PackagingPlanID
		deal.PackagingPlanID = planID
		if previous != planID {
			now := time.Now().UTC()
			deal.UpdatedAt = now
			if err := s.deals.Update(ctx, deal); err != nil {
				return err
			}
			content := "解除包装方案关联"
			if planID != "" {
				content = fmt.Sprintf("关联包装方案「%s」", planName)
			}
			if err := s.deals.CreateEvent(ctx, &model.DealEvent{
				ID:           fmt.Sprintf("de_%d_%s", now.UnixMilli(), randomSuffix6()),
				DealID:       deal.ID,
				Type:         "updated",
				Content:      content,
				OperatorID:   actor.UserID,
				NextAction:   ptrS(deal.NextAction),
				NextActionAt: ptrS(deal.NextActionAt),
				CreatedAt:    now,
			}); err != nil {
				return err
			}
		}
		out = &dto.DealActionResponse{Deal: dealToResponse(deal)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// GenerateCustoms 报关资料预生成（Node deals.ts:804-837，只读）。优先取关联的
// PI/CI（approved/exported 优先，再按 updatedAt 倒序取第一份），无单据回退商机资料。
// 报关单据模型的完整生成逻辑（generateCustomsDocumentFromDeal）属单据域，这里给
// 商机侧骨架：404 校验 + 客户 + 来源标注，customsDocument 以派生字段摘要返回。
func (s *dealService) GenerateCustoms(ctx context.Context, actor *ctxs.Principal, id string) (*dto.DealCustomsResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	deal, err := s.dealScoped(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	customer, err := s.dealCustomerByTeam(ctx, deal.CustomerID, actor.TeamID())
	if err != nil {
		return nil, errs.ErrNotFound.WithMsg("请先关联客户")
	}

	docs, err := s.deals.TradeDocumentsByDeal(ctx, deal.ID)
	if err != nil {
		return nil, err
	}
	// PI/CI 过滤 + approved/exported 优先 + updatedAt 倒序（Node 同口径）。
	var best *model.TradeDocument
	for i := range docs {
		d := &docs[i]
		if d.DocType != "PI" && d.DocType != "CI" {
			continue
		}
		if best == nil {
			best = d
			continue
		}
		bestApproved := docApproved(best)
		dApproved := docApproved(d)
		if dApproved != bestApproved {
			if dApproved {
				best = d
			}
			continue
		}
		if docUpdated(d) > docUpdated(best) { // RFC3339 字符串比较 = 时间倒序
			best = d
		}
	}

	source := dto.DealCustomsSource{Type: "deal", Label: "商机资料（未找到关联 PI/CI）"}
	if best != nil {
		source = dto.DealCustomsSource{
			Type:  "trade_document",
			Label: fmt.Sprintf("%s · %s", best.DocType, best.DocNumber),
		}
	}

	customerView, err := s.buildCustomerView(ctx, customer)
	if err != nil {
		return nil, err
	}
	// 报关要素摘要：与 Node generateCustomsDocumentFromDeal 的取数口径一致
	// （客户公司/国家、商机标题/产品/数量/金额、币种、关联单据编号）。
	amount := fmt.Sprintf("%.2f", deal.Amount)
	customs := map[string]any{
		"customer":    customer.Company,
		"country":     customer.Country,
		"dealTitle":   deal.Title,
		"product":     deal.Product,
		"quantity":    deal.Quantity,
		"amount":      amount,
		"currency":    deal.Currency,
		"sourceDoc":   source.Label,
		"generatedAt": time.Now().UTC().Format(time.RFC3339),
	}
	return &dto.DealCustomsResponse{
		CustomsDocument: customs,
		Customer:        customerView,
		Deal:            dealToResponse(deal),
		Source:          source,
	}, nil
}

// docApproved 单据是否已审批/已导出。
func docApproved(d *model.TradeDocument) bool {
	return d.Status != nil && (*d.Status == "approved" || *d.Status == "exported")
}

// docUpdated 排序键：updated_at 的 RFC3339（零值用空串沉底）。
func docUpdated(d *model.TradeDocument) string {
	if d.UpdatedAt == nil {
		return ""
	}
	return d.UpdatedAt.UTC().Format(time.RFC3339Nano)
}

// ---- 进展记录（POST /:id/events）与胜率（GET /:id/win-probability） ----

// AddEvent 记录商机进展（Node deals.ts:450-484）。校验：404 → 客户可写 →
// 400 已归档；更新 nextAction/nextActionAt；payment 类型 content 加财务核销后缀；
// 事件 fromStage=toStage=当前阶段（记录进展不推进阶段）。
func (s *dealService) AddEvent(ctx context.Context, actor *ctxs.Principal, id string, req dto.DealEventCreateRequest) (*dto.DealEventCreateResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}

	var out *dto.DealEventCreateResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		deal, err := s.deals.GetByID(ctx, id)
		if err != nil {
			return errs.ErrNotFound.WithMsg(dealNotFoundMsg)
		}
		if !authz.CanSeeOwner(actor, deal.OwnerID, deal.TeamID) {
			return errs.ErrNotFound.WithMsg(dealNotFoundMsg)
		}
		if err := s.ensureDealCustomerWritable(ctx, actor, deal.CustomerID); err != nil {
			return err
		}
		if deal.ArchivedAt != nil {
			return errs.BadRequest("已归档商机不能记录新进展")
		}

		now := time.Now().UTC()
		deal.NextAction = req.NextAction
		deal.NextActionAt = req.NextActionAt
		deal.UpdatedAt = now
		if err := s.deals.Update(ctx, deal); err != nil {
			return err
		}

		content := req.Content
		if req.Type == "payment" {
			content += "（销售记录，未经财务核销）"
		}
		event := &model.DealEvent{
			ID:           fmt.Sprintf("de_%d_%s", now.UnixMilli(), randomSuffix6()),
			DealID:       deal.ID,
			Type:         req.Type,
			Content:      content,
			OperatorID:   actor.UserID,
			FromStage:    ptrS(deal.Stage),
			ToStage:      ptrS(deal.Stage),
			NextAction:   ptrS(deal.NextAction),
			NextActionAt: ptrS(deal.NextActionAt),
			CreatedAt:    now,
		}
		if err := s.deals.CreateEvent(ctx, event); err != nil {
			return err
		}

		out = &dto.DealEventCreateResponse{
			Deal:  dealToResponse(deal),
			Event: dealEventToResponse(event, map[string]string{actor.UserID: actor.User.Name}),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Stage 胜率五因子（deals.ts:691-734）：
// 阶段基准分 / 客户历史成交率 / 近 7 天跟进次数×20 / 金额与已成交均价比值 / 当前阶段停留天数。
var dealStageScores = map[string]int{
	"询盘": 5, "已联系": 15, "已报价": 30, "样品": 50, "谈判": 75, "成交": 100, "丢单": 0,
}

// WinProbability 胜率评估（Node deals.ts:683-775）：只读端点，不写库。
// 可见性 404；五个因子加权 0.35/0.20/0.20/0.10/0.15，总分夹 [1,99]。
func (s *dealService) WinProbability(ctx context.Context, actor *ctxs.Principal, id string) (*dto.DealWinProbabilityResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}

	deal, err := s.deals.GetByID(ctx, id)
	if err != nil {
		return nil, errs.ErrNotFound.WithMsg(dealNotFoundMsg)
	}
	if !authz.CanSeeOwner(actor, deal.OwnerID, deal.TeamID) {
		return nil, errs.ErrNotFound.WithMsg(dealNotFoundMsg)
	}

	// 该商机的全部事件（按 createdAt 升序——Node localeCompare）。
	events, err := s.deals.EventsByDeal(ctx, []string{deal.ID})
	if err != nil {
		return nil, fmt.Errorf("读取商机事件: %w", err)
	}
	// 同客户其它商机的成交/丢单计数（Factor 2）。
	allDeals, err := s.deals.ListByTeam(ctx, deal.TeamID)
	if err != nil {
		return nil, fmt.Errorf("读取商机列表: %w", err)
	}

	// Factor 1: 阶段进展。
	stageScore, ok := dealStageScores[deal.Stage]
	if !ok {
		stageScore = 10
	}

	// Factor 2: 客户历史成交率（排除当前商机）。
	wonCount, lostCount := 0, 0
	for i := range allDeals {
		d := &allDeals[i]
		if d.CustomerID != deal.CustomerID || d.ID == deal.ID {
			continue
		}
		switch d.Stage {
		case "成交":
			wonCount++
		case "丢单":
			lostCount++
		}
	}
	totalClosed := wonCount + lostCount
	customerWinRate := 50
	if totalClosed > 0 {
		customerWinRate = int(math.Round(float64(wonCount) / float64(totalClosed) * 100))
	}
	customerScore := 50
	if totalClosed > 0 {
		customerScore = customerWinRate
	}

	// Factor 3: 近 7 天跟进次数 ×20，封顶 100。
	now := time.Now().UTC()
	sevenDaysAgo := now.Add(-7 * 24 * time.Hour)
	recentCount := 0
	for i := range events {
		if events[i].CreatedAt.After(sevenDaysAgo) {
			recentCount++
		}
	}
	followUpScore := recentCount * 20
	if followUpScore > 100 {
		followUpScore = 100
	}

	// Factor 4: 金额与同币种已成交均价的比值（0.5-2.0 → 80，0.3-3.0 → 60，否则 30）。
	wonSum, wonN := 0.0, 0
	for i := range allDeals {
		d := &allDeals[i]
		if d.Stage == "成交" && d.Currency == deal.Currency {
			wonSum += d.Amount
			wonN++
		}
	}
	amountScore := 50
	amountDesc := "无参考数据"
	var avgWonAmount float64
	if wonN > 0 {
		avgWonAmount = wonSum / float64(wonN)
	}
	if avgWonAmount > 0 {
		ratio := deal.Amount / avgWonAmount
		switch {
		case ratio >= 0.5 && ratio <= 2.0:
			amountScore = 80
		case ratio >= 0.3 && ratio <= 3.0:
			amountScore = 60
		default:
			amountScore = 30
		}
		amountDesc = fmt.Sprintf("%s %s vs 均价 %s", deal.Currency, formatMoney(deal.Amount), formatMoney(math.Round(avgWonAmount)))
	}

	// Factor 5: 阶段动能（停留天数越短越好；100-5×days，夹 [10,100]）。
	stageChanged := firstTime(deal.StageChangedAt, now)
	daysInStage := int(math.Floor(now.Sub(stageChanged).Hours() / 24))
	momentumScore := 100 - daysInStage*5
	if momentumScore < 10 {
		momentumScore = 10
	}
	if momentumScore > 100 {
		momentumScore = 100
	}

	winProbability := math.Round(
		float64(stageScore)*0.35 +
			float64(customerScore)*0.20 +
			float64(followUpScore)*0.20 +
			float64(amountScore)*0.10 +
			float64(momentumScore)*0.15)
	if winProbability < 1 {
		winProbability = 1
	}
	if winProbability > 99 {
		winProbability = 99
	}

	// 建议文案（顺序对齐 Node）。
	advice := []string{}
	switch {
	case stageScore >= 75:
		advice = append(advice, "商机已进入谈判阶段，建议尽快确认合同条款并安排签约。")
	case stageScore >= 50:
		advice = append(advice, "已进入样品阶段，建议在48小时内跟进客户反馈并准备报价确认。")
	case stageScore >= 30:
		advice = append(advice, "已完成报价，建议主动跟进客户反馈，避免报价超期。")
	default:
		advice = append(advice, "商机处于早期阶段，建议尽快建立联系并了解客户需求。")
	}
	if followUpScore < 40 {
		advice = append(advice, "近期跟进频率偏低，建议本周至少完成2次有效跟进。")
	}
	if customerScore >= 70 {
		advice = append(advice, "该客户历史成交率高，建议加大投入力度。")
	} else if customerScore < 30 && totalClosed > 0 {
		advice = append(advice, "该客户历史成交率偏低，建议谨慎评估投入。")
	}
	if daysInStage > 14 {
		advice = append(advice, fmt.Sprintf("当前阶段已停留%d天，建议推动进入下一阶段。", daysInStage))
	}

	customerDesc := "无历史数据 · 50%"
	if totalClosed > 0 {
		customerDesc = fmt.Sprintf("%d胜%d负 · %d%%", wonCount, lostCount, customerWinRate)
	}
	followDesc := fmt.Sprintf("近7天%d次跟进", recentCount)
	momentumDesc := fmt.Sprintf("当前阶段停留%d天", daysInStage)

	return &dto.DealWinProbabilityResponse{
		WinProbability: int(winProbability),
		Factors: []dto.DealWinProbabilityFactor{
			{Name: "阶段进展", Score: stageScore, Description: fmt.Sprintf("%s阶段 · 基准%d%%", deal.Stage, stageScore)},
			{Name: "客户成交率", Score: customerScore, Description: customerDesc},
			{Name: "跟进频率", Score: followUpScore, Description: followDesc},
			{Name: "金额合理度", Score: amountScore, Description: amountDesc},
			{Name: "阶段动能", Score: momentumScore, Description: momentumDesc},
		},
		Advice:   strings.Join(advice, ""),
		IsClosed: deal.Stage == "成交" || deal.Stage == "丢单",
	}, nil
}
