package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
)

// fakeDealRepo 是 dealService 测试用的内存仓储（对齐 fakeCustomerRepo 的做法）。
type fakeDealRepo struct {
	byTeam  map[string][]model.Deal
	byID    map[string]model.Deal
	events  []model.DealEvent
	created *model.Deal
	updated *model.Deal
}

func (f *fakeDealRepo) ListByTeam(_ context.Context, teamID string) ([]model.Deal, error) {
	return f.byTeam[teamID], nil
}

func (f *fakeDealRepo) EventsByDeal(_ context.Context, dealIDs []string) ([]model.DealEvent, error) {
	ids := map[string]struct{}{}
	for _, id := range dealIDs {
		ids[id] = struct{}{}
	}
	out := make([]model.DealEvent, 0, len(f.events))
	for _, e := range f.events {
		if _, ok := ids[e.DealID]; ok {
			out = append(out, e)
		}
	}
	return out, nil
}

func (f *fakeDealRepo) GetByID(_ context.Context, id string) (*model.Deal, error) {
	if d, ok := f.byID[id]; ok {
		return &d, nil
	}
	return nil, errs.ErrNotFound
}

func (f *fakeDealRepo) Create(_ context.Context, d *model.Deal) error {
	cp := *d
	f.created = &cp
	f.byID[d.ID] = cp
	f.byTeam[d.TeamID] = append(f.byTeam[d.TeamID], cp)
	return nil
}

func (f *fakeDealRepo) CreateEvent(_ context.Context, e *model.DealEvent) error {
	f.events = append(f.events, *e)
	return nil
}

func (f *fakeDealRepo) Update(_ context.Context, d *model.Deal) error {
	cp := *d
	f.updated = &cp
	f.byID[d.ID] = cp
	return nil
}

func newDealWriteFixture() (*dealService, *fakeDealRepo, *fakeCustomerRepo, *fakeTxManager) {
	customers := &fakeCustomerRepo{
		byTeam: map[string][]model.Customer{
			"team-a": {
				{ID: "c-mine", Company: "A 公司", OwnerID: "u-sales", TeamID: "team-a", PoolStatus: "owned"},
				{ID: "c-pool", Company: "公池公司", OwnerID: "", TeamID: "team-a", PoolStatus: "public", ReleaseReason: "离职释放"},
				{ID: "c-other", Company: "同事公司", OwnerID: "u-other", TeamID: "team-a", PoolStatus: "owned"},
			},
		},
	}
	deals := &fakeDealRepo{
		byTeam: map[string][]model.Deal{},
		byID: map[string]model.Deal{
			"d-archived": {ID: "d-archived", CustomerID: "c-mine", Title: "旧商机", OwnerID: "u-sales", TeamID: "team-a",
				ArchivedAt: timePtr(dealTestNow)},
		},
	}
	tx := &fakeTxManager{}
	svc := NewDealService(deals, &fakeNameRepo{users: map[string]model.User{}}, customers, tx).(*dealService)
	return svc, deals, customers, tx
}

var dealTestNow = parseTestTime("2026-12-06T10:00:00Z")

func parseTestTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}

func dealActor(teamID string) *ctxs.Principal {
	return &ctxs.Principal{
		UserID: "u-sales",
		Role:   "sales",
		User:   &dto.UserResponse{TeamID: teamID, Role: "sales"},
	}
}

func dealCreateReq() dto.DealCreateRequest {
	q := 10
	p := 25.5
	return dto.DealCreateRequest{
		CustomerID:   "c-mine",
		Title:        "首单采购",
		Product:      "LED 灯",
		Quantity:     &q,
		UnitPrice:    &p,
		NextAction:   "发报价单",
		NextActionAt: "2026-12-07",
	}
}

// toUpdate 把创建入参转成同形状的编辑入参（测试辅助）。
func toUpdate(r dto.DealCreateRequest) dto.DealUpdateRequest {
	return dto.DealUpdateRequest{
		CustomerID:      r.CustomerID,
		Title:           r.Title,
		Product:         r.Product,
		Quantity:        r.Quantity,
		UnitPrice:       r.UnitPrice,
		Items:           r.Items,
		Amount:          r.Amount,
		Currency:        r.Currency,
		NextAction:      r.NextAction,
		NextActionAt:    r.NextActionAt,
		ExpectedCloseAt: r.ExpectedCloseAt,
		PackagingPlanID: r.PackagingPlanID,
	}
}

// TestDealCreateBasics：单条缺省 items 的创建——派生字段全部对齐 Node。
func TestDealCreateBasics(t *testing.T) {
	svc, deals, _, tx := newDealWriteFixture()

	out, err := svc.Create(context.Background(), dealActor("team-a"), dealCreateReq())
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if tx.calls != 1 {
		t.Errorf("事务调用次数 = %d, want 1", tx.calls)
	}
	deal := out.Deal
	if deal.Stage != "询盘" || deal.AmountType != "estimate" {
		t.Errorf("stage/amountType = %s/%s", deal.Stage, deal.AmountType)
	}
	if deal.Quantity != 10 || deal.UnitPrice != 25.5 || deal.Amount != 255 {
		t.Errorf("quantity/unitPrice/amount = %d/%v/%v", deal.Quantity, deal.UnitPrice, deal.Amount)
	}
	if deal.Product != "LED 灯" || deal.Currency != "USD" {
		t.Errorf("product/currency = %s/%s", deal.Product, deal.Currency)
	}
	if deal.OwnerID != "u-sales" || deal.TeamID != "team-a" {
		t.Errorf("ownerId/teamId = %s/%s，应取所选客户", deal.OwnerID, deal.TeamID)
	}
	if deal.Items == nil || len(deal.Items) != 1 || !strings.HasPrefix(deal.Items[0].ID, "deal_item_") {
		t.Errorf("items = %+v，缺省应生成单条带 deal_item_ 前缀 id", deal.Items)
	}
	if deals.created == nil || deals.created.CustomerID != "c-mine" {
		t.Fatalf("落库的 deal = %+v", deals.created)
	}
	if !strings.HasPrefix(deals.created.ID, "d_") {
		t.Errorf("deal id = %s, want d_ 前缀", deals.created.ID)
	}
	if len(deals.events) != 1 || deals.events[0].Type != "created" ||
		deals.events[0].Content != "创建商机并关联客户 A 公司" ||
		deals.events[0].ToStage == nil || *deals.events[0].ToStage != "询盘" {
		t.Fatalf("created 事件 = %+v", deals.events)
	}
}

// TestDealCreateMultiItems：多行 items——product 汇总、Σ 数量、单价归零、金额 Σq*p。
func TestDealCreateMultiItems(t *testing.T) {
	svc, _, _, _ := newDealWriteFixture()

	req := dealCreateReq()
	req.Items = []dto.DealItemInput{
		{ID: "i1", Product: "LED 灯", Quantity: 10, UnitPrice: 2},
		{ID: "i2", Product: "灯座", Quantity: 5, UnitPrice: 2},
		{ID: "i3", Product: "灯罩", Quantity: 3, UnitPrice: 1},
	}
	out, err := svc.Create(context.Background(), dealActor("team-a"), req)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	deal := out.Deal
	// 去重后 3 个名字：前 2 join + 「 等 3 项」。
	if deal.Product != "LED 灯、灯座 等 3 项" {
		t.Errorf("product = %q", deal.Product)
	}
	if deal.Quantity != 18 {
		t.Errorf("quantity = %d, want 18", deal.Quantity)
	}
	if deal.UnitPrice != 0 {
		t.Errorf("unitPrice = %v, want 0（多行时归零）", deal.UnitPrice)
	}
	if deal.Amount != 33 {
		t.Errorf("amount = %v, want 33（10*2+5*2+3*1）", deal.Amount)
	}
	// items_json 落库，读回来与响应一致。
	var raw []rawDealItem
	if err := json.Unmarshal([]byte(dealsJSON(t, svc, deal.ID)), &raw); err != nil || len(raw) != 3 {
		t.Errorf("items_json = %s, err=%v", dealsJSON(t, svc, deal.ID), err)
	}
}

// TestDealCreateTwoDistinctNames：去重后正好 2 个名字时不带「等 N 项」。
func TestDealCreateTwoDistinctNames(t *testing.T) {
	svc, _, _, _ := newDealWriteFixture()

	req := dealCreateReq()
	req.Items = []dto.DealItemInput{
		{Product: "LED 灯", Quantity: 10, UnitPrice: 2},
		{Product: "LED 灯", Quantity: 5, UnitPrice: 2},
		{Product: "灯罩", Quantity: 3, UnitPrice: 1},
	}
	out, err := svc.Create(context.Background(), dealActor("team-a"), req)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if out.Deal.Product != "LED 灯、灯罩" {
		t.Errorf("product = %q, want LED 灯、灯罩（去重后 2 个）", out.Deal.Product)
	}
}

// dealsJSON 从 fake repo 取落库后的 items_json。
func dealsJSON(t *testing.T, svc *dealService, id string) string {
	t.Helper()
	d, err := svc.deals.GetByID(context.Background(), id)
	if err != nil {
		t.Fatalf("GetByID %s: %v", id, err)
	}
	return d.ItemsJSON
}

// TestDealCreateAmountFallback：不带 items、不带 amount 时走 q*p；带 amount 时用提交值。
func TestDealCreateAmountFallback(t *testing.T) {
	svc, _, _, _ := newDealWriteFixture()

	amount := 99.456
	req := dealCreateReq()
	req.Amount = &amount
	out, err := svc.Create(context.Background(), dealActor("team-a"), req)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if out.Deal.Amount != 99.46 {
		t.Errorf("amount = %v, want 99.46（round2）", out.Deal.Amount)
	}
}

// TestDealCreateCurrencyInvalid：currency 不是大写三位字母 → 400。
func TestDealCreateCurrencyInvalid(t *testing.T) {
	svc, _, _, _ := newDealWriteFixture()

	req := dealCreateReq()
	bad := "usd"
	req.Currency = &bad
	_, err := svc.Create(context.Background(), dealActor("team-a"), req)
	var badReq *errs.Error
	if !errors.As(err, &badReq) || badReq.Status != 400 {
		t.Fatalf("err = %v, want 400", err)
	}
}

// TestDealCreateCustomerGuards：客户不可见 404、公池 409、平台身份 404。
func TestDealCreateCustomerGuards(t *testing.T) {
	svc, _, _, _ := newDealWriteFixture()

	req := dealCreateReq()
	req.CustomerID = "c-other"
	_, err := svc.Create(context.Background(), dealActor("team-a"), req)
	var nf *errs.Error
	if !errors.As(err, &nf) || nf.Status != 404 || !strings.Contains(nf.Msg, "客户不存在") {
		t.Fatalf("err = %v, want 404 客户不存在", err)
	}

	req.CustomerID = "c-pool"
	_, err = svc.Create(context.Background(), dealActor("team-a"), req)
	var cf *errs.Error
	if !errors.As(err, &cf) || cf.Status != 409 || !strings.Contains(cf.Msg, "公池客户为只读") {
		t.Fatalf("err = %v, want 409 公池只读", err)
	}

	platform := &ctxs.Principal{UserID: "u-platform", User: &dto.UserResponse{Role: "platform"}}
	req.CustomerID = "c-mine"
	_, err = svc.Create(context.Background(), platform, req)
	if !errors.As(err, &nf) || nf.Status != 404 {
		t.Fatalf("platform err = %v, want 404", err)
	}
}

// TestDealUpdateHappy：全量更新 + 变更事件三段文案。
func TestDealUpdateHappy(t *testing.T) {
	svc, deals, _, _ := newDealWriteFixture()
	// 先建一条。
	out, err := svc.Create(context.Background(), dealActor("team-a"), dealCreateReq())
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	id := out.Deal.ID
	eventsBefore := len(deals.events)

	// 全量改：换客户（换成自己名下另一条不行——只有 c-mine 可写，这里改金额与下一动作）。
	q := 20
	p := 30.0
	upd := dto.DealUpdateRequest{
		CustomerID:   "c-mine",
		Title:        "首单采购（改）",
		Product:      "LED 灯",
		Quantity:     &q,
		UnitPrice:    &p,
		NextAction:   "寄样品",
		NextActionAt: "2026-12-08",
	}
	got, err := svc.Update(context.Background(), dealActor("team-a"), id, upd)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if got.Deal.Quantity != 20 || got.Deal.Amount != 600 || got.Deal.UnitPrice != 30 {
		t.Errorf("更新后 = %+v", got.Deal)
	}
	if got.Deal.Title != "首单采购（改）" {
		t.Errorf("title = %s", got.Deal.Title)
	}
	// 金额与下一动作都变了：两段文案 join。
	if len(deals.events) != eventsBefore+1 {
		t.Fatalf("事件数 = %d, want %d", len(deals.events), eventsBefore+1)
	}
	ev := deals.events[len(deals.events)-1]
	if ev.Type != "updated" {
		t.Fatalf("事件 type = %s", ev.Type)
	}
	if !strings.Contains(ev.Content, "金额更新为 USD 600") ||
		!strings.Contains(ev.Content, "下一动作更新为“寄样品”（2026-12-08）") {
		t.Errorf("updated 文案 = %q", ev.Content)
	}
	if deals.updated == nil || deals.updated.ID != id {
		t.Fatalf("落库更新 = %+v", deals.updated)
	}
}

// TestDealUpdatePackagingPlanOnly：packagingPlanId 不传保持原值，传空串清空。
func TestDealUpdatePackagingPlanOnly(t *testing.T) {
	svc, _, _, _ := newDealWriteFixture()
	out, _ := svc.Create(context.Background(), dealActor("team-a"), dealCreateReq())
	id := out.Deal.ID
	plan := "pp-1"
	upd := toUpdate(dealCreateReq())
	upd.PackagingPlanID = &plan
	if _, err := svc.Update(context.Background(), dealActor("team-a"), id, upd); err != nil {
		t.Fatalf("Update: %v", err)
	}
	d, _ := svc.deals.GetByID(context.Background(), id)
	if d.PackagingPlanID != "pp-1" {
		t.Fatalf("packagingPlanId = %q, want pp-1", d.PackagingPlanID)
	}
	// 不传 → 保持原值。
	upd2 := toUpdate(dealCreateReq())
	if _, err := svc.Update(context.Background(), dealActor("team-a"), id, upd2); err != nil {
		t.Fatalf("Update: %v", err)
	}
	d, _ = svc.deals.GetByID(context.Background(), id)
	if d.PackagingPlanID != "pp-1" {
		t.Fatalf("不传 packagingPlanId 被清成了 %q", d.PackagingPlanID)
	}
	// 传空串 → 清空。
	empty := ""
	upd3 := toUpdate(dealCreateReq())
	upd3.PackagingPlanID = &empty
	if _, err := svc.Update(context.Background(), dealActor("team-a"), id, upd3); err != nil {
		t.Fatalf("Update: %v", err)
	}
	d, _ = svc.deals.GetByID(context.Background(), id)
	if d.PackagingPlanID != "" {
		t.Fatalf("空串未清空 packagingPlanId：%q", d.PackagingPlanID)
	}
}

// TestDealUpdateGuards：404（不可见/不存在）与 400（已归档）。
func TestDealUpdateGuards(t *testing.T) {
	svc, _, _, _ := newDealWriteFixture()

	// 不存在。
	_, err := svc.Update(context.Background(), dealActor("team-a"), "d-none", toUpdate(dealCreateReq()))
	var nf *errs.Error
	if !errors.As(err, &nf) || nf.Status != 404 || nf.Msg != "商机不存在" {
		t.Fatalf("err = %v, want 404 商机不存在", err)
	}

	// 已归档。
	_, err = svc.Update(context.Background(), dealActor("team-a"), "d-archived", toUpdate(dealCreateReq()))
	var badReq *errs.Error
	if !errors.As(err, &badReq) || badReq.Status != 400 || !strings.Contains(badReq.Msg, "已归档商机不能编辑") {
		t.Fatalf("err = %v, want 400 已归档商机不能编辑", err)
	}
}

// TestDealUpdateNoChangeNoEvent：无变化不建 updated 事件（Node changes.length 才建）。
func TestDealUpdateNoChangeNoEvent(t *testing.T) {
	svc, deals, _, _ := newDealWriteFixture()
	out, _ := svc.Create(context.Background(), dealActor("team-a"), dealCreateReq())
	id := out.Deal.ID
	eventsBefore := len(deals.events)

	if _, err := svc.Update(context.Background(), dealActor("team-a"), id, toUpdate(dealCreateReq())); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if len(deals.events) != eventsBefore {
		t.Errorf("无变化也建了事件：事件数 = %d, want %d", len(deals.events), eventsBefore)
	}
}
