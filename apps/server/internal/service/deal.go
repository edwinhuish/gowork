package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/authz"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// DealService 负责商机列表：取团队全集 → canSeeOwner 过滤 → 取这些商机的事件（补 operatorName）→ 映射 dto。
//
// 对齐 GoodJob GET /api/deals（packages/backend/src/routes/deals.ts:208-220）：
//
//	scoped = deals.filter(authz.CanSeeOwner(user, d.ownerId, d.teamId))
//	events = dealEvents.filter(e => ids.has(e.dealId)).sort(createdAt desc)
//	         .map(e => ({...e, operatorName: users[e.operatorId]?.name || "未知操作人"}))
//
// deals 本身不排序（Node 原样返回），这里同样保持库序。
type DealService interface {
	// List 返回当前身份可见的商机与它们的事件流。
	List(ctx context.Context, actor *ctxs.Principal) ([]dto.DealResponse, []dto.DealEventResponse, error)
	// Create 新建商机（契约 6b.2）。
	Create(ctx context.Context, actor *ctxs.Principal, req dto.DealCreateRequest) (*dto.DealCreateResponse, error)
	// Update 编辑商机（契约 6b.2）。
	Update(ctx context.Context, actor *ctxs.Principal, id string, req dto.DealUpdateRequest) (*dto.DealUpdateResponse, error)
	// Stage 推进商机阶段（契约 6b.3）。
	Stage(ctx context.Context, actor *ctxs.Principal, id string, req dto.DealStageRequest) (*dto.DealStageResponse, error)
	// Lost 标记丢单（契约 6b.3）。
	Lost(ctx context.Context, actor *ctxs.Principal, id string, req dto.DealLostRequest) (*dto.DealLostResponse, error)
	// AddEvent 记录商机进展（契约 6b.4）。
	AddEvent(ctx context.Context, actor *ctxs.Principal, id string, req dto.DealEventCreateRequest) (*dto.DealEventCreateResponse, error)
	// WinProbability 胜率评估（契约 6b.4）。
	WinProbability(ctx context.Context, actor *ctxs.Principal, id string) (*dto.DealWinProbabilityResponse, error)
	// Archive 归档成交商机（契约 6b.5）。
	Archive(ctx context.Context, actor *ctxs.Principal, id string) (*dto.DealActionResponse, error)
	// Restore 恢复归档商机（契约 6b.5）。
	Restore(ctx context.Context, actor *ctxs.Principal, id string) (*dto.DealActionResponse, error)
	// Duplicate 复制商机（契约 6b.5）。
	Duplicate(ctx context.Context, actor *ctxs.Principal, id string) (*dto.DealActionResponse, error)
	// ClosedList 关闭商机列表（契约 6b.5）。
	ClosedList(ctx context.Context, actor *ctxs.Principal, q dto.DealClosedQuery) (*dto.DealClosedListResponse, error)
	// Delete 删除商机（契约 6b.6）；有关联单据 400，级联清事件与待办。
	Delete(ctx context.Context, actor *ctxs.Principal, id string) (*dto.DealDeleteResponse, error)
	// SetPackagingPlan 关联/解除包装方案（契约 6b.7）。
	SetPackagingPlan(ctx context.Context, actor *ctxs.Principal, id string, req dto.DealPackagingPlanRequest) (*dto.DealActionResponse, error)
	// GenerateCustoms 报关资料预生成（契约 6b.7，只读）。
	GenerateCustoms(ctx context.Context, actor *ctxs.Principal, id string) (*dto.DealCustomsResponse, error)
}

type dealService struct {
	deals     repository.DealRepository
	users     repository.UserRepository
	customers repository.CustomerRepository
	txs       repository.TxManager
}

// NewDealService 构造商机服务。customers 供写端点复用客户可写校验；
// txs 供写端点包事务（单表也包，见规范第 3 节）。
func NewDealService(deals repository.DealRepository, users repository.UserRepository,
	customers repository.CustomerRepository, txs repository.TxManager) DealService {
	return &dealService{deals: deals, users: users, customers: customers, txs: txs}
}

func (s *dealService) List(ctx context.Context, actor *ctxs.Principal) ([]dto.DealResponse, []dto.DealEventResponse, error) {
	emptyDeals := []dto.DealResponse{}
	emptyEvents := []dto.DealEventResponse{}
	if actor == nil || authz.IsPlatformIdentity(actor) {
		return emptyDeals, emptyEvents, nil
	}
	teamID := actor.TeamID()
	if teamID == "" {
		return emptyDeals, emptyEvents, nil
	}

	all, err := s.deals.ListByTeam(ctx, teamID)
	if err != nil {
		return nil, nil, fmt.Errorf("读取商机列表: %w", err)
	}

	visible := make([]model.Deal, 0, len(all))
	ids := make([]string, 0, len(all))
	for i := range all {
		d := &all[i]
		if !authz.CanSeeOwner(actor, d.OwnerID, d.TeamID) {
			continue
		}
		visible = append(visible, *d)
		ids = append(ids, d.ID)
	}

	events, err := s.deals.EventsByDeal(ctx, ids)
	if err != nil {
		return nil, nil, fmt.Errorf("读取商机事件: %w", err)
	}

	// 事件操作人姓名：一次批量取用户，失败不阻断（姓名回退「未知操作人」）。
	operatorIDs := make([]string, 0, len(events))
	for i := range events {
		operatorIDs = append(operatorIDs, events[i].OperatorID)
	}
	names := s.operatorNames(ctx, operatorIDs)

	dealOut := make([]dto.DealResponse, 0, len(visible))
	for i := range visible {
		dealOut = append(dealOut, dealToResponse(&visible[i]))
	}
	eventOut := make([]dto.DealEventResponse, 0, len(events))
	for i := range events {
		eventOut = append(eventOut, dealEventToResponse(&events[i], names))
	}
	return dealOut, eventOut, nil
}

// operatorNames 批量查用户姓名，返回 id→name。查询失败时返回空表（下游回退「未知操作人」）。
func (s *dealService) operatorNames(ctx context.Context, ids []string) map[string]string {
	names := map[string]string{}
	if len(ids) == 0 {
		return names
	}
	users, err := s.users.ListByIDs(ctx, ids)
	if err != nil {
		return names
	}
	for _, u := range users {
		names[u.ID] = u.Name
	}
	return names
}

// dealToResponse 把库行映射成对外形状，复刻 Node loadDeals 的默认值推导。
func dealToResponse(d *model.Deal) dto.DealResponse {
	items := decodeDealItems(d.ItemsJSON)
	return dto.DealResponse{
		ID:         d.ID,
		CustomerID: d.CustomerID,
		Title:      d.Title,
		Stage:      d.Stage,

		Product:         d.Product,
		Quantity:        d.Quantity,
		UnitPrice:       d.UnitPrice,
		Items:           items,
		Amount:          d.Amount,
		Currency:        firstNonEmpty(d.Currency, "USD"),
		AmountType:      dealAmountType(d.AmountType, d.Stage),
		OwnerID:         d.OwnerID,
		TeamID:          d.TeamID,
		NextAction:      firstNonEmpty(d.NextAction, "安排下一步跟进"),
		NextActionAt:    d.NextActionAt,
		ExpectedCloseAt: d.ExpectedCloseAt,

		// Node：stageChangedAt 为空时回退「当前时间」，而非空串。
		StageChangedAt: formatJSONTime(firstTime(d.StageChangedAt, time.Now())),
		ClosedAt:       formatOptionalTime(d.ClosedAt),
		ArchivedAt:     formatOptionalTime(d.ArchivedAt),

		WonReason:          optionalNonEmpty(d.WonReason),
		LostReason:         optionalNonEmpty(d.LostReason),
		LostReasonCategory: optionalNonEmpty(d.LostReasonCategory),
		RevisitAt:          optionalNonEmpty(d.RevisitAt),
		OrderID:            optionalNonEmpty(d.OrderID),
		PackagingPlanID:    optionalNonEmpty(d.PackagingPlanID),
		UpdatedAt:          formatJSONTime(d.UpdatedAt),
	}
}

// dealEventToResponse 映射事件并补 operatorName（缺省「未知操作人」）。
func dealEventToResponse(e *model.DealEvent, names map[string]string) dto.DealEventResponse {
	name := "未知操作人"
	if n := names[e.OperatorID]; strings.TrimSpace(n) != "" {
		name = n
	}
	return dto.DealEventResponse{
		ID:                e.ID,
		DealID:            e.DealID,
		Type:              e.Type,
		Content:           e.Content,
		OperatorID:        e.OperatorID,
		OperatorName:      name,
		FromStage:         e.FromStage,
		ToStage:           e.ToStage,
		NextAction:        e.NextAction,
		NextActionAt:      e.NextActionAt,
		RelatedDocumentID: e.RelatedDocumentID,
		CreatedAt:         formatJSONTime(e.CreatedAt),
	}
}

// dealAmountType 复刻 Node 的金额类型推导：库里有值就用；否则按阶段推导。
func dealAmountType(stored, stage string) string {
	if strings.TrimSpace(stored) != "" {
		return stored
	}
	switch stage {
	case "成交":
		return "won"
	case "已报价", "样品", "谈判":
		return "quoted"
	default:
		return "estimate"
	}
}

// rawDealItem 对应 items_json 里一项的原始形状（字段可能缺失）。
type rawDealItem struct {
	ID        string  `json:"id"`
	ProductID string  `json:"productId"`
	Product   string  `json:"product"`
	Model     string  `json:"model"`
	Quantity  int     `json:"quantity"`
	UnitPrice float64 `json:"unitPrice"`
}

// decodeDealItems 解析 items_json，逐项兜底并过滤 product 为空的项（对齐 Node）。
// 解析失败或为空时返回空切片（对外永远是数组，不是 null）。
func decodeDealItems(raw string) []dto.DealItemResponse {
	out := []dto.DealItemResponse{}
	if strings.TrimSpace(raw) == "" {
		return out
	}
	var items []rawDealItem
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return out
	}
	for i, it := range items {
		if strings.TrimSpace(it.Product) == "" {
			continue
		}
		id := it.ID
		if id == "" {
			id = fmt.Sprintf("deal_item_%d", i+1)
		}
		out = append(out, dto.DealItemResponse{
			ID:        id,
			ProductID: it.ProductID,
			Product:   it.Product,
			Model:     it.Model,
			Quantity:  it.Quantity,
			UnitPrice: it.UnitPrice,
		})
	}
	return out
}

// optionalNonEmpty 把空串转成 nil（Node 里是 undefined，键不出现）。
func optionalNonEmpty(v string) *string {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	return &v
}

// firstTime 返回第一个非空时间；为空时返回 fallback。
func firstTime(v *time.Time, fallback time.Time) time.Time {
	if v == nil {
		return fallback
	}
	return *v
}
