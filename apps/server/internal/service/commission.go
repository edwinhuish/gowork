package service

import (
	"context"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/pkg/role"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// 本文件复刻 Node packages/backend/src/routes/commission.ts 的三个 GET 语义：
//
//   - canReviewCommission：具备 commission.manage 且作用域含 org_subtree / tenant ——
//     这类人（管理者 / 审核人）能跨人查看本团队数据，并可选归属人；
//   - canManageCommissionRules：仅需 commission.manage（能否增删改规则）；
//   - 归属人解析 resolveCommissionOwnerId 是三态的："all"（全团队）、具体 id、或 403。
//
// Node 的权限判定（auth.ts hasIamPermission / hasIamScope）分两条路：有自定义 IAM
// 权限时按权限码查数据范围；否则回落到 legacy 角色映射（iam-foundation.ts
// legacyPermissionScope）。Go 侧目前没有 dataScope 解析，因此对带自定义 IAM 权限的
// 身份一律收紧（判 false），这与 customer_scope.go 的既有做法一致。

// 提成相关的提示文案，与 Node 的 403 message 逐字一致。
const (
	commissionSalesRecordForbiddenMsg = "无权查看该人员的提成数据"
	commissionCalculationForbiddenMsg = "无权查看该人员的提成计算单"
)

// errCommissionForbidden 构造一条带指定文案的 403，文案要原样透传给前端。
func errCommissionForbidden(msg string) error {
	return errs.New(errs.ErrForbidden.Status, msg)
}

// CommissionService 是提成模块的业务入口。
type CommissionService interface {
	ListProducts(ctx context.Context, actor *ctxs.Principal) (dto.CommissionProductsResponse, error)
	ListSalesRecords(ctx context.Context, actor *ctxs.Principal, month, ownerID string) (dto.CommissionSalesRecordsResponse, error)
	ListCalculations(ctx context.Context, actor *ctxs.Principal, month, ownerID string) (dto.CommissionCalculationsResponse, error)
}

type commissionService struct {
	repo repository.CommissionRepository
}

// NewCommissionService 构造提成服务。
func NewCommissionService(repo repository.CommissionRepository) CommissionService {
	return &commissionService{repo: repo}
}

// canReviewCommission 复刻 canReviewCommission：commission.manage + org_subtree / tenant。
func canReviewCommission(actor *ctxs.Principal) bool {
	return commissionPermissionScope(actor, "org_subtree") ||
		commissionPermissionScope(actor, "tenant")
}

// canManageCommissionRules 复刻 canManageCommissionRules：只要 commission.manage。
func canManageCommissionRules(actor *ctxs.Principal) bool {
	return hasCommissionPermission(actor)
}

// hasCommissionPermission 复刻 hasIamPermission(user, "commission.manage") 的 legacy 部分：
// 只有 manager / admin 具备该权限（sales 没有，见 iam-foundation.ts 的权限集合）。
func hasCommissionPermission(actor *ctxs.Principal) bool {
	if actor == nil {
		return false
	}
	if actor.HasIamPermissions() {
		return false
	}
	switch actor.Role {
	case role.Manager, role.Admin:
		return true
	default:
		return false
	}
}

// commissionPermissionScope 复刻 hasIamScope 的 legacy 作用域：
// admin 具备全部范围；manager 对 commission.manage 得到 org_subtree（同时满足 tenant 判断
// 的语义由调用方按「org_subtree 或 tenant」放宽，与 Node 的 acceptedScopes 一列一致）。
func commissionPermissionScope(actor *ctxs.Principal, scope string) bool {
	if !hasCommissionPermission(actor) {
		return false
	}
	switch actor.Role {
	case role.Admin:
		return true
	case role.Manager:
		return scope == "org_subtree" || scope == "tenant"
	default:
		return false
	}
}

// commissionOwners 返回归属人下拉候选：审核人看到团队全部在职账号，其余人只有自己。
func (s *commissionService) commissionOwners(ctx context.Context, actor *ctxs.Principal) ([]dto.CommissionOwner, error) {
	if !canReviewCommission(actor) {
		return []dto.CommissionOwner{selfOwner(actor)}, nil
	}
	users, err := s.repo.ListActiveUsersByTeam(ctx, actor.TeamID())
	if err != nil {
		return nil, err
	}
	owners := make([]dto.CommissionOwner, 0, len(users))
	for _, u := range users {
		owners = append(owners, ownerOfUser(u))
	}
	return owners, nil
}

// resolveCommissionOwnerID 复刻三态解析：
//
//	审核人：请求为空或 "all" → ""（全团队）；否则必须是团队内某人，否则报 403；
//	非审核人：请求为空或本人 → 本人 id；否则 403。
func (s *commissionService) resolveCommissionOwnerID(
	ctx context.Context, actor *ctxs.Principal, requested, forbiddenMsg string,
) (string, error) {
	if canReviewCommission(actor) {
		if requested == "" || requested == "all" {
			return "", nil
		}
		ids, err := s.repo.TeamUserIDs(ctx, actor.TeamID())
		if err != nil {
			return "", err
		}
		for _, id := range ids {
			if id == requested {
				return requested, nil
			}
		}
		return "", errCommissionForbidden(forbiddenMsg)
	}
	if requested == "" || requested == actor.UserID {
		return actor.UserID, nil
	}
	return "", errCommissionForbidden(forbiddenMsg)
}

// ListProducts 处理 GET /api/commission/products。
func (s *commissionService) ListProducts(ctx context.Context, actor *ctxs.Principal) (dto.CommissionProductsResponse, error) {
	if actor == nil {
		return dto.CommissionProductsResponse{}, errs.ErrUnauthorized
	}
	products, err := s.repo.ListProductsByTeam(ctx, actor.TeamID())
	if err != nil {
		return dto.CommissionProductsResponse{}, err
	}
	productIDs := make([]string, 0, len(products))
	outProducts := make([]dto.CommissionProduct, 0, len(products))
	for _, p := range products {
		productIDs = append(productIDs, p.ID)
		outProducts = append(outProducts, productDTO(p))
	}
	rules, err := s.repo.ListRulesByProductIDs(ctx, productIDs)
	if err != nil {
		return dto.CommissionProductsResponse{}, err
	}
	owners, err := s.commissionOwners(ctx, actor)
	if err != nil {
		return dto.CommissionProductsResponse{}, err
	}
	outRules := make([]dto.CommissionRule, 0, len(rules))
	for _, r := range rules {
		outRules = append(outRules, ruleDTO(r))
	}
	return dto.CommissionProductsResponse{
		Products:       outProducts,
		Rules:          outRules,
		CanManage:      canManageCommissionRules(actor),
		CanSelectOwner: canReviewCommission(actor),
		Owners:         owners,
	}, nil
}

// ListSalesRecords 处理 GET /api/commission/sales-records。?month 缺省为当月。
func (s *commissionService) ListSalesRecords(
	ctx context.Context, actor *ctxs.Principal, month, ownerID string,
) (dto.CommissionSalesRecordsResponse, error) {
	if actor == nil {
		return dto.CommissionSalesRecordsResponse{}, errs.ErrUnauthorized
	}
	m := month
	if m == "" {
		m = time.Now().Format("2006-01")
	}
	scoped, err := s.resolveCommissionOwnerID(ctx, actor, ownerID, commissionSalesRecordForbiddenMsg)
	if err != nil {
		return dto.CommissionSalesRecordsResponse{}, err
	}
	records, err := s.repo.ListSalesRecordsByMonth(ctx, m)
	if err != nil {
		return dto.CommissionSalesRecordsResponse{}, err
	}
	owners, err := s.commissionOwners(ctx, actor)
	if err != nil {
		return dto.CommissionSalesRecordsResponse{}, err
	}
	allowed := make(map[string]bool, len(owners))
	for _, o := range owners {
		allowed[o.ID] = true
	}
	reviewer := canReviewCommission(actor)
	out := make([]dto.MonthlySalesRecord, 0, len(records))
	for _, r := range records {
		if !commissionRecordVisible(r.OwnerID, scoped, reviewer, actor.UserID, allowed) {
			continue
		}
		out = append(out, salesRecordDTO(r))
	}
	return dto.CommissionSalesRecordsResponse{
		Records:         out,
		Owners:          owners,
		CanSelectOwner:  reviewer,
		SelectedOwnerID: selectedOwnerValue(scoped),
	}, nil
}

// ListCalculations 处理 GET /api/commission/calculations。?month 缺省为当月。
func (s *commissionService) ListCalculations(
	ctx context.Context, actor *ctxs.Principal, month, ownerID string,
) (dto.CommissionCalculationsResponse, error) {
	if actor == nil {
		return dto.CommissionCalculationsResponse{}, errs.ErrUnauthorized
	}
	m := month
	if m == "" {
		m = time.Now().Format("2006-01")
	}
	scoped, err := s.resolveCommissionOwnerID(ctx, actor, ownerID, commissionCalculationForbiddenMsg)
	if err != nil {
		return dto.CommissionCalculationsResponse{}, err
	}
	calculations, err := s.repo.ListCalculationsByMonth(ctx, m)
	if err != nil {
		return dto.CommissionCalculationsResponse{}, err
	}
	owners, err := s.commissionOwners(ctx, actor)
	if err != nil {
		return dto.CommissionCalculationsResponse{}, err
	}
	allowed := make(map[string]bool, len(owners))
	for _, o := range owners {
		allowed[o.ID] = true
	}
	reviewer := canReviewCommission(actor)

	current := make([]dto.CommissionCalculation, 0, len(calculations))
	history := make([]dto.CommissionCalculation, 0)
	currentIDs := make([]string, 0, len(calculations))
	for _, c := range calculations {
		if !commissionRecordVisible(c.OwnerID, scoped, reviewer, actor.UserID, allowed) {
			continue
		}
		if c.IsCurrent == nil || *c.IsCurrent {
			current = append(current, calculationDTO(c))
			currentIDs = append(currentIDs, c.ID)
			continue
		}
		history = append(history, calculationDTO(c))
	}
	items, err := s.repo.ListItemsByCalculationIDs(ctx, currentIDs)
	if err != nil {
		return dto.CommissionCalculationsResponse{}, err
	}
	outItems := make([]dto.CommissionItem, 0, len(items))
	for _, i := range items {
		outItems = append(outItems, itemDTO(i))
	}
	return dto.CommissionCalculationsResponse{
		Calculations:        current,
		HistoryCalculations: history,
		Items:               outItems,
		CanReview:           reviewer,
		CanSelectOwner:      reviewer,
		Owners:              owners,
		SelectedOwnerID:     selectedOwnerValue(scoped),
	}, nil
}

// commissionRecordVisible 复刻 Node visibleSalesRecords 的过滤条件：
// 指定归属人时只看它；未指定时审核人看团队全集，非审核人只看本人。
func commissionRecordVisible(recordOwnerID, scoped string, reviewer bool, selfID string, allowed map[string]bool) bool {
	if scoped != "" {
		return recordOwnerID == scoped
	}
	if reviewer {
		return allowed[recordOwnerID]
	}
	return recordOwnerID == selfID
}

// selectedOwnerValue 把空串（全团队）还原成前端约定的 "all"。
func selectedOwnerValue(scoped string) string {
	if scoped == "" {
		return "all"
	}
	return scoped
}

// ---- 映射：model → dto（默认值逐条对齐 Node load* 的 `|| 默认值`） ----

func ownerOfUser(u model.User) dto.CommissionOwner {
	return dto.CommissionOwner{ID: u.ID, Name: u.Name, Email: u.Email, Role: u.Role, TeamID: u.TeamID}
}

func selfOwner(actor *ctxs.Principal) dto.CommissionOwner {
	return dto.CommissionOwner{ID: actor.UserID, Name: actor.Name, Email: actor.Email, Role: actor.Role}
}

func productDTO(p model.CommissionProduct) dto.CommissionProduct {
	return dto.CommissionProduct{
		ID:           p.ID,
		Name:         p.Name,
		Category:     derefOr(p.Category, ""),
		Model:        derefOr(p.Model, ""),
		Currency:     derefOr(p.Currency, "USD"),
		DefaultPrice: p.DefaultPrice,
		CostPrice:    p.CostPrice,
		Status:       derefOr(p.Status, "active"),
		Remark:       derefOr(p.Remark, ""),
		OwnerID:      p.OwnerID,
		TeamID:       p.TeamID,
		UpdatedAt:    formatJSONTime(p.UpdatedAt),
	}
}

func ruleDTO(r model.CommissionRule) dto.CommissionRule {
	enabled := true
	if r.Enabled != nil {
		enabled = *r.Enabled
	}
	return dto.CommissionRule{
		ID:              r.ID,
		ProductID:       r.ProductID,
		RuleType:        derefOr(r.RuleType, "none"),
		Rate:            r.Rate,
		FixedAmount:     r.FixedAmount,
		TierJSON:        derefOr(r.TierJSON, ""),
		GrossProfitRate: r.GrossProfitRate,
		EffectiveFrom:   derefOr(r.EffectiveFrom, ""),
		EffectiveTo:     derefOr(r.EffectiveTo, ""),
		Enabled:         enabled,
		Remark:          derefOr(r.Remark, ""),
		CreatedBy:       r.CreatedBy,
		CreatedAt:       formatJSONTime(r.CreatedAt),
	}
}

func salesRecordDTO(r model.MonthlySalesRecord) dto.MonthlySalesRecord {
	rate := r.ExchangeRate
	if rate == 0 {
		rate = 1
	}
	return dto.MonthlySalesRecord{
		ID:                 r.ID,
		Month:              r.MonthValue,
		OwnerID:            r.OwnerID,
		TeamID:             r.TeamID,
		CustomerID:         derefOr(r.CustomerID, ""),
		CustomerName:       derefOr(r.CustomerName, ""),
		DealID:             derefOr(r.DealID, ""),
		ProductID:          derefOr(r.ProductID, ""),
		ProductName:        derefOr(r.ProductName, ""),
		Quantity:           r.Quantity,
		UnitPrice:          r.UnitPrice,
		SalesAmount:        r.SalesAmount,
		Currency:           derefOr(r.Currency, "USD"),
		ExchangeRate:       rate,
		ExchangeRateDate:   derefOr(r.ExchangeRateDate, ""),
		ExchangeRateSource: derefOr(r.ExchangeRateSource, "pending"),
		SettlementCurrency: derefOr(r.SettlementCurrency, "CNY"),
		SettlementAmount:   r.SettlementAmount,
		BasisType:          derefOr(r.BasisType, "deal_amount"),
		BasisDate:          derefOr(r.BasisDate, ""),
		DealArchivedAt:     derefOr(r.DealArchivedAt, ""),
		SourceType:         derefOr(r.SourceType, "manual"),
		Status:             derefOr(r.Status, "draft"),
		Edited:             r.Edited,
		EditNote:           derefOr(r.EditNote, ""),
		LastEditedBy:       derefOr(r.LastEditedBy, ""),
		LastEditedAt:       formatOptionalTimeOrEmpty(r.LastEditedAt),
		CreatedAt:          formatJSONTime(r.CreatedAt),
		UpdatedAt:          formatJSONTime(r.UpdatedAt),
	}
}

func calculationDTO(c model.CommissionCalculation) dto.CommissionCalculation {
	isCurrent := true
	if c.IsCurrent != nil {
		isCurrent = *c.IsCurrent
	}
	return dto.CommissionCalculation{
		ID:               c.ID,
		Month:            c.MonthValue,
		OwnerID:          c.OwnerID,
		TeamID:           c.TeamID,
		SalesAmount:      c.SalesAmount,
		AutoCommission:   c.AutoCommission,
		ManualAdjustment: c.ManualAdjustment,
		FinalCommission:  c.FinalCommission,
		Status:           derefOr(c.Status, "pending"),
		Version:          c.VersionNo,
		IsCurrent:        isCurrent,
		CalculatedAt:     formatOptionalTimeOrEmpty(c.CalculatedAt),
		ReviewedBy:       derefOr(c.ReviewedBy, ""),
		ReviewedAt:       formatOptionalTimeOrEmpty(c.ReviewedAt),
		LockedBy:         derefOr(c.LockedBy, ""),
		LockedAt:         formatOptionalTimeOrEmpty(c.LockedAt),
		UnlockReason:     derefOr(c.UnlockReason, ""),
	}
}

func itemDTO(i model.CommissionItem) dto.CommissionItem {
	return dto.CommissionItem{
		ID:               i.ID,
		CalculationID:    i.CalculationID,
		RecordID:         derefOr(i.RecordID, ""),
		ProductID:        derefOr(i.ProductID, ""),
		ItemType:         derefOr(i.ItemType, "auto"),
		SourceType:       derefOr(i.SourceType, "auto"),
		RuleSnapshotJSON: derefOr(i.RuleSnapshotJSON, ""),
		SalesAmount:      i.SalesAmount,
		AutoAmount:       i.AutoAmount,
		ManualAmount:     i.ManualAmount,
		FinalAmount:      i.FinalAmount,
		Remark:           derefOr(i.Remark, ""),
		CreatedBy:        derefOr(i.CreatedBy, ""),
		CreatedAt:        formatJSONTime(i.CreatedAt),
	}
}

// derefOr 取指针值，nil 或空串时返回默认值（对应 Node 的 `x || 默认值`）。
func derefOr(p *string, def string) string {
	if p == nil || *p == "" {
		return def
	}
	return *p
}
