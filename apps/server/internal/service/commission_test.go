package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/role"
	"example.com/app/internal/server/ctxs"
)

// fakeCommissionRepo 只服务于本文件的可见性测试：数据全在内存里，不碰数据库。
type fakeCommissionRepo struct {
	products []model.CommissionProduct
	rules    []model.CommissionRule
	records  []model.MonthlySalesRecord
	calcs    []model.CommissionCalculation
	items    []model.CommissionItem
	users    []model.User
	teamIDs  []string
}

func (f *fakeCommissionRepo) ListProductsByTeam(context.Context, string) ([]model.CommissionProduct, error) {
	return f.products, nil
}
func (f *fakeCommissionRepo) ListRulesByProductIDs(_ context.Context, ids []string) ([]model.CommissionRule, error) {
	allowed := make(map[string]bool, len(ids))
	for _, id := range ids {
		allowed[id] = true
	}
	out := make([]model.CommissionRule, 0, len(f.rules))
	for _, r := range f.rules {
		if allowed[r.ProductID] {
			out = append(out, r)
		}
	}
	return out, nil
}
func (f *fakeCommissionRepo) ListSalesRecordsByMonth(_ context.Context, month string) ([]model.MonthlySalesRecord, error) {
	out := make([]model.MonthlySalesRecord, 0, len(f.records))
	for _, r := range f.records {
		if r.MonthValue == month {
			out = append(out, r)
		}
	}
	return out, nil
}
func (f *fakeCommissionRepo) ListCalculationsByMonth(_ context.Context, month string) ([]model.CommissionCalculation, error) {
	out := make([]model.CommissionCalculation, 0, len(f.calcs))
	for _, c := range f.calcs {
		if c.MonthValue == month {
			out = append(out, c)
		}
	}
	return out, nil
}
func (f *fakeCommissionRepo) ListItemsByCalculationIDs(_ context.Context, ids []string) ([]model.CommissionItem, error) {
	allowed := make(map[string]bool, len(ids))
	for _, id := range ids {
		allowed[id] = true
	}
	out := make([]model.CommissionItem, 0, len(f.items))
	for _, i := range f.items {
		if allowed[i.CalculationID] {
			out = append(out, i)
		}
	}
	return out, nil
}
func (f *fakeCommissionRepo) ListActiveUsersByTeam(context.Context, string) ([]model.User, error) {
	return f.users, nil
}
func (f *fakeCommissionRepo) TeamUserIDs(context.Context, string) ([]string, error) {
	return f.teamIDs, nil
}

func principal(id, roleName, teamID string) *ctxs.Principal {
	return &ctxs.Principal{
		UserID: id,
		Name:   id,
		Email:  id + "@example.com",
		Role:   roleName,
		User:   &dto.UserResponse{TeamID: teamID},
	}
}

func boolPtr(v bool) *bool { return &v }

const testMonth = "2026-12"

func salesFixture() *fakeCommissionRepo {
	return &fakeCommissionRepo{
		records: []model.MonthlySalesRecord{
			{ID: "s-self", MonthValue: testMonth, OwnerID: "u1", TeamID: "t1"},
			{ID: "s-mate", MonthValue: testMonth, OwnerID: "u2", TeamID: "t1"},
			{ID: "s-other-team", MonthValue: testMonth, OwnerID: "u9", TeamID: "t2"},
		},
		users:   []model.User{{ID: "u1", Name: "甲", TeamID: "t1"}, {ID: "u2", Name: "乙", TeamID: "t1"}},
		teamIDs: []string{"u1", "u2"},
	}
}

func recordIDs(rows []dto.MonthlySalesRecord) map[string]bool {
	out := make(map[string]bool, len(rows))
	for _, r := range rows {
		out[r.ID] = true
	}
	return out
}

func TestListSalesRecordsSalesSeesOnlySelf(t *testing.T) {
	svc := NewCommissionService(salesFixture())
	got, err := svc.ListSalesRecords(context.Background(), principal("u1", role.Sales, "t1"), testMonth, "")
	if err != nil {
		t.Fatalf("查询: %v", err)
	}
	ids := recordIDs(got.Records)
	if len(ids) != 1 || !ids["s-self"] {
		t.Fatalf("sales 只能看本人，实际 %v", ids)
	}
	if got.CanSelectOwner {
		t.Fatal("sales 不应能选归属人")
	}
	if got.SelectedOwnerID != "u1" {
		t.Fatalf("selectedOwnerId 应为本人，实际 %q", got.SelectedOwnerID)
	}
}

func TestListSalesRecordsManagerSeesTeam(t *testing.T) {
	svc := NewCommissionService(salesFixture())
	got, err := svc.ListSalesRecords(context.Background(), principal("m1", role.Manager, "t1"), testMonth, "")
	if err != nil {
		t.Fatalf("查询: %v", err)
	}
	ids := recordIDs(got.Records)
	if len(ids) != 2 || !ids["s-self"] || !ids["s-mate"] {
		t.Fatalf("manager 应看到本团队两条，实际 %v", ids)
	}
	if ids["s-other-team"] {
		t.Fatal("不应看到别的团队记录")
	}
	if !got.CanSelectOwner {
		t.Fatal("manager 应能选归属人")
	}
	if got.SelectedOwnerID != "all" {
		t.Fatalf("未指定归属人时 selectedOwnerId 应为 all，实际 %q", got.SelectedOwnerID)
	}
	if len(got.Owners) != 2 {
		t.Fatalf("审核人的 owners 应为团队在职账号，实际 %+v", got.Owners)
	}
}

func TestListSalesRecordsManagerForbiddenForOutsider(t *testing.T) {
	svc := NewCommissionService(salesFixture())
	_, err := svc.ListSalesRecords(context.Background(), principal("m1", role.Manager, "t1"), testMonth, "u9")
	if err == nil {
		t.Fatal("指定团队外归属人应报 403")
	}
	if !strings.Contains(err.Error(), commissionSalesRecordForbiddenMsg) {
		t.Fatalf("错误文案应含 %q，实际 %q", commissionSalesRecordForbiddenMsg, err)
	}
}

func TestListSalesRecordsSalesForbiddenForOtherOwner(t *testing.T) {
	svc := NewCommissionService(salesFixture())
	_, err := svc.ListSalesRecords(context.Background(), principal("u1", role.Sales, "t1"), testMonth, "u2")
	if err == nil || !strings.Contains(err.Error(), commissionSalesRecordForbiddenMsg) {
		t.Fatalf("sales 指定他人应报 403，实际 %v", err)
	}
}

func TestListCalculationsSplitsHistory(t *testing.T) {
	repo := &fakeCommissionRepo{
		calcs: []model.CommissionCalculation{
			{ID: "c-cur", MonthValue: testMonth, OwnerID: "u1", TeamID: "t1", IsCurrent: boolPtr(true)},
			{ID: "c-old", MonthValue: testMonth, OwnerID: "u1", TeamID: "t1", IsCurrent: boolPtr(false)},
		},
		items: []model.CommissionItem{
			{ID: "i-cur", CalculationID: "c-cur"},
			{ID: "i-old", CalculationID: "c-old"},
		},
		users:   []model.User{{ID: "u1", TeamID: "t1"}},
		teamIDs: []string{"u1"},
	}
	svc := NewCommissionService(repo)
	got, err := svc.ListCalculations(context.Background(), principal("u1", role.Sales, "t1"), testMonth, "")
	if err != nil {
		t.Fatalf("查询: %v", err)
	}
	if len(got.Calculations) != 1 || got.Calculations[0].ID != "c-cur" {
		t.Fatalf("calculations 只含当前版本，实际 %+v", got.Calculations)
	}
	if len(got.HistoryCalculations) != 1 || got.HistoryCalculations[0].ID != "c-old" {
		t.Fatalf("historyCalculations 应含旧版本，实际 %+v", got.HistoryCalculations)
	}
	if len(got.Items) != 1 || got.Items[0].ID != "i-cur" {
		t.Fatalf("items 只取当前版本的明细，实际 %+v", got.Items)
	}
}

func TestListProductsCanManageByRole(t *testing.T) {
	repo := &fakeCommissionRepo{
		products: []model.CommissionProduct{{ID: "p1", TeamID: "t1"}},
		rules:    []model.CommissionRule{{ID: "r1", ProductID: "p1"}},
		users:    []model.User{{ID: "m1", TeamID: "t1"}},
	}
	svc := NewCommissionService(repo)

	salesRes, err := svc.ListProducts(context.Background(), principal("u1", role.Sales, "t1"))
	if err != nil {
		t.Fatalf("查询: %v", err)
	}
	if salesRes.CanManage || salesRes.CanSelectOwner {
		t.Fatalf("sales 不应能管理或选归属人，实际 %+v", salesRes)
	}

	managerRes, err := svc.ListProducts(context.Background(), principal("m1", role.Manager, "t1"))
	if err != nil {
		t.Fatalf("查询: %v", err)
	}
	if !managerRes.CanManage || !managerRes.CanSelectOwner {
		t.Fatalf("manager 应能管理和选归属人，实际 %+v", managerRes)
	}
	if len(managerRes.Rules) != 1 {
		t.Fatalf("应返回产品对应的规则，实际 %+v", managerRes.Rules)
	}
}

// 默认月份取当月：month 传空时应落到 YYYY-MM。
func TestListSalesRecordsDefaultsToCurrentMonth(t *testing.T) {
	repo := &fakeCommissionRepo{
		records: []model.MonthlySalesRecord{{ID: "now", MonthValue: time.Now().Format("2006-01"), OwnerID: "u1", TeamID: "t1"}},
		users:   []model.User{{ID: "u1", TeamID: "t1"}},
	}
	svc := NewCommissionService(repo)
	got, err := svc.ListSalesRecords(context.Background(), principal("u1", role.Sales, "t1"), "", "")
	if err != nil {
		t.Fatalf("查询: %v", err)
	}
	if len(got.Records) != 1 || got.Records[0].ID != "now" {
		t.Fatalf("缺省应为当月，实际 %+v", got.Records)
	}
}

