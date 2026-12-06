package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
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
		if !canSeeOwner(actor, deal.OwnerID, deal.TeamID) {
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
	if IsPlatformIdentity(actor) || actor.TeamID() == "" {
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
			if !IsPlatformIdentity(actor) && c.TeamID == actor.TeamID() {
				return nil, errs.ErrConflict.WithMsg(customerPublicReadonly)
			}
			return nil, errs.ErrNotFound.WithMsg(customerNotFoundMsg)
		}
		if !canSeeOwner(actor, c.OwnerID, c.TeamID) {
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
