package service

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
)

// fakeCustomerRepo 只实现客户列表用到的查询，数据在用例里按需铺。
//
// 写路径新增的字段：created / updated 记录最近一次写入的副本（供断言），
// deletedIDs / deleted 表级联删除的调用痕迹；txCalls 记录事务包装器收到的事务数。
type fakeCustomerRepo struct {
	byTeam      map[string][]model.Customer
	listedTeams []string
	activities  []model.CustomerActivity
	deals       []model.Deal
	bindings    []model.WhatsAppBinding
	suggestions []model.CustomerIntelligenceSuggestion

	created      *model.Customer
	updated      *model.Customer
	deleted      map[string]int64 // 表名 → 删除行数
	dealIDs      []string
	todos        []model.Todo
	deletedTodos []string
}

// fakeTxManager 是写端点用的事务包装器：直接在当前 context 上执行闭包，
// 并把「进过事务」记录下来——写端点必须包事务（规范第 3 节），用计数断言。
type fakeTxManager struct{ calls int }

func (f *fakeTxManager) Transaction(ctx context.Context, fn func(context.Context) error) error {
	f.calls++
	return fn(ctx)
}

func (f *fakeCustomerRepo) Create(_ context.Context, c *model.Customer) error {
	cp := *c
	f.created = &cp
	f.byTeam[c.TeamID] = append(f.byTeam[c.TeamID], cp)
	return nil
}

func (f *fakeCustomerRepo) CreateActivity(_ context.Context, a *model.CustomerActivity) error {
	f.activities = append(f.activities, *a)
	return nil
}

func (f *fakeCustomerRepo) ActivityByID(_ context.Context, id string) (*model.CustomerActivity, error) {
	for i := range f.activities {
		if f.activities[i].ID == id {
			cp := f.activities[i]
			return &cp, nil
		}
	}
	return nil, errors.New("not found")
}

func (f *fakeCustomerRepo) UpdateActivity(_ context.Context, a *model.CustomerActivity) error {
	for i := range f.activities {
		if f.activities[i].ID == a.ID {
			f.activities[i] = *a
			break
		}
	}
	return nil
}

func (f *fakeCustomerRepo) ListByTeam(_ context.Context, teamID string) ([]model.Customer, error) {
	f.listedTeams = append(f.listedTeams, teamID)
	return f.byTeam[teamID], nil
}

func (f *fakeCustomerRepo) ListByOwner(_ context.Context, _, _ string) ([]model.Customer, error) {
	return nil, nil
}

func (f *fakeCustomerRepo) Update(_ context.Context, c *model.Customer) error {
	cp := *c
	f.updated = &cp
	// 同步回 byTeam，让后续 GetByID / 视图组装读到最新状态（对齐真实仓储语义）。
	for team := range f.byTeam {
		for i := range f.byTeam[team] {
			if f.byTeam[team][i].ID == c.ID {
				f.byTeam[team][i] = cp
			}
		}
	}
	return nil
}

func (f *fakeCustomerRepo) DeleteActivitiesByCustomerIDs(_ context.Context, _ []string) (int64, error) {
	return f.deleted["customer_activities"], nil
}

func (f *fakeCustomerRepo) DeleteSuggestionsByCustomerIDs(_ context.Context, _ []string) (int64, error) {
	return f.deleted["customer_intelligence_suggestions"], nil
}

func (f *fakeCustomerRepo) DealIDsByCustomerIDs(_ context.Context, _ []string) ([]string, error) {
	return f.dealIDs, nil
}

func (f *fakeCustomerRepo) DeleteDealsByCustomerIDs(_ context.Context, _ []string) (int64, error) {
	return f.deleted["deals"], nil
}

func (f *fakeCustomerRepo) DeleteDealEventsByDealIDs(_ context.Context, _ []string) (int64, error) {
	return f.deleted["deal_events"], nil
}

func (f *fakeCustomerRepo) DeleteCustomersByIDs(_ context.Context, _ []string) (int64, error) {
	return f.deleted["customers"], nil
}

func (f *fakeCustomerRepo) TodosOwnedBy(_ context.Context, _ string) ([]model.Todo, error) {
	return f.todos, nil
}

func (f *fakeCustomerRepo) DeleteTodosByIDs(_ context.Context, ids []string) (int64, error) {
	f.deletedTodos = append(f.deletedTodos, ids...)
	return int64(len(ids)), nil
}

func (f *fakeCustomerRepo) GetByID(_ context.Context, id string) (*model.Customer, error) {
	for team := range f.byTeam {
		for i := range f.byTeam[team] {
			if f.byTeam[team][i].ID == id {
				cp := f.byTeam[team][i]
				return &cp, nil
			}
		}
	}
	return nil, errs.ErrNotFound
}

func (f *fakeCustomerRepo) ActivitiesByCustomer(_ context.Context, _ []string) ([]model.CustomerActivity, error) {
	return f.activities, nil
}

func (f *fakeCustomerRepo) DealsByCustomer(_ context.Context, _ []string) ([]model.Deal, error) {
	return f.deals, nil
}

func (f *fakeCustomerRepo) WhatsAppBindingsByCustomer(_ context.Context, _ []string) ([]model.WhatsAppBinding, error) {
	return f.bindings, nil
}

func (f *fakeCustomerRepo) PendingSuggestionsByCustomer(_ context.Context, _ []string) ([]model.CustomerIntelligenceSuggestion, error) {
	return f.suggestions, nil
}

// fakeNameRepo 按 id 返回姓名，够用即可。
type fakeNameRepo struct{ users map[string]model.User }

func (f *fakeNameRepo) Create(context.Context, *model.User) error { return nil }

func (f *fakeNameRepo) FindByID(_ context.Context, id string) (*model.User, error) {
	if u, ok := f.users[id]; ok {
		return &u, nil
	}
	return nil, errs.ErrNotFound
}

func (f *fakeNameRepo) FindByEmail(context.Context, string) (*model.User, error) {
	return nil, errs.ErrNotFound
}

func (f *fakeNameRepo) List(context.Context) ([]model.User, error) { return nil, nil }

func (f *fakeNameRepo) UpdateReportNote(context.Context, string, string) error { return nil }

func (f *fakeNameRepo) ListByIDs(_ context.Context, ids []string) ([]model.User, error) {
	out := make([]model.User, 0, len(ids))
	for _, id := range ids {
		if u, ok := f.users[id]; ok {
			out = append(out, u)
		}
	}
	return out, nil
}

func (f *fakeNameRepo) ListActiveByTeam(_ context.Context, teamID string) ([]model.User, error) {
	out := make([]model.User, 0)
	for _, u := range f.users {
		if u.TeamID == teamID && u.Status == model.UserStatusActive {
			out = append(out, u)
		}
	}
	return out, nil
}

func listActor(teamID string) *ctxs.Principal {
	return &ctxs.Principal{
		UserID: "u-sales",
		Role:   "sales",
		User:   &dto.UserResponse{TeamID: teamID, Role: "sales"},
	}
}

func newListFixture() (*customerService, *fakeCustomerRepo, *fakeNameRepo) {
	repo := &fakeCustomerRepo{
		byTeam: map[string][]model.Customer{
			"team-a": {
				{ID: "c-mine", Company: "A 公司", OwnerID: "u-sales", TeamID: "team-a", PoolStatus: "owned"},
				{ID: "c-pool", Company: "公池公司", OwnerID: "", TeamID: "team-a", PoolStatus: "public", ReleaseReason: "离职释放"},
				{ID: "c-other", Company: "同事公司", OwnerID: "u-other", TeamID: "team-a", PoolStatus: "owned"},
			},
		},
		activities: []model.CustomerActivity{
			{ID: "a1", CustomerID: "c-mine", Type: "call", Content: "首次电话", OperatorID: "u-sales", CreatedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)},
		},
		deals: []model.Deal{
			{ID: "d1", CustomerID: "c-mine", Stage: "谈判", Amount: 12000},
			{ID: "d2", CustomerID: "c-mine", Stage: "成交", Amount: 5000, ClosedAt: timePtr(time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC))},
		},
		suggestions: []model.CustomerIntelligenceSuggestion{
			{ID: "s1", TeamID: "team-a", OwnerID: "u-sales", CustomerID: "c-mine", Status: "pending", CreatedAt: time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)},
		},
	}
	names := &fakeNameRepo{users: map[string]model.User{
		"u-sales": {ID: "u-sales", Name: "销售小李"},
		"u-other": {ID: "u-other", Name: "同事小王"},
	}}
	return NewCustomerService(repo, names, &fakeTxManager{}).(*customerService), repo, names
}

func timePtr(t time.Time) *time.Time { return &t }

// TestListScopeMine：默认 mine，只看自己名下，派生字段齐全。
func TestListScopeMine(t *testing.T) {
	svc, _, _ := newListFixture()

	got, err := svc.List(context.Background(), listActor("team-a"), CustomerScopeMine)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got.Customers) != 1 || got.Customers[0].ID != "c-mine" {
		t.Fatalf("mine 列表 = %+v", got.Customers)
	}
	if got.MineCount != 1 {
		t.Errorf("mineCount = %d, want 1", got.MineCount)
	}
	// 公池对非平台身份是「同团队 + 公池」，团队里有一条公池客户。
	if got.PublicCount != 1 {
		t.Errorf("publicCount = %d, want 1", got.PublicCount)
	}

	c := got.Customers[0]
	if c.OwnerName != "销售小李" {
		t.Errorf("ownerName = %q", c.OwnerName)
	}
	if c.PipelineStage != "谈判" || c.PipelineAmount != 12000 || c.ActiveDealCount != 1 {
		t.Errorf("管线 = %q/%.0f/%d", c.PipelineStage, c.PipelineAmount, c.ActiveDealCount)
	}
	if c.HasWonDeal || c.WonDealCount != 1 || c.WonDealAmount != 5000 {
		t.Errorf("成交 = %v/%d/%.0f", c.HasWonDeal, c.WonDealCount, c.WonDealAmount)
	}
	// hasWonDeal / lifecycleStatus 只由客户自己的 lifecycle 列决定，不由成单商机推导。
	if c.LifecycleStatus != "open" {
		t.Errorf("lifecycleStatus = %q, want open", c.LifecycleStatus)
	}
	if c.LastWonAt != "2026-02-03T04:05:06.000Z" {
		t.Errorf("lastWonAt = %q", c.LastWonAt)
	}
	if len(c.Activities) != 1 || c.Activities[0].OperatorName != "销售小李" {
		t.Errorf("activities = %+v", c.Activities)
	}
	if c.LastActivityAt != "2026-01-02T03:04:05.000Z" {
		t.Errorf("lastActivityAt = %q", c.LastActivityAt)
	}
	if c.PendingIntelligenceCount != 1 || c.PendingIntelligence[0].ID != "s1" {
		t.Errorf("pendingIntelligence = %+v", c.PendingIntelligence)
	}
	if c.PoolStatus != "owned" {
		t.Errorf("poolStatus = %q", c.PoolStatus)
	}
}

// TestListScopePublic：公池列表取公池，计数不变。
func TestListScopePublic(t *testing.T) {
	svc, _, _ := newListFixture()

	got, err := svc.List(context.Background(), listActor("team-a"), CustomerScopePublic)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got.Customers) != 1 || got.Customers[0].ID != "c-pool" {
		t.Fatalf("public 列表 = %+v", got.Customers)
	}
	if got.Customers[0].PoolStatus != "public" {
		t.Errorf("poolStatus = %q", got.Customers[0].PoolStatus)
	}
	if got.MineCount != 1 || got.PublicCount != 1 {
		t.Errorf("counts = %d/%d", got.MineCount, got.PublicCount)
	}
}

// TestListScopeTeam：team 与 mine 一样（Node 里两者实现相同）。
func TestListScopeTeam(t *testing.T) {
	svc, _, _ := newListFixture()

	got, err := svc.List(context.Background(), listActor("team-a"), CustomerScopeTeam)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got.Customers) != 1 || got.Customers[0].ID != "c-mine" {
		t.Fatalf("team 列表 = %+v", got.Customers)
	}
}

// TestListRejectsInvalidScope：非法 scope 回 400，且不查库。
func TestListRejectsInvalidScope(t *testing.T) {
	svc, repo, _ := newListFixture()

	_, err := svc.List(context.Background(), listActor("team-a"), "everyone")
	if err == nil {
		t.Fatal("期望报错")
	}
	e, ok := err.(*errs.Error)
	if !ok {
		t.Fatalf("错误类型 = %T", err)
	}
	if e.Status != 400 || e.Msg != "客户范围参数无效" {
		t.Errorf("错误 = %d %q", e.Status, e.Msg)
	}
	if len(repo.listedTeams) != 0 {
		t.Errorf("非法 scope 不该查库，实际查了 %v", repo.listedTeams)
	}
}

// TestListPlatformIdentityEmpty：平台身份看不到客户，也不查库。
func TestListPlatformIdentityEmpty(t *testing.T) {
	svc, repo, _ := newListFixture()
	actor := &ctxs.Principal{
		UserID: "p-admin",
		Role:   "super_admin",
		User:   &dto.UserResponse{Role: "super_admin", IamSource: dto.IamSourcePlatform, TeamID: "team-a"},
	}

	got, err := svc.List(context.Background(), actor, CustomerScopeMine)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got.Customers) != 0 || got.MineCount != 0 || got.PublicCount != 0 {
		t.Errorf("平台身份应全空，实际 %+v", got)
	}
	if len(repo.listedTeams) != 0 {
		t.Errorf("平台身份不该查库")
	}
}

// TestListNoTeam：没有团队直接空，不查库。
func TestListNoTeam(t *testing.T) {
	svc, repo, _ := newListFixture()

	got, err := svc.List(context.Background(), listActor(""), CustomerScopeMine)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got.Customers) != 0 {
		t.Errorf("无团队应空，实际 %+v", got.Customers)
	}
	if len(repo.listedTeams) != 0 {
		t.Errorf("无团队不该查库")
	}
}

// TestUpdateActivityRewriteContent：插件同日重跑的改写语义——只改 content，
// type / operator 不动，EditedBy 记操作人；内容先 trim。
func TestUpdateActivityRewriteContent(t *testing.T) {
	svc, repo, _ := newListFixture()

	out, err := svc.UpdateActivity(context.Background(), listActor("team-a"), "c-mine", "a1",
		dto.CustomerActivityUpdateRequest{Content: "  改写后的跟进  "})
	if err != nil {
		t.Fatalf("UpdateActivity: %v", err)
	}
	if out.Activity.Content != "改写后的跟进" {
		t.Errorf("content 应 trim 后写入: %q", out.Activity.Content)
	}
	if out.Activity.ID != "a1" || out.Activity.Type != "call" || out.Activity.OperatorID != "u-sales" {
		t.Errorf("type/operator 不应随改写漂移: %+v", out.Activity)
	}
	saved := repo.activities[0]
	if saved.Content != "改写后的跟进" || saved.EditedBy != "u-sales" || saved.UpdatedAt == nil {
		t.Errorf("落库形状不对: %+v", saved)
	}
	if out.Customer.ID != "c-mine" {
		t.Errorf("响应应带客户视图: %+v", out.Customer)
	}
}

// TestUpdateActivityGuards：改写守卫——不存在的记录、不属于该客户的记录、
// 空白内容，一律拒绝。
func TestUpdateActivityGuards(t *testing.T) {
	svc, _, _ := newListFixture()
	actor := listActor("team-a")

	if _, err := svc.UpdateActivity(context.Background(), actor, "c-mine", "a-missing",
		dto.CustomerActivityUpdateRequest{Content: "x"}); httpStatus(err) != http.StatusNotFound {
		t.Errorf("不存在的记录应 404，实际 %v", err)
	}
	if _, err := svc.UpdateActivity(context.Background(), actor, "c-other", "a1",
		dto.CustomerActivityUpdateRequest{Content: "x"}); httpStatus(err) != http.StatusNotFound {
		t.Errorf("activityId 不属于该客户应 404，实际 %v", err)
	}
	if _, err := svc.UpdateActivity(context.Background(), actor, "c-mine", "a1",
		dto.CustomerActivityUpdateRequest{Content: "   "}); httpStatus(err) != http.StatusBadRequest {
		t.Errorf("空白内容应 400，实际 %v", err)
	}
}
