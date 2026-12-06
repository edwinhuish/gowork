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

// ---- 阶段流转与丢单（批次②）----

func dealStageReq(stage string) dto.DealStageRequest {
	return dto.DealStageRequest{
		Stage:           stage,
		Result:          "客户确认了方案",
		NextAction:      "寄样品",
		NextActionAt:    "2026-12-10",
		ExpectedCloseAt: "2027-01-15",
	}
}

// TestDealStageHappy：相邻推进 + 事件 from/to stage。
func TestDealStageHappy(t *testing.T) {
	svc, deals, _, _ := newDealWriteFixture()
	out, _ := svc.Create(context.Background(), dealActor("team-a"), dealCreateReq())
	id := out.Deal.ID

	got, err := svc.Stage(context.Background(), dealActor("team-a"), id, dealStageReq("已联系"))
	if err != nil {
		t.Fatalf("Stage: %v", err)
	}
	if got.Deal.Stage != "已联系" || got.Deal.AmountType != "estimate" {
		t.Errorf("stage/amountType = %s/%s", got.Deal.Stage, got.Deal.AmountType)
	}
	if got.Customer == nil || got.Customer.ID != "c-mine" {
		t.Errorf("stage 成功响应应带 customer 视图（Node 总是返回），got %+v", got.Customer)
	}
	ev := deals.events[len(deals.events)-1]
	if ev.Type != "stage" || ev.FromStage == nil || *ev.FromStage != "询盘" ||
		ev.ToStage == nil || *ev.ToStage != "已联系" {
		t.Errorf("stage 事件 = %+v", ev)
	}
}

// TestDealStageValidation：各 400 分支。
func TestDealStageValidation(t *testing.T) {
	svc, _, _, _ := newDealWriteFixture()
	out, _ := svc.Create(context.Background(), dealActor("team-a"), dealCreateReq())
	id := out.Deal.ID

	cases := []struct {
		name string
		req  dto.DealStageRequest
		msg  string
	}{
		{"同阶段", dealStageReq("询盘"), "请选择不同的目标阶段"},
		{"丢单走stage", dealStageReq("丢单"), "丢单请使用丢单复盘"},
		{"跨阶段无权限", dealStageReq("谈判"), "具备跨阶段权限"},
	}
	for _, tc := range cases {
		_, err := svc.Stage(context.Background(), dealActor("team-a"), id, tc.req)
		var badReq *errs.Error
		if !errors.As(err, &badReq) || badReq.Status != 400 || !strings.Contains(badReq.Msg, tc.msg) {
			t.Errorf("%s: err = %v, want 400 %s", tc.name, err, tc.msg)
		}
	}

	// 先推进到已联系，再测「已报价缺日期」（询盘→已报价是跨阶段，会先撞跨阶段校验）。
	if _, err := svc.Stage(context.Background(), dealActor("team-a"), id, dealStageReq("已联系")); err != nil {
		t.Fatalf("Stage 已联系: %v", err)
	}
	req := dealStageReq("已报价")
	req.ExpectedCloseAt = ""
	_, err := svc.Stage(context.Background(), dealActor("team-a"), id, req)
	var badReq *errs.Error
	if !errors.As(err, &badReq) || !strings.Contains(badReq.Msg, "预计成交日期") {
		t.Errorf("已报价缺日期: err = %v", err)
	}

	// 成交缺依据 → 400（先补日期推到已报价、样品、谈判——成交与样品隔一档，必须相邻）。
	req = dealStageReq("已报价")
	if _, err := svc.Stage(context.Background(), dealActor("team-a"), id, req); err != nil {
		t.Fatalf("Stage 已报价: %v", err)
	}
	req = dealStageReq("样品")
	if _, err := svc.Stage(context.Background(), dealActor("team-a"), id, req); err != nil {
		t.Fatalf("Stage 样品: %v", err)
	}
	req = dealStageReq("谈判")
	if _, err := svc.Stage(context.Background(), dealActor("team-a"), id, req); err != nil {
		t.Fatalf("Stage 谈判: %v", err)
	}
	req = dealStageReq("成交")
	req.WonReason = ""
	_, err = svc.Stage(context.Background(), dealActor("team-a"), id, req)
	if !errors.As(err, &badReq) || !strings.Contains(badReq.Msg, "客户确认依据") {
		t.Errorf("成交缺依据: err = %v", err)
	}

	// 跨阶段带权限+原因 → 通过（manager 有 override）。另起一条：询盘→样品（距离 2）。
	// 此刻 deal 已到谈判，没有更远的活动阶段可跳，所以 override 用第二条验证。
	out2, err := svc.Create(context.Background(), dealActor("team-a"), dealCreateReq())
	if err != nil {
		t.Fatalf("Create 第二条: %v", err)
	}
	mgr := dealActor("team-a")
	mgr.Role = "manager"
	mgr.User.Role = "manager"
	jump := dealStageReq("样品")
	jump.TransitionReason = "客户直接给了年单意向"
	got, err := svc.Stage(context.Background(), mgr, out2.Deal.ID, jump)
	if err != nil {
		t.Fatalf("manager 跨阶段: %v", err)
	}
	if got.Deal.Stage != "样品" || got.Deal.AmountType != "quoted" {
		t.Errorf("stage/amountType = %s/%s", got.Deal.Stage, got.Deal.AmountType)
	}
}

// TestDealStageWon：成交分支——amountType/closedAt/wonReason、事件 won、客户同步 + customer 视图。
func TestDealStageWon(t *testing.T) {
	svc, deals, customers, _ := newDealWriteFixture()
	out, _ := svc.Create(context.Background(), dealActor("team-a"), dealCreateReq())
	id := out.Deal.ID
	actor := dealActor("team-a")

	req := dealStageReq("已联系")
	if _, err := svc.Stage(context.Background(), actor, id, req); err != nil {
		t.Fatalf("Stage 已联系: %v", err)
	}
	req = dealStageReq("已报价") // 相邻（1 步），补预计成交日期
	if _, err := svc.Stage(context.Background(), actor, id, req); err != nil {
		t.Fatalf("Stage 报价: %v", err)
	}
	req = dealStageReq("样品")
	if _, err := svc.Stage(context.Background(), actor, id, req); err != nil {
		t.Fatalf("Stage 样品: %v", err)
	}
	req = dealStageReq("谈判") // 样品(3)→成交(5) 隔一档，Node 也要求相邻，先过谈判。
	if _, err := svc.Stage(context.Background(), actor, id, req); err != nil {
		t.Fatalf("Stage 谈判: %v", err)
	}
	req = dealStageReq("成交")
	req.WonReason = "客户微信确认"
	got, err := svc.Stage(context.Background(), actor, id, req)
	if err != nil {
		t.Fatalf("Stage 成交: %v", err)
	}
	if got.Deal.AmountType != "won" || got.Deal.ClosedAt == nil || got.Deal.WonReason == nil ||
		*got.Deal.WonReason != "客户微信确认" {
		t.Errorf("成交 deal = %+v", got.Deal)
	}
	if got.Customer == nil || got.Customer.LifecycleStatus != "won" || got.Customer.WonByDealID != id {
		t.Errorf("成交 customer = %+v", got.Customer)
	}
	ev := deals.events[len(deals.events)-1]
	if ev.Type != "won" || !strings.Contains(ev.Content, "成交依据：客户微信确认") {
		t.Errorf("won 事件 = %+v", ev)
	}
	// 客户落库同步：updated.customer 被改过。
	if customers.updated == nil || customers.updated.Lifecycle != "won" ||
		customers.updated.WonAt == nil || customers.updated.WonByDealID != id {
		t.Errorf("客户落库 = %+v", customers.updated)
	}
	// 成交后再推进 → 400。
	_, err = svc.Stage(context.Background(), dealActor("team-a"), id, dealStageReq("谈判"))
	var badReq *errs.Error
	if !errors.As(err, &badReq) || !strings.Contains(badReq.Msg, "丢单复盘") {
		t.Errorf("成交后再推进: err = %v", err)
	}
}

// TestDealLost：丢单全流程。
func TestDealLost(t *testing.T) {
	svc, deals, _, _ := newDealWriteFixture()
	out, _ := svc.Create(context.Background(), dealActor("team-a"), dealCreateReq())
	id := out.Deal.ID

	got, err := svc.Lost(context.Background(), dealActor("team-a"), id, dto.DealLostRequest{
		Category:  "价格不符",
		Reason:    "客户选择了低价竞品",
		RevisitAt: "2027-02-01",
	})
	if err != nil {
		t.Fatalf("Lost: %v", err)
	}
	d := got.Deal
	if d.Stage != "丢单" || d.AmountType != "estimate" || d.ClosedAt == nil {
		t.Errorf("丢单 deal = %+v", d)
	}
	if d.LostReasonCategory == nil || *d.LostReasonCategory != "价格不符" ||
		d.LostReason == nil || *d.LostReason != "客户选择了低价竞品" ||
		d.RevisitAt == nil || *d.RevisitAt != "2027-02-01" {
		t.Errorf("丢单字段 = %+v", d)
	}
	if d.NextAction != "按复访日期重新评估需求" || d.NextActionAt != "2027-02-01" {
		t.Errorf("下一动作 = %s/%s", d.NextAction, d.NextActionAt)
	}
	ev := deals.events[len(deals.events)-1]
	if ev.Type != "lost" || !strings.Contains(ev.Content, "价格不符：客户选择了低价竞品") ||
		!strings.Contains(ev.Content, "计划 2027-02-01 复访") {
		t.Errorf("lost 事件 = %+v", ev)
	}

	// 已丢单可重复丢单（Node 不拦），文案按新输入覆盖。
	got2, err := svc.Lost(context.Background(), dealActor("team-a"), id, dto.DealLostRequest{
		Category: "需求消失",
		Reason:   "客户项目取消",
	})
	if err != nil {
		t.Fatalf("重复丢单: %v", err)
	}
	if got2.Deal.LostReasonCategory == nil || *got2.Deal.LostReasonCategory != "需求消失" {
		t.Errorf("重复丢单字段 = %+v", got2.Deal)
	}
	if got2.Deal.NextAction != "完成丢单复盘" || got2.Deal.NextActionAt != "" {
		t.Errorf("无复访日期的下一动作 = %s/%s", got2.Deal.NextAction, got2.Deal.NextActionAt)
	}
}

// TestDealAddEvent：记录进展——nextAction 同步、payment 后缀、事件双阶段同值、归档拦截。
func TestDealAddEvent(t *testing.T) {
	svc, deals, _, tx := newDealWriteFixture()
	out, _ := svc.Create(context.Background(), dealActor("team-a"), dealCreateReq())
	id := out.Deal.ID

	got, err := svc.AddEvent(context.Background(), dealActor("team-a"), id, dto.DealEventCreateRequest{
		Type:         "follow_up",
		Content:      "客户确认下周复购意向",
		NextAction:   "发送正式报价",
		NextActionAt: "2026-12-09",
	})
	if err != nil {
		t.Fatalf("AddEvent: %v", err)
	}
	if tx.calls == 0 {
		t.Error("事件记录应包事务")
	}
	if got.Deal.NextAction != "发送正式报价" || got.Deal.NextActionAt != "2026-12-09" {
		t.Errorf("deal 下一动作 = %s/%s", got.Deal.NextAction, got.Deal.NextActionAt)
	}
	if got.Event.Type != "follow_up" || got.Event.Content != "客户确认下周复购意向" {
		t.Errorf("event = %+v", got.Event)
	}
	ev := deals.events[len(deals.events)-1]
	if ev.FromStage == nil || ev.ToStage == nil || *ev.FromStage != "询盘" || *ev.ToStage != "询盘" {
		t.Errorf("事件阶段 = %v/%v，记录进展不推进阶段", ev.FromStage, ev.ToStage)
	}

	// payment 类型：content 加后缀。
	got2, err := svc.AddEvent(context.Background(), dealActor("team-a"), id, dto.DealEventCreateRequest{
		Type: "payment", Content: "客户口头承诺付款", NextAction: "等款", NextActionAt: "2026-12-10",
	})
	if err != nil {
		t.Fatalf("AddEvent payment: %v", err)
	}
	if got2.Event.Content != "客户口头承诺付款（销售记录，未经财务核销）" {
		t.Errorf("payment content = %q", got2.Event.Content)
	}

	// 归档商机 → 400。
	_, err = svc.AddEvent(context.Background(), dealActor("team-a"), "d-archived", dto.DealEventCreateRequest{
		Type: "follow_up", Content: "试试", NextAction: "x", NextActionAt: "2026-12-11",
	})
	var badReq *errs.Error
	if !errors.As(err, &badReq) || !strings.Contains(badReq.Msg, "已归档商机不能记录新进展") {
		t.Errorf("归档拦截: err = %v", err)
	}

	// 不可见商机 → 404。
	other := &ctxs.Principal{UserID: "u-nobody", Role: "sales", User: &dto.UserResponse{TeamID: "team-a", Role: "sales"}}
	_, err = svc.AddEvent(context.Background(), other, id, dto.DealEventCreateRequest{
		Type: "follow_up", Content: "试试", NextAction: "x", NextActionAt: "2026-12-11",
	})
	if !errors.As(err, &badReq) || badReq.Status != 404 {
		t.Errorf("不可见: err = %v", err)
	}
}

// TestDealWinProbability：五因子加权与终态短路。
func TestDealWinProbability(t *testing.T) {
	svc, _, _, _ := newDealWriteFixture()
	out, _ := svc.Create(context.Background(), dealActor("team-a"), dealCreateReq())
	id := out.Deal.ID

	got, err := svc.WinProbability(context.Background(), dealActor("team-a"), id)
	if err != nil {
		t.Fatalf("WinProbability: %v", err)
	}
	if len(got.Factors) != 5 {
		t.Fatalf("因子数 = %d, want 5", len(got.Factors))
	}
	if got.WinProbability < 1 || got.WinProbability > 99 {
		t.Errorf("胜率越界 = %d", got.WinProbability)
	}
	if got.IsClosed {
		t.Error("询盘不是终态")
	}
	if got.Advice == "" {
		t.Error("建议不应为空")
	}

	// 成交 → isClosed。询盘→已联系→已报价→样品→谈判→成交，全程相邻。
	req := dealStageReq("已联系")
	if _, err := svc.Stage(context.Background(), dealActor("team-a"), id, req); err != nil {
		t.Fatalf("Stage 已联系: %v", err)
	}
	req = dealStageReq("已报价")
	req.ExpectedCloseAt = "2027-01-15"
	if _, err := svc.Stage(context.Background(), dealActor("team-a"), id, req); err != nil {
		t.Fatalf("Stage 已报价: %v", err)
	}
	if _, err := svc.Stage(context.Background(), dealActor("team-a"), id, dealStageReq("样品")); err != nil {
		t.Fatalf("Stage 样品: %v", err)
	}
	if _, err := svc.Stage(context.Background(), dealActor("team-a"), id, dealStageReq("谈判")); err != nil {
		t.Fatalf("Stage 谈判: %v", err)
	}
	won := dealStageReq("成交")
	won.WonReason = "客户确认"
	if _, err := svc.Stage(context.Background(), dealActor("team-a"), id, won); err != nil {
		t.Fatalf("Stage 成交: %v", err)
	}
	got2, err := svc.WinProbability(context.Background(), dealActor("team-a"), id)
	if err != nil {
		t.Fatalf("WinProbability 成交后: %v", err)
	}
	if !got2.IsClosed {
		t.Error("成交后 isClosed = false")
	}

	// 不可见 → 404。
	other := &ctxs.Principal{UserID: "u-nobody", Role: "sales", User: &dto.UserResponse{TeamID: "team-a", Role: "sales"}}
	_, err = svc.WinProbability(context.Background(), other, id)
	var nf *errs.Error
	if !errors.As(err, &nf) || nf.Status != 404 {
		t.Errorf("不可见: err = %v", err)
	}
}

// TestDealLostGuards：404 与已归档 400。
func TestDealLostGuards(t *testing.T) {
	svc, _, _, _ := newDealWriteFixture()

	_, err := svc.Lost(context.Background(), dealActor("team-a"), "d-none", dto.DealLostRequest{Category: "x", Reason: "y"})
	var nf *errs.Error
	if !errors.As(err, &nf) || nf.Status != 404 || nf.Msg != "商机不存在" {
		t.Fatalf("err = %v, want 404", err)
	}
	_, err = svc.Lost(context.Background(), dealActor("team-a"), "d-archived", dto.DealLostRequest{Category: "x", Reason: "y"})
	var badReq *errs.Error
	if !errors.As(err, &badReq) || badReq.Status != 400 || !strings.Contains(badReq.Msg, "已归档商机不能重复丢单") {
		t.Fatalf("err = %v, want 400", err)
	}
}
