package service

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
)

// 供应商 service 单测：fake 仓储守纯函数语义——查重 key 的归一化（删空白 vs 客户的压平）、
// 自动编码顺延、撞码、清洗缺省值、团队资产口径（无可见性过滤）。

// fakeSupplierRepo 记录写入痕迹，数据按团队铺。
type fakeSupplierRepo struct {
	byTeam      map[string][]model.Supplier
	created     *model.Supplier
	updated     *model.Supplier
	deletedIDs  []string
	deleteTeams []string
}

func (f *fakeSupplierRepo) ListByTeam(_ context.Context, teamID string) ([]model.Supplier, error) {
	return f.byTeam[teamID], nil
}

func (f *fakeSupplierRepo) Create(_ context.Context, s *model.Supplier) error {
	cp := *s
	f.created = &cp
	f.byTeam[s.TeamID] = append(f.byTeam[s.TeamID], cp)
	return nil
}

func (f *fakeSupplierRepo) Update(_ context.Context, s *model.Supplier) error {
	cp := *s
	f.updated = &cp
	return nil
}

func (f *fakeSupplierRepo) DeleteByIDs(_ context.Context, teamID string, ids []string) ([]string, error) {
	f.deleteTeams = append(f.deleteTeams, teamID)
	var hit []string
	for _, id := range ids {
		for i, s := range f.byTeam[teamID] {
			if s.ID == id {
				hit = append(hit, id)
				f.byTeam[teamID] = append(f.byTeam[teamID][:i], f.byTeam[teamID][i+1:]...)
				break
			}
		}
	}
	f.deletedIDs = hit
	return hit, nil
}

func supplierActor(teamID string) *ctxs.Principal {
	return &ctxs.Principal{
		UserID: "u-owner",
		Role:   "sales",
		User:   &dto.UserResponse{TeamID: teamID, Role: "sales"},
	}
}

func newSupplierFixture() (*supplierService, *fakeSupplierRepo, *fakeTxManager) {
	repo := &fakeSupplierRepo{
		byTeam: map[string][]model.Supplier{
			"team-s": {
				{ID: "sup-1", TeamID: "team-s", Code: "SUP-0007", Company: "已有供应商", Country: "越南", Grade: "C", Status: "active"},
				{ID: "sup-2", TeamID: "team-s", Code: "WJ-9", Company: "人工码供应商", Country: "美国"},
			},
			"team-x": {
				{ID: "sup-x", TeamID: "team-x", Code: "SUP-0100", Company: "别团队供应商", Country: "越南"},
			},
		},
	}
	txs := &fakeTxManager{}
	return &supplierService{suppliers: repo, txs: txs}, repo, txs
}

// TestSupplierCreateDuplicateKey：查重 key 的归一化是「company 整段删空白 +
// 忽略大小写、country trim + 忽略大小写」；别团队不算。
func TestSupplierCreateDuplicateKey(t *testing.T) {
	svc, repo, txs := newSupplierFixture()
	actor := supplierActor("team-s")

	// 同团队「已有 供应商」（删空白后 = 已有供应商）+ 同国家 → 409。
	_, err := svc.Create(context.Background(), actor, supplierCreateReq("已有 供应商", "越南", ""))
	if httpStatus(err) != 409 || !strings.Contains(err.Error(), "供应商已存在：「已有供应商」（越南）已在供应商库里") {
		t.Fatalf("查重 = %v", err)
	}
	if txs.calls != 0 {
		t.Errorf("查重失败不应进事务，进 %d 次", txs.calls)
	}

	// 别团队的同名同国家 → 放行，自动编码从已有集合顺延（SUP-0007 → SUP-0008）。
	out, err := svc.Create(context.Background(), actor, supplierCreateReq("别团队供应商", "越南", ""))
	if err != nil {
		t.Fatalf("别团队同名应放行: %v", err)
	}
	if out.Supplier.Code != "SUP-0008" {
		t.Errorf("自动编码 = %s，want SUP-0008（只认 SUP- 前缀顺延）", out.Supplier.Code)
	}
	if repo.created == nil || repo.created.OwnerID != "u-owner" || repo.created.TeamID != "team-s" {
		t.Errorf("归属 = %+v", repo.created)
	}
}

// TestSupplierCreateAutoCode：人工码不参与顺延；撞码回 SUPPLIER_CODE_DUPLICATE。
func TestSupplierCreateAutoCode(t *testing.T) {
	svc, _, txs := newSupplierFixture()
	actor := supplierActor("team-s")

	// 人工码 WJ-9 已存在，不影响自动码顺延（仍是 0008 而不是 0010）。
	out, err := svc.Create(context.Background(), actor, supplierCreateReq("新供应商", "泰国", ""))
	if err != nil || out.Supplier.Code != "SUP-0008" {
		t.Fatalf("自动编码 = %s (err=%v)", out.Supplier.Code, err)
	}

	// 人工码撞号 → 409 专属文案。
	_, err = svc.Create(context.Background(), actor, supplierCreateReq("撞码供应商", "泰国", "sup-0007"))
	if httpStatus(err) != 409 || !strings.Contains(err.Error(), "供应商编码「SUP-0007」已被占用") {
		t.Fatalf("撞码 = %v", err)
	}
	if txs.calls != 1 {
		t.Errorf("只有第一次创建应进事务，进 %d 次", txs.calls)
	}
}

// TestSupplierCreateDefaults：清洗与缺省值——grade 非法回 C、status 非法回 active、
// source 缺省「手动新增」、全名回落简称、编码清洗大写。
func TestSupplierCreateDefaults(t *testing.T) {
	svc, repo, _ := newSupplierFixture()
	actor := supplierActor("team-s")

	out, err := svc.Create(context.Background(), actor, supplierCreateReq("  新厂  ", "", "  wj_01  "))
	if err != nil {
		t.Fatalf("创建: %v", err)
	}
	got := out.Supplier
	if got.Company != "新厂" {
		t.Errorf("company = %q", got.Company)
	}
	if got.CompanyFullName != "新厂" {
		t.Errorf("全名应回落简称 = %q", got.CompanyFullName)
	}
	if got.Code != "WJ_01" {
		t.Errorf("编码清洗 = %q，want WJ_01（大写化）", got.Code)
	}
	if got.Grade != "C" || got.Status != "active" || got.Source != "手动新增" {
		t.Errorf("缺省值 = %s / %s / %s", got.Grade, got.Status, got.Source)
	}
	if got.LeadTimeDays != 0 {
		t.Errorf("交货周期缺省 = %d", got.LeadTimeDays)
	}
	_ = repo
}

// TestSupplierUpdateKeepsFields：PATCH 未提交字段保留原值、code 空串保留原编码。
func TestSupplierUpdateKeepsFields(t *testing.T) {
	svc, repo, txs := newSupplierFixture()
	actor := supplierActor("team-s")

	code := ""
	status := "paused"
	emptyName := ""
	out, err := svc.Update(context.Background(), actor, "sup-1", SupplierUpdateReq(
		&code, &status, &emptyName))
	if err != nil {
		t.Fatalf("更新: %v", err)
	}
	got := out.Supplier
	if got.Code != "SUP-0007" {
		t.Errorf("空编码应保留原值 = %q", got.Code)
	}
	if got.Status != "paused" || got.Company != "已有供应商" || got.Country != "越南" || got.Grade != "C" {
		t.Errorf("未提交字段被改 = %+v", got)
	}
	if repo.updated == nil {
		t.Errorf("未走仓储更新")
	}
	if txs.calls != 1 {
		t.Errorf("更新应进 1 次事务，进 %d 次", txs.calls)
	}
}

// TestSupplierUpdateNotFound：跨团队与不存在的 id 一律 404（团队资产口径，无 409）。
func TestSupplierUpdateNotFound(t *testing.T) {
	svc, _, _ := newSupplierFixture()
	actor := supplierActor("team-s")

	_, err := svc.Update(context.Background(), actor, "sup-x", SupplierUpdateReq(nil, nil, nil))
	if httpStatus(err) != 404 || !strings.Contains(err.Error(), supplierNotFoundMsg) {
		t.Fatalf("跨团队更新 = %v", err)
	}
	_, err = svc.Update(context.Background(), actor, "sup-none", SupplierUpdateReq(nil, nil, nil))
	if httpStatus(err) != 404 {
		t.Fatalf("不存在 = %v", err)
	}
}

// TestSupplierBulkDeleteTeamScope：删除只按团队过滤，同事录入的同团队供应商也在口径内；
// 一条都删不到 → 404；deleted 是 id 数组。
func TestSupplierBulkDeleteTeamScope(t *testing.T) {
	svc, repo, txs := newSupplierFixture()
	actor := supplierActor("team-s")

	out, err := svc.BulkDelete(context.Background(), actor,
		SupplierBulkReq("sup-1", "sup-1", "sup-none"))
	if err != nil {
		t.Fatalf("删除: %v", err)
	}
	if len(out.Deleted) != 1 || out.Deleted[0] != "sup-1" {
		t.Fatalf("deleted = %v", out.Deleted)
	}
	// 剩余列表是删除后的团队全量。
	if len(out.Suppliers) != 1 || out.Suppliers[0].ID != "sup-2" {
		t.Errorf("剩余列表 = %+v", out.Suppliers)
	}
	if repo.deleteTeams[0] != "team-s" {
		t.Errorf("删除团队 = %q", repo.deleteTeams[0])
	}
	if txs.calls != 1 {
		t.Errorf("删除应进 1 次事务，进 %d 次", txs.calls)
	}

	// 只有不存在的 → 404。
	_, err = svc.BulkDelete(context.Background(), actor, SupplierBulkReq("sup-none"))
	if httpStatus(err) != 404 || !strings.Contains(err.Error(), supplierBulkNoDelMsg) {
		t.Fatalf("无可删 = %v", err)
	}
}

// TestSupplierListEmpty：无团队身份返回空列表而不是报错。
func TestSupplierListEmpty(t *testing.T) {
	svc, _, _ := newSupplierFixture()
	actor := supplierActor("")
	out, err := svc.List(context.Background(), actor)
	if err != nil || len(out.Suppliers) != 0 {
		t.Fatalf("空团队 = %v (err=%v)", out, err)
	}
}

// ---- 测试小工具：把可变字段拼成 dto 请求，避免每个用例手写整个结构体 ----

// supplierCreateReq 拼创建请求（company/country/code 三项，其余走缺省）。
func supplierCreateReq(company, country, code string) dto.SupplierCreateRequest {
	return dto.SupplierCreateRequest{Company: company, Country: country, Code: code}
}

// SupplierUpdateReq 拼 PATCH 请求，指针字段可空。
func SupplierUpdateReq(code, status, companyFullName *string) dto.SupplierUpdateRequest {
	return dto.SupplierUpdateRequest{Code: code, Status: status, CompanyFullName: companyFullName}
}

// SupplierBulkReq 拼批量删除请求。
func SupplierBulkReq(ids ...string) dto.SupplierBulkDeleteRequest {
	return dto.SupplierBulkDeleteRequest{IDs: ids}
}

// httpStatus 取业务错误的 HTTP 状态码（errs.Error 才有，其余按 500）。
func httpStatus(err error) int {
	var e *errs.Error
	if ok := errors.As(err, &e); ok {
		return e.StatusCode()
	}
	return http.StatusInternalServerError
}
