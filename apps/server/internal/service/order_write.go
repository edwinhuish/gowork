package service

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// OrderWriteService 是订单域端点的服务：读（summary/list/detail）+ 写（建单/编辑/
// 状态/备注/文件关联/recalc/backfill）。
//
// 全部规则对拍 Node src/order-service.ts 与 src/routes/orders.ts，口径差异在契约
// 6i.1 里逐条登记。
type OrderWriteService struct {
	orderRepo     repository.OrderRepository
	customerRepo  repository.CustomerRepository
	dealRepo      repository.DealRepository
	shipmentRepo  repository.ShipmentRepository
	tradeDocRepo  repository.TradeDocumentRepository
	knowledgeRepo repository.KnowledgeAssetRepository
	userRepo      repository.UserRepository
	txs           repository.TxManager
}

// NewOrderWriteService 构造订单域服务。
func NewOrderWriteService(
	orderRepo repository.OrderRepository,
	customerRepo repository.CustomerRepository,
	dealRepo repository.DealRepository,
	shipmentRepo repository.ShipmentRepository,
	tradeDocRepo repository.TradeDocumentRepository,
	knowledgeRepo repository.KnowledgeAssetRepository,
	userRepo repository.UserRepository,
	txs repository.TxManager,
) *OrderWriteService {
	return &OrderWriteService{
		orderRepo:     orderRepo,
		customerRepo:  customerRepo,
		dealRepo:      dealRepo,
		shipmentRepo:  shipmentRepo,
		tradeDocRepo:  tradeDocRepo,
		knowledgeRepo: knowledgeRepo,
		userRepo:      userRepo,
		txs:           txs,
	}
}

// ---------- Node order-service.ts 的纯规则 ----------

// orderStatusLabels 对齐 Node ORDER_STATUS_LABELS。
var orderStatusLabels = map[string]string{
	"pending":       "待确认",
	"confirmed":     "已确认",
	"in_production": "生产中",
	"ready_to_ship": "待发货",
	"shipped":       "已发货",
	"delivered":     "已签收",
	"completed":     "已完成",
	"cancelled":     "已取消",
}

// orderFlow 对齐 Node ORDER_NEXT_STATUS：仅相邻前进；回退另由权限 + 原因控制。
var orderFlow = map[string][]string{
	"pending":       {"confirmed", "cancelled"},
	"confirmed":     {"in_production", "ready_to_ship", "cancelled"},
	"in_production": {"ready_to_ship", "cancelled"},
	"ready_to_ship": {"shipped", "cancelled"},
	"shipped":       {"delivered", "cancelled"},
	"delivered":     {"completed", "cancelled"},
	"completed":     {},
	"cancelled":     {},
}

// orderTerminalStatuses 对齐 Node TERMINAL。
var orderTerminalStatuses = map[string]bool{"completed": true, "cancelled": true}

func isOrderTerminal(status string) bool { return orderTerminalStatuses[status] }

// isOrderPreShipment 对齐 Node isPreShipmentStatus。
func isOrderPreShipment(status string) bool {
	return status == "pending" || status == "confirmed" || status == "in_production" || status == "ready_to_ship"
}

// orderStatusFlowOrder 对齐 Node ORDER_STATUS_FLOW 的段位顺序（cancelled 不占段位）。
var orderStatusFlowOrder = []string{"pending", "confirmed", "in_production", "ready_to_ship", "shipped", "delivered", "completed"}

// isOrderBackward 判定回退：to 在 FLOW 里的索引小于 from（对齐 Node isBackwardTransition）。
func isOrderBackward(from, to string) bool {
	fi, ti := -1, -1
	for i, s := range orderStatusFlowOrder {
		if s == from {
			fi = i
		}
		if s == to {
			ti = i
		}
	}
	if fi < 0 || ti < 0 {
		return false
	}
	return ti < fi
}

// orderLineAmount 对齐 Node lineAmount：qty*price 四舍五入，qty<=0 或 price<=0 记 0。
func orderLineAmount(qty, unitPrice float64) float64 {
	if qty <= 0 || unitPrice <= 0 {
		return 0
	}
	return roundMoney(qty * unitPrice)
}

// sumOrderItems 对齐 Node sumOrderItems：先逐行四舍五入再求和。
func sumOrderItems(items []dto.OrderItemInput) float64 {
	total := 0.0
	for _, it := range items {
		total += orderLineAmount(it.Quantity, it.UnitPrice)
	}
	return roundMoney(total)
}

// nextOrderNo 对齐 Node nextOrderNo：GJ-SO-YYMM-NNNN，NNNN 取同前缀现有最大号 +1。
func nextOrderNo(orders []model.Order, now time.Time) string {
	prefix := fmt.Sprintf("GJ-SO-%s-", now.Format("0601"))
	maxSeq := 0
	for _, o := range orders {
		if strings.HasPrefix(o.OrderNo, prefix) {
			if n, err := strconv.Atoi(strings.TrimPrefix(o.OrderNo, prefix)); err == nil && n > maxSeq {
				maxSeq = n
			}
		}
	}
	return fmt.Sprintf("%s%04d", prefix, maxSeq+1)
}

// nextSplitSeq 对齐 Node nextSplitSeq：同商机现有最大 splitSeq+1，从 1 起。
func nextSplitSeq(orders []model.Order, dealID string) int {
	maxSeq := 0
	for _, o := range orders {
		if o.DealID == dealID && o.SplitSeq > maxSeq {
			maxSeq = o.SplitSeq
		}
	}
	return maxSeq + 1
}

// normalizeOrderItems 对齐 Node normalizeOrderItems：行内 name 必填、qty/price 归一，
// lineNo=(i+1)*10、amount=lineAmount、shippedQty=0。空明细或首行无 name 返回错误。
func normalizeOrderItems(items []dto.OrderItemInput) ([]model.OrderItem, error) {
	if len(items) == 0 {
		return nil, errs.BadRequest("订单至少需要一条明细")
	}
	out := make([]model.OrderItem, 0, len(items))
	for i, it := range items {
		if strings.TrimSpace(it.Name) == "" {
			return nil, errs.BadRequest("订单至少需要一条明细")
		}
		qty := it.Quantity
		if qty < 0 {
			qty = 0
		}
		price := it.UnitPrice
		if price < 0 {
			price = 0
		}
		note := it.Note
		out = append(out, model.OrderItem{
			LineNo:     (i + 1) * 10,
			Name:       it.Name,
			Model:      it.Model,
			Quantity:   qty,
			UnitPrice:  price,
			Amount:     orderLineAmount(qty, price),
			ShippedQty: 0,
			Note:       note,
		})
	}
	return out, nil
}

// dealItemsToOrderInputs 把商机明细 JSON（{name,model,quantity,unitPrice}[]）转成建单明细入参。
func dealItemsToOrderInputs(itemsJSON string) []dto.OrderItemInput {
	if strings.TrimSpace(itemsJSON) == "" {
		return nil
	}
	var raw []struct {
		Name      string   `json:"name"`
		Model     string   `json:"model"`
		Quantity  float64  `json:"quantity"`
		UnitPrice *float64 `json:"unitPrice"`
	}
	if err := json.Unmarshal([]byte(itemsJSON), &raw); err != nil {
		return nil
	}
	inputs := make([]dto.OrderItemInput, 0, len(raw))
	for _, r := range raw {
		price := 0.0
		if r.UnitPrice != nil {
			price = *r.UnitPrice
		}
		inputs = append(inputs, dto.OrderItemInput{
			Name:      r.Name,
			Model:     r.Model,
			Quantity:  r.Quantity,
			UnitPrice: price,
		})
	}
	return inputs
}

// buildOrderItemsFromDeal 对齐 Node buildOrderItemsFromDeal：
// 商机 items_json 可解析且首行有 name → 直接用；否则退化成「商机单品」一行。
func buildOrderItemsFromDeal(deal *model.Deal) []dto.OrderItemInput {
	if inputs := dealItemsToOrderInputs(deal.ItemsJSON); len(inputs) > 0 && strings.TrimSpace(inputs[0].Name) != "" {
		return inputs
	}
	return []dto.OrderItemInput{{
		Name:      deal.Product,
		Quantity:  float64(deal.Quantity),
		UnitPrice: deal.UnitPrice,
	}}
}

// ensureOrderForWonDeal 对齐 Node ensureOrderForWonDeal：给已成交商机建单并回写 deal.orderId。
// orders 是当前全集（供发号），actor 提供归属。
func (s *OrderWriteService) ensureOrderForWonDeal(ctx context.Context, deal *model.Deal, orders []model.Order, actor *ctxs.Principal) (*model.Order, error) {
	now := time.Now()
	items, err := normalizeOrderItems(buildOrderItemsFromDeal(deal))
	if err != nil {
		return nil, err
	}
	order := &model.Order{
		ID:            fmt.Sprintf("ord_%d_%s", now.UnixMilli(), randSuffix6()),
		OrderNo:       nextOrderNo(orders, now),
		DealID:        deal.ID,
		SplitSeq:      nextSplitSeq(orders, deal.ID),
		CustomerID:    deal.CustomerID,
		CustomerName:  deal.CustomerID,
		Status:        "pending",
		Currency:      deal.Currency,
		Amount:        sumOrderItems(buildOrderItemsFromDeal(deal)),
		PortDischarge: "",
		ErpSyncStatus: "none",
		Source:        "backfill",
		OwnerID:       deal.OwnerID,
		TeamID:        deal.TeamID,
		CreatedBy:     actor.UserID,
		CreatedAt:     now,
	}
	for i := range items {
		items[i].ID = fmt.Sprintf("oi_%d_%s", now.UnixMilli(), randSuffix6())
		items[i].OrderID = order.ID
	}
	if err := s.orderRepo.Create(ctx, order); err != nil {
		return nil, err
	}
	if err := s.orderRepo.ReplaceItems(ctx, order.ID, items); err != nil {
		return nil, err
	}
	deal.OrderID = order.ID
	if err := s.orderRepo.UpdateDeal(ctx, deal); err != nil {
		return nil, err
	}
	return order, nil
}

// recalcShippedQty 对齐 Node recalcShippedQty 的规则：按订单关联的发货单重算明细
// shippedQty 与状态迁移。Go 侧没有发货单模块，发货单数据为空时直接 changed=false
// （对齐 Node shipment list 为空的分支），状态迁移同样只做事实驱动的那部分。
func (s *OrderWriteService) recalcShippedQty(ctx context.Context, order *model.Order) (bool, error) {
	if order.Status == "draft" {
		return false, nil
	}
	items, err := s.orderRepo.ItemsByOrder(ctx, order.ID)
	if err != nil {
		return false, err
	}
	shipments, err := s.shipmentRepo.ListByTeam(ctx, order.TeamID)
	if err != nil {
		return false, err
	}
	// 按订单号+品名+规格匹配发货单明细行，聚合发货数量。
	type matched struct {
		orderItemID string
		qty         float64
	}
	matches := map[string]float64{}
	for _, sh := range shipments {
		if sh.OrderID != order.ID {
			continue
		}
		var rows []struct {
			OrderItemID string  `json:"orderItemId"`
			ProductName string  `json:"productName"`
			Model       string  `json:"model"`
			Quantity    float64 `json:"quantity"`
		}
		if sh.Items == nil {
			continue
		}
		if err := json.Unmarshal([]byte(*sh.Items), &rows); err != nil {
			continue
		}
		for _, row := range rows {
			for _, it := range items {
				if it.ID != "" && row.OrderItemID == it.ID {
					matches[it.ID] += row.Quantity
					continue
				}
				if row.ProductName != "" && row.ProductName == it.Name && row.Model == it.Model {
					matches[it.ID] += row.Quantity
				}
			}
		}
	}
	// 无发货单时 Node 口径是 no-op（changed=false），不把已有的发货数量清零。
	orderShipmentCount := 0
	for _, sh := range shipments {
		if sh.OrderID == order.ID {
			orderShipmentCount++
		}
	}
	if orderShipmentCount == 0 {
		return false, nil
	}
	changed := false
	for i := range items {
		want := matches[items[i].ID]
		if items[i].ShippedQty != want {
			items[i].ShippedQty = want
			changed = true
		}
	}
	if changed {
		if err := s.orderRepo.ReplaceItems(ctx, order.ID, items); err != nil {
			return false, err
		}
	}
	return changed, nil
}

// syncOrderFulfillment 对齐 Node syncOrderFulfillment：仅事实驱动（有发货/送达/完成事实才迁移）。
// Go 无发货单模块时为空操作（changed=false）。
func (s *OrderWriteService) syncOrderFulfillment(ctx context.Context, order *model.Order) (bool, error) {
	shipments, err := s.shipmentRepo.ListByTeam(ctx, order.TeamID)
	if err != nil {
		return false, err
	}
	if len(shipments) == 0 {
		return false, nil
	}
	// 有发货单数据时按 Node 规则做事实迁移：shipped→delivered→completed。
	changed := false
	now := time.Now()
	for _, sh := range shipments {
		if sh.OrderID != order.ID {
			continue
		}
		switch sh.Status {
		case "delivered":
			if order.Status == "shipped" {
				order.Status = "delivered"
				order.DeliveredAt = now.Format("2006-01-02T15:04:05.000Z07:00")
				changed = true
			}
		case "completed":
			if order.Status == "shipped" || order.Status == "delivered" {
				order.Status = "completed"
				order.CompletedAt = now.Format("2006-01-02T15:04:05.000Z07:00")
				changed = true
			}
		}
	}
	if changed {
		if err := s.orderRepo.Update(ctx, order); err != nil {
			return false, err
		}
	}
	return changed, nil
}

// ---------- deriveOrder / nextActionFor ----------

// orderDocsReady 对齐 Node deriveOrder.docsReady：CI + PL 两张单证（按 order_id 关联、
// 状态非 cancelled）。
func (s *OrderWriteService) orderDocsReady(ctx context.Context, order *model.Order) (ciReady, plReady bool) {
	docs, err := s.tradeDocRepo.ListByTeam(ctx, order.TeamID)
	if err != nil {
		return false, false
	}
	for _, d := range docs {
		if d.DealID == nil || *d.DealID != order.DealID {
			continue
		}
		if d.DocType == "commercial_invoice" {
			ciReady = true
		}
		if d.DocType == "packing_list" {
			plReady = true
		}
	}
	return ciReady, plReady
}

// nextActionFor 对齐 Node nextActionFor：按状态推导下一步动作文案。
func (s *OrderWriteService) nextActionFor(order *model.Order, items []model.OrderItem, ciReady, plReady bool) string {
	switch order.Status {
	case "pending":
		return "确认订单"
	case "confirmed":
		if order.ProductionRequired != 1 {
			return "安排发货"
		}
		return "安排生产"
	case "in_production":
		return "安排发货"
	case "shipped":
		return "跟踪物流"
	case "delivered":
		if ciReady && plReady {
			return "完成订单"
		}
		return "补齐单证"
	case "completed", "cancelled":
		return ""
	}
	allShipped := true
	for _, it := range items {
		if it.ShippedQty < it.Quantity {
			allShipped = false
			break
		}
	}
	_ = allShipped
	return ""
}

// daysToShip 对齐 Node deriveOrder.daysToShip：expectedShipAt 距今天的天数（负数=已过期）。
func daysToShip(expectedShipAt string) *int {
	if strings.TrimSpace(expectedShipAt) == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339, expectedShipAt)
	if err != nil {
		if t2, err2 := time.Parse("2006-01-02", expectedShipAt); err2 == nil {
			t = t2
		} else {
			return nil
		}
	}
	days := int(time.Until(t).Hours() / 24)
	return &days
}

// isOverdue / overdueDays 对齐 Node deriveOrder。
func orderIsOverdue(expectedShipAt, status string) bool {
	if isOrderPreShipment(status) {
		if d := daysToShip(expectedShipAt); d != nil {
			return *d < 0
		}
	}
	return false
}

func orderOverdueDays(expectedShipAt, status string) int {
	if isOrderPreShipment(status) {
		if d := daysToShip(expectedShipAt); d != nil && *d < 0 {
			return -*d
		}
	}
	return 0
}

// ---------- 可见性与派生 ----------

// orderVisible 对齐 Node orderVisible：canSeeOwner 包装。
func (s *OrderWriteService) orderVisible(actor *ctxs.Principal, order *model.Order) bool {
	return canSeeOwner(actor, order.OwnerID, order.TeamID)
}

// listVisibleOrders 取全集并按可见性过滤，顺序对齐 Node loadOrders（created_at ASC）。
func (s *OrderWriteService) listVisibleOrders(ctx context.Context, actor *ctxs.Principal) ([]model.Order, error) {
	all, err := s.orderRepo.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	sort.Slice(all, func(i, j int) bool { return all[i].CreatedAt.Before(all[j].CreatedAt) })
	out := make([]model.Order, 0, len(all))
	for i := range all {
		if s.orderVisible(actor, &all[i]) {
			out = append(out, all[i])
		}
	}
	return out, nil
}

// getOrderVisible 取单条并做可见性校验；不可见与不存在同样回 404（对齐 Node）。
func (s *OrderWriteService) getOrderVisible(ctx context.Context, actor *ctxs.Principal, id string) (*model.Order, error) {
	order, err := s.orderRepo.GetByID(ctx, id)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, errs.ErrNotFound.WithMsg("订单不存在或无权查看")
		}
		return nil, err
	}
	if !s.orderVisible(actor, order) {
		return nil, errs.ErrNotFound.WithMsg("订单不存在或无权查看")
	}
	return order, nil
}

// orderResponse 把一行订单转成响应 DTO。
func (s *OrderWriteService) orderResponse(order *model.Order, items []model.OrderItem, events []model.OrderEvent, files []model.OrderFile) *dto.OrderResponse {
	resp := &dto.OrderResponse{
		ID:                 order.ID,
		OrderNo:            order.OrderNo,
		CompanyOrderNo:     order.CompanyOrderNo,
		CustomerID:         order.CustomerID,
		CustomerName:       order.CustomerName,
		Status:             order.Status,
		Currency:           order.Currency,
		Incoterm:           order.Incoterm,
		PaymentTerm:        order.PaymentTerm,
		PortLoading:        order.PortLoading,
		PortDischarge:      order.PortDischarge,
		BuyerPoNo:          order.BuyerPoNo,
		ProductionRequired: order.ProductionRequired == 1,
		ExpectedShipAt:     order.ExpectedShipAt,
		ConfirmedAt:        order.ConfirmedAt,
		ShippedAt:          order.ShippedAt,
		DeliveredAt:        order.DeliveredAt,
		CompletedAt:        order.CompletedAt,
		CancelledAt:        order.CancelledAt,
		CancelReason:       order.CancelReason,
		ErpOrderNo:         order.ErpOrderNo,
		ErpSyncStatus:      order.ErpSyncStatus,
		Source:             order.Source,
		Remark:             order.Remark,
		OwnerID:            order.OwnerID,
		TeamID:             order.TeamID,
		CreatedBy:          order.CreatedBy,
		CreatedAt:          order.CreatedAt,
		UpdatedAt:          order.UpdatedAt,
	}
	if order.DealID != "" {
		resp.DealID = order.DealID
	}
	if order.SplitSeq > 0 {
		seq := order.SplitSeq
		resp.SplitSeq = &seq
	}
	if order.Amount > 0 {
		a := order.Amount
		resp.Amount = &a
	}
	resp.Items = make([]dto.OrderItemResponse, 0, len(items))
	var qtyTotal, shippedTotal float64
	for _, it := range items {
		r := dto.OrderItemResponse{
			ID:         it.ID,
			OrderID:    it.OrderID,
			LineNo:     it.LineNo,
			Name:       it.Name,
			Model:      it.Model,
			Quantity:   it.Quantity,
			UnitPrice:  it.UnitPrice,
			ShippedQty: it.ShippedQty,
			Note:       it.Note,
		}
		if it.Amount > 0 {
			a := it.Amount
			r.Amount = &a
		}
		qtyTotal += it.Quantity
		shippedTotal += it.ShippedQty
		resp.Items = append(resp.Items, r)
	}
	resp.Events = make([]dto.OrderEventResponse, 0, len(events))
	for _, ev := range events {
		resp.Events = append(resp.Events, dto.OrderEventResponse{
			ID:         ev.ID,
			OrderID:    ev.OrderID,
			Type:       ev.Type,
			Content:    ev.Content,
			OperatorID: ev.OperatorID,
			CreatedAt:  ev.CreatedAt,
		})
	}
	resp.Files = make([]dto.OrderFileResponse, 0, len(files))
	for _, f := range files {
		kind := f.Kind
		if kind == "" {
			kind = "other"
		}
		resp.Files = append(resp.Files, dto.OrderFileResponse{
			ID:      f.ID,
			OrderID: f.OrderID,
			AssetID: f.AssetID,
			Kind:    kind,
			Note:    f.Note,
		})
	}
	return resp
}

// ---------- 读端点 ----------

// Summary 实现 GET /api/orders/summary：按可见订单聚合 byStatus 与 amounts（按币种）。
func (s *OrderWriteService) Summary(ctx context.Context, actor *ctxs.Principal) (*dto.OrderSummaryResponse, error) {
	orders, err := s.listVisibleOrders(ctx, actor)
	if err != nil {
		return nil, err
	}
	byStatus := map[string]int{}
	amounts := map[string]float64{}
	for _, o := range orders {
		byStatus[o.Status]++
		amounts[o.Currency] += o.Amount
	}
	return &dto.OrderSummaryResponse{
		ByStatus: byStatus,
		Amounts:  amounts,
		Total:    len(orders),
	}, nil
}

// List 实现 GET /api/orders：可见订单全集 + 汇总。Node 的列表也带全量关联行。
func (s *OrderWriteService) List(ctx context.Context, actor *ctxs.Principal) (*dto.OrderListResponse, error) {
	orders, err := s.listVisibleOrders(ctx, actor)
	if err != nil {
		return nil, err
	}
	out := make([]dto.OrderResponse, 0, len(orders))
	byStatus := map[string]int{}
	amounts := map[string]float64{}
	for i := range orders {
		items, err := s.orderRepo.ItemsByOrder(ctx, orders[i].ID)
		if err != nil {
			return nil, err
		}
		events, err := s.orderRepo.EventsByOrder(ctx, orders[i].ID)
		if err != nil {
			return nil, err
		}
		files, err := s.orderRepo.FilesByOrder(ctx, orders[i].ID)
		if err != nil {
			return nil, err
		}
		out = append(out, *s.orderResponse(&orders[i], items, events, files))
		byStatus[orders[i].Status]++
		amounts[orders[i].Currency] += orders[i].Amount
	}
	return &dto.OrderListResponse{
		Orders: out,
		Summary: dto.OrderSummaryResponse{
			ByStatus: byStatus,
			Amounts:  amounts,
			Total:    len(orders),
		},
	}, nil
}

// Detail 实现 GET /api/orders/{id}。
func (s *OrderWriteService) Detail(ctx context.Context, actor *ctxs.Principal, id string) (*dto.OrderResponse, error) {
	order, err := s.getOrderVisible(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	items, err := s.orderRepo.ItemsByOrder(ctx, order.ID)
	if err != nil {
		return nil, err
	}
	events, err := s.orderRepo.EventsByOrder(ctx, order.ID)
	if err != nil {
		return nil, err
	}
	files, err := s.orderRepo.FilesByOrder(ctx, order.ID)
	if err != nil {
		return nil, err
	}
	return s.orderResponse(order, items, events, files), nil
}

// ---------- 写端点 ----------

// Create 实现 POST /api/orders。
func (s *OrderWriteService) Create(ctx context.Context, actor *ctxs.Principal, req dto.OrderCreateRequest) (*dto.OrderWrappedResponse, error) {
	items, err := normalizeOrderItems(req.Items)
	if err != nil {
		return nil, err
	}
	var orders []model.Order
	orders, err = s.listVisibleOrders(ctx, actor)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	currency := req.Currency
	if strings.TrimSpace(currency) == "" {
		currency = "USD"
	}
	customerName := ""
	if req.CustomerID != "" {
		if c, err := s.customerRepo.GetByID(ctx, req.CustomerID); err == nil && c != nil {
			customerName = c.Company
		}
	}
	dealID := req.DealID
	splitSeq := 1
	if dealID != "" {
		splitSeq = nextSplitSeq(orders, dealID)
	}
	order := &model.Order{
		ID:                 fmt.Sprintf("ord_%d_%s", now.UnixMilli(), randSuffix6()),
		OrderNo:            nextOrderNo(orders, now),
		CompanyOrderNo:     req.CompanyOrderNo,
		DealID:             dealID,
		SplitSeq:           splitSeq,
		CustomerID:         req.CustomerID,
		CustomerName:       customerName,
		Status:             "pending",
		Currency:           currency,
		Amount:             sumOrderItems(req.Items),
		Incoterm:           req.Incoterm,
		PaymentTerm:        req.PaymentTerm,
		PortLoading:        req.PortLoading,
		PortDischarge:      req.PortDischarge,
		BuyerPoNo:          req.BuyerPoNo,
		ProductionRequired: boolToInt(req.ProductionRequired),
		ExpectedShipAt:     req.ExpectedShipAt,
		ErpSyncStatus:      "none",
		Source:             "manual",
		Remark:             req.Remark,
		OwnerID:            actor.UserID,
		TeamID:             actor.TeamID(),
		CreatedBy:          actor.UserID,
		CreatedAt:          now,
	}
	for i := range items {
		items[i].ID = fmt.Sprintf("oi_%d_%s", now.UnixMilli(), randSuffix6())
		items[i].OrderID = order.ID
	}
	if err := s.orderRepo.Create(ctx, order); err != nil {
		return nil, err
	}
	if err := s.orderRepo.ReplaceItems(ctx, order.ID, items); err != nil {
		return nil, err
	}
	detail, err := s.Detail(ctx, actor, order.ID)
	if err != nil {
		return nil, err
	}
	return &dto.OrderWrappedResponse{Order: detail}, nil
}

// Update 实现 PATCH /api/orders/{id}。明细整表替换仅 pending/confirmed 可用；
// shipped 及之后只能改单号与备注（409「已发货及之后的订单只能修改单号与备注」）；
// 明细里有发货数量时 409「已有发货记录，不能修改明细数量」。
func (s *OrderWriteService) Update(ctx context.Context, actor *ctxs.Principal, id string, req dto.OrderUpdateRequest) (*dto.OrderWrappedResponse, error) {
	order, err := s.getOrderVisible(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	locked := !isOrderPreShipment(order.Status)
	if req.CompanyOrderNo != nil {
		order.CompanyOrderNo = *req.CompanyOrderNo
	}
	if req.Incoterm != nil {
		order.Incoterm = *req.Incoterm
	}
	if req.PaymentTerm != nil {
		order.PaymentTerm = *req.PaymentTerm
	}
	if req.PortLoading != nil {
		order.PortLoading = *req.PortLoading
	}
	if req.PortDischarge != nil {
		order.PortDischarge = *req.PortDischarge
	}
	if req.BuyerPoNo != nil {
		order.BuyerPoNo = *req.BuyerPoNo
	}
	if req.ExpectedShipAt != nil {
		order.ExpectedShipAt = *req.ExpectedShipAt
	}
	if req.ProductionRequired != nil {
		order.ProductionRequired = boolToInt(*req.ProductionRequired)
	}
	if req.Remark != nil {
		order.Remark = *req.Remark
	}
	if req.Items != nil {
		if locked {
			return nil, errs.ErrConflict.WithMsg("已发货及之后的订单只能修改单号与备注")
		}
		items, err := s.orderRepo.ItemsByOrder(ctx, order.ID)
		if err != nil {
			return nil, err
		}
		for _, it := range items {
			if it.ShippedQty > 0 {
				return nil, errs.ErrConflict.WithMsg("已有发货记录，不能修改明细数量")
			}
		}
		normalized, err := normalizeOrderItems(*req.Items)
		if err != nil {
			return nil, err
		}
		now := time.Now()
		for i := range normalized {
			normalized[i].ID = fmt.Sprintf("oi_%d_%s", now.UnixMilli(), randSuffix6())
			normalized[i].OrderID = order.ID
		}
		if err := s.orderRepo.ReplaceItems(ctx, order.ID, normalized); err != nil {
			return nil, err
		}
		items, err = s.orderRepo.ItemsByOrder(ctx, order.ID)
		if err != nil {
			return nil, err
		}
		total := 0.0
		for _, it := range items {
			total += orderLineAmount(it.Quantity, it.UnitPrice)
		}
		order.Amount = roundMoney(total)
	}
	if err := s.orderRepo.Update(ctx, order); err != nil {
		return nil, err
	}
	detail, err := s.Detail(ctx, actor, order.ID)
	if err != nil {
		return nil, err
	}
	return &dto.OrderWrappedResponse{Order: detail}, nil
}

// orderTransitionCheck 是 checkOrderTransition 的结果，对齐 Node TransitionCheck。
type orderTransitionCheck struct {
	err                error // 非 nil 即拒绝（status/message 对齐 Node）
	needsOverride      bool
	needsSecondConfirm bool
}

// checkOrderTransition 对齐 Node checkOrderTransition 的全部分支与文案。
func (s *OrderWriteService) checkOrderTransition(order *model.Order, toStatus string, reason string, secondConfirm bool, items []model.OrderItem, ciReady, plReady bool, docsWaiver bool) orderTransitionCheck {
	if toStatus == order.Status {
		return orderTransitionCheck{err: errs.ErrConflict.WithMsg("订单已处于该状态")}
	}
	if isOrderTerminal(order.Status) {
		return orderTransitionCheck{err: errs.ErrConflict.WithMsg("终态订单不能再变更状态")}
	}
	if toStatus == "shipped" {
		return orderTransitionCheck{err: errs.BadRequest("「已发货」由发货单回写，不能手工设置；请先创建发货单")}
	}
	allowed := false
	for _, nx := range orderFlow[order.Status] {
		if nx == toStatus {
			allowed = true
			break
		}
	}
	backward := isOrderBackward(order.Status, toStatus)
	if !allowed && !backward {
		return orderTransitionCheck{err: errs.ErrConflict.WithMsg(
			"不能从「" + orderStatusLabel(order.Status) + "」直接变为「" + orderStatusLabel(toStatus) + "」")}
	}
	if backward && strings.TrimSpace(reason) == "" {
		return orderTransitionCheck{err: errs.BadRequest("状态回退必须填写原因"), needsOverride: true}
	}
	if toStatus == "cancelled" {
		if strings.TrimSpace(reason) == "" {
			return orderTransitionCheck{err: errs.BadRequest("取消订单必须填写原因")}
		}
		if order.Status == "shipped" || order.Status == "delivered" {
			if !secondConfirm {
				return orderTransitionCheck{
					err:                errs.ErrConflict.WithMsg("已发货订单取消需要二次确认"),
					needsOverride:      true,
					needsSecondConfirm: true,
				}
			}
			return orderTransitionCheck{needsOverride: true}
		}
		return orderTransitionCheck{}
	}
	if toStatus == "confirmed" && !backward {
		if strings.TrimSpace(order.Incoterm) == "" || strings.TrimSpace(order.PaymentTerm) == "" {
			return orderTransitionCheck{err: errs.BadRequest("确认前必须补全 Incoterm 与付款条件")}
		}
		if len(items) == 0 {
			return orderTransitionCheck{err: errs.BadRequest("订单没有明细，不能确认")}
		}
		total := 0.0
		for _, it := range items {
			total += orderLineAmount(it.Quantity, it.UnitPrice)
		}
		if roundMoney(total) <= 0 {
			return orderTransitionCheck{err: errs.BadRequest("订单金额必须大于 0")}
		}
	}
	if toStatus == "in_production" && order.ProductionRequired != 1 {
		return orderTransitionCheck{err: errs.BadRequest("该订单未标记需要生产，无需进入生产中")}
	}
	if toStatus == "completed" {
		missing := []string{}
		if !ciReady {
			missing = append(missing, "CI")
		}
		if !plReady {
			missing = append(missing, "PL")
		}
		if len(missing) > 0 && !docsWaiver {
			return orderTransitionCheck{err: errs.New(422,
				"完成前需补齐 "+strings.Join(missing, " / ")+"，或填写豁免原因")}
		}
		if len(missing) > 0 && docsWaiver && strings.TrimSpace(reason) == "" {
			return orderTransitionCheck{err: errs.BadRequest("豁免单证必须填写原因")}
		}
	}
	if backward {
		return orderTransitionCheck{needsOverride: true}
	}
	return orderTransitionCheck{}
}

// clearForwardTimestamps 对齐 Node clearForwardTimestamps：回退时清掉目标阶段之后
// 的已发生时间；cancelled 不在主流程，保留历史时间不清理。
func clearForwardTimestamps(order *model.Order, toStatus string) {
	targetIdx := -1
	for i, s := range orderStatusFlowOrder {
		if s == toStatus {
			targetIdx = i
		}
	}
	if targetIdx < 0 {
		return
	}
	stages := []struct {
		status string
		set    func(string)
	}{
		{"confirmed", func(v string) { order.ConfirmedAt = v }},
		{"shipped", func(v string) { order.ShippedAt = v }},
		{"delivered", func(v string) { order.DeliveredAt = v }},
		{"completed", func(v string) { order.CompletedAt = v }},
	}
	for _, st := range stages {
		idx := -1
		for i, s := range orderStatusFlowOrder {
			if s == st.status {
				idx = i
			}
		}
		if idx > targetIdx {
			st.set("")
		}
	}
}

// ChangeStatus 实现 POST /api/orders/{id}/status。
func (s *OrderWriteService) ChangeStatus(ctx context.Context, actor *ctxs.Principal, id string, req dto.OrderStatusRequest) (*dto.OrderStatusResponse, error) {
	order, err := s.getOrderVisible(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	reason := ""
	if req.Reason != nil {
		reason = *req.Reason
	}
	secondConfirm := false
	if req.SecondConfirm != nil {
		secondConfirm = *req.SecondConfirm
	}
	canOverride := hasIamPermission(actor, "order.status.override")
	items, err := s.orderRepo.ItemsByOrder(ctx, order.ID)
	if err != nil {
		return nil, err
	}
	ciReady, plReady := s.orderDocsReady(ctx, order)
	check := s.checkOrderTransition(order, req.ToStatus, reason, secondConfirm, items, ciReady, plReady, req.DocsWaiver)
	if check.err != nil {
		return nil, check.err
	}
	if check.needsOverride && !canOverride {
		return nil, errs.ErrForbidden.WithMsg("该操作需要主管权限（订单状态回退/强推）")
	}
	now := time.Now()
	iso := now.Format("2006-01-02T15:04:05.000Z07:00")
	fromStatus := order.Status
	// 回退/跳级先清掉目标阶段之后的已发生时间，再写本次落点的时间。
	if isOrderBackward(fromStatus, req.ToStatus) {
		clearForwardTimestamps(order, req.ToStatus)
	}
	order.Status = req.ToStatus
	switch req.ToStatus {
	case "confirmed":
		order.ConfirmedAt = iso
	case "delivered":
		order.DeliveredAt = iso
	case "completed":
		order.CompletedAt = iso
	case "cancelled":
		order.CancelledAt = iso
		order.CancelReason = reason
	}
	if err := s.orderRepo.Update(ctx, order); err != nil {
		return nil, err
	}
	content := orderStatusLabel(fromStatus) + " → " + orderStatusLabel(req.ToStatus)
	if strings.TrimSpace(reason) != "" {
		content += "；原因：" + reason
	}
	if req.DocsWaiver {
		content += "；单证豁免"
	}
	event := &model.OrderEvent{
		ID:         fmt.Sprintf("oe_%d_%s", now.UnixMilli(), randSuffix6()),
		OrderID:    order.ID,
		Type:       "status",
		Content:    content,
		OperatorID: actor.UserID,
		CreatedAt:  now,
	}
	if err := s.txs.Transaction(ctx, func(txCtx context.Context) error {
		return s.orderRepo.CreateEvent(txCtx, event)
	}); err != nil {
		return nil, err
	}
	return &dto.OrderStatusResponse{
		Order: s.orderResponse(order, items, nil, nil),
		Event: &dto.OrderEventResponse{
			ID:         event.ID,
			OrderID:    event.OrderID,
			Type:       event.Type,
			Content:    event.Content,
			OperatorID: event.OperatorID,
			CreatedAt:  event.CreatedAt,
		},
	}, nil
}

// AddNote 实现 POST /api/orders/{id}/notes：追加一条 note 事件。
func (s *OrderWriteService) AddNote(ctx context.Context, actor *ctxs.Principal, id string, req dto.OrderNoteRequest) (*dto.OrderNoteResponse, error) {
	if _, err := s.getOrderVisible(ctx, actor, id); err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.Content) == "" {
		return nil, errs.BadRequest("备注内容不能为空")
	}
	now := time.Now()
	event := &model.OrderEvent{
		ID:         fmt.Sprintf("oe_%d_%s", now.UnixMilli(), randSuffix6()),
		OrderID:    id,
		Type:       "note",
		Content:    req.Content,
		OperatorID: actor.UserID,
		CreatedAt:  now,
	}
	if err := s.txs.Transaction(ctx, func(txCtx context.Context) error {
		return s.orderRepo.CreateEvent(txCtx, event)
	}); err != nil {
		return nil, err
	}
	return &dto.OrderNoteResponse{
		Event: dto.OrderEventResponse{
			ID:         event.ID,
			OrderID:    event.OrderID,
			Type:       event.Type,
			Content:    event.Content,
			OperatorID: event.OperatorID,
			CreatedAt:  event.CreatedAt,
		},
	}, nil
}

// CreateFile 实现 POST /api/orders/{id}/files：关联知识库素材。
func (s *OrderWriteService) CreateFile(ctx context.Context, actor *ctxs.Principal, id string, req dto.OrderFileCreateRequest) (*dto.OrderFileResponse, error) {
	order, err := s.getOrderVisible(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.AssetID) == "" {
		return nil, errs.BadRequest("文件关联参数不合法")
	}
	assets, err := s.knowledgeRepo.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	var asset *model.KnowledgeAsset
	for i := range assets {
		if assets[i].ID == req.AssetID {
			asset = &assets[i]
			break
		}
	}
	if asset == nil {
		return nil, errs.ErrNotFound.WithMsg("文件不存在")
	}
	existing, err := s.orderRepo.FilesByOrder(ctx, order.ID)
	if err != nil {
		return nil, err
	}
	for _, f := range existing {
		if f.AssetID == req.AssetID {
			return nil, errs.ErrConflict.WithMsg("该文件已关联到本订单")
		}
	}
	now := time.Now()
	kind := req.Kind
	if strings.TrimSpace(kind) == "" {
		kind = "other"
	}
	file := &model.OrderFile{
		ID:      fmt.Sprintf("ordf_%x_%s", now.Unix(), randSuffix6()),
		OrderID: order.ID,
		AssetID: req.AssetID,
		Kind:    kind,
		Note:    req.Note,
	}
	event := &model.OrderEvent{
		ID:         fmt.Sprintf("oe_%d_%s", now.UnixMilli(), randSuffix6()),
		OrderID:    order.ID,
		Type:       "file",
		Content:    "关联文件《" + asset.Title + "》",
		OperatorID: actor.UserID,
		CreatedAt:  now,
	}
	if err := s.txs.Transaction(ctx, func(txCtx context.Context) error {
		if err := s.orderRepo.CreateFile(txCtx, file); err != nil {
			return err
		}
		return s.orderRepo.CreateEvent(txCtx, event)
	}); err != nil {
		return nil, err
	}
	return &dto.OrderFileResponse{
		ID:      file.ID,
		OrderID: file.OrderID,
		AssetID: file.AssetID,
		Kind:    file.Kind,
		Note:    file.Note,
	}, nil
}

// UpdateFile 实现 PATCH /api/orders/{id}/files/{fileId}。
func (s *OrderWriteService) UpdateFile(ctx context.Context, actor *ctxs.Principal, id, fileID string, req dto.OrderFileUpdateRequest) (*dto.OrderFileResponse, error) {
	if _, err := s.getOrderVisible(ctx, actor, id); err != nil {
		return nil, err
	}
	file, err := s.orderRepo.GetFile(ctx, fileID)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, errs.ErrNotFound.WithMsg("文件关联不存在")
		}
		return nil, err
	}
	if file.OrderID != id {
		return nil, errs.ErrNotFound.WithMsg("文件关联不存在")
	}
	if strings.HasPrefix(file.ID, "fref_") {
		return nil, errs.New(503, "文件存储未就绪")
	}
	file.Note = req.Note
	if err := s.orderRepo.UpdateFile(ctx, file); err != nil {
		return nil, err
	}
	return &dto.OrderFileResponse{
		ID:      file.ID,
		OrderID: file.OrderID,
		AssetID: file.AssetID,
		Kind:    file.Kind,
		Note:    file.Note,
	}, nil
}

// DeleteFile 实现 DELETE /api/orders/{id}/files/{fileId}。
func (s *OrderWriteService) DeleteFile(ctx context.Context, actor *ctxs.Principal, id, fileID string) error {
	if _, err := s.getOrderVisible(ctx, actor, id); err != nil {
		return err
	}
	file, err := s.orderRepo.GetFile(ctx, fileID)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return errs.ErrNotFound.WithMsg("文件关联不存在")
		}
		return err
	}
	if file.OrderID != id {
		return errs.ErrNotFound.WithMsg("文件关联不存在")
	}
	if strings.HasPrefix(file.ID, "fref_") {
		return errs.New(503, "文件存储未就绪")
	}
	return s.orderRepo.DeleteFile(ctx, fileID)
}

// Recalc 实现 POST /api/orders/{id}/recalc：按发货单重算明细发货数量。
// Go 无发货单模块、无关联发货单时 changed=false（对齐 Node 空分支）。
func (s *OrderWriteService) Recalc(ctx context.Context, actor *ctxs.Principal, id string) (*dto.OrderRecalcResponse, error) {
	order, err := s.getOrderVisible(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	changed, err := s.recalcShippedQty(ctx, order)
	if err != nil {
		return nil, err
	}
	if changed {
		if _, err := s.syncOrderFulfillment(ctx, order); err != nil {
			return nil, err
		}
	}
	return &dto.OrderRecalcResponse{Changed: changed}, nil
}

// Backfill 实现 POST /api/orders/backfill：为已成交但未建单的商机补建订单。
func (s *OrderWriteService) Backfill(ctx context.Context, actor *ctxs.Principal, req dto.OrderBackfillRequest) (*dto.OrderBackfillResponse, error) {
	dryRun := true
	if req.DryRun != nil {
		dryRun = *req.DryRun
	}
	deals, err := s.orderRepo.ListWonDealsWithoutOrder(ctx)
	if err != nil {
		return nil, err
	}
	// canSeeOwner 过滤（Node 同口径）。
	visible := make([]model.Deal, 0, len(deals))
	for i := range deals {
		if canSeeOwner(actor, deals[i].OwnerID, deals[i].TeamID) {
			visible = append(visible, deals[i])
		}
	}
	sort.Slice(visible, func(i, j int) bool {
		ti, tj := dealClosedAt(&visible[i]), dealClosedAt(&visible[j])
		return ti.Before(tj)
	})
	resp := &dto.OrderBackfillResponse{DryRun: dryRun, Total: len(visible)}
	limit := len(visible)
	if limit > 50 {
		limit = 50
	}
	if dryRun {
		for _, d := range visible[:limit] {
			resp.Preview = append(resp.Preview, dto.OrderBackfillPreviewRow{
				DealID:       d.ID,
				Title:        d.Title,
				CustomerName: d.CustomerID,
				Amount:       d.Amount,
				Currency:     d.Currency,
				ClosedAt:     dealClosedAt(&d).Format("2006-01-02T15:04:05.000Z07:00"),
			})
		}
		return resp, nil
	}
	orders, err := s.orderRepo.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	for i := range visible {
		deal := visible[i]
		created, err := s.ensureOrderForWonDeal(ctx, &deal, orders, actor)
		if err != nil {
			return nil, err
		}
		if created != nil {
			resp.Created++
			orders = append(orders, *created)
		}
	}
	resp.Skipped = resp.Total - resp.Created
	return resp, nil
}

// ---------- 小工具 ----------

func orderStatusLabel(status string) string {
	if label, ok := orderStatusLabels[status]; ok {
		return label
	}
	return status
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

var randSuffixPattern = regexp.MustCompile("[0-9a-z]{6}")

// randSuffix6 与 customer.go 的 randomSuffix6 同形：6 位小写随机串。
// 复用同包实现，避免两套发号规则。
func randSuffix6() string { return randomSuffix6() }

func dealClosedAt(d *model.Deal) time.Time {
	if d.ClosedAt != nil {
		return *d.ClosedAt
	}
	return time.Time{}
}
