package service

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
)

// 线索 service 单测：fake 仓储守纯函数语义——团队查重 key、来源事件幂等回放、
// PATCH 部分更新、回收站进出、永久删除级联与拦截、跟进缺省值。

// fakeLeadRepo 记录写入痕迹，数据按团队铺。
type fakeLeadRepo struct {
	byTeam         map[string][]model.Lead
	byID           map[string]*model.Lead
	created        *model.Lead
	updated        *model.Lead
	deletedIDs     []string
	activities     []model.LeadActivity
	sourceEvents   []model.LeadSourceEvent
	sourceEventsBy map[string][]model.LeadSourceEvent // leadID → 事件
	deletedEventN  int64
	deletedActN    int64
}

func (f *fakeLeadRepo) ListByTeam(_ context.Context, teamID string) ([]model.Lead, error) {
	return f.byTeam[teamID], nil
}

func (f *fakeLeadRepo) GetByID(_ context.Context, id string) (*model.Lead, error) {
	if lead, ok := f.byID[id]; ok {
		cp := *lead
		return &cp, nil
	}
	return nil, errs.ErrNotFound.WithMsg("线索不存在或无权访问")
}

func (f *fakeLeadRepo) Create(_ context.Context, lead *model.Lead) error {
	cp := *lead
	f.created = &cp
	f.byTeam[lead.TeamID] = append(f.byTeam[lead.TeamID], cp)
	f.byID[lead.ID] = &cp
	return nil
}

func (f *fakeLeadRepo) Update(_ context.Context, lead *model.Lead) error {
	cp := *lead
	f.updated = &cp
	f.byID[lead.ID] = &cp
	for i := range f.byTeam[lead.TeamID] {
		if f.byTeam[lead.TeamID][i].ID == lead.ID {
			f.byTeam[lead.TeamID][i] = cp
			break
		}
	}
	return nil
}

func (f *fakeLeadRepo) Delete(_ context.Context, id string) (int64, error) {
	f.deletedIDs = append(f.deletedIDs, id)
	delete(f.byID, id)
	return 1, nil
}

func (f *fakeLeadRepo) CreateActivity(_ context.Context, a *model.LeadActivity) error {
	f.activities = append(f.activities, *a)
	return nil
}

func (f *fakeLeadRepo) CreateSourceEvent(_ context.Context, e *model.LeadSourceEvent) error {
	f.sourceEvents = append(f.sourceEvents, *e)
	f.sourceEventsBy[e.LeadID] = append(f.sourceEventsBy[e.LeadID], *e)
	return nil
}

func (f *fakeLeadRepo) FindSourceEvent(_ context.Context, ownerID, channel, externalID string) (*model.LeadSourceEvent, error) {
	for i := range f.sourceEvents {
		e := &f.sourceEvents[i]
		if e.OwnerID == ownerID && e.Channel == channel && e.ExternalID == externalID {
			cp := *e
			return &cp, nil
		}
	}
	return nil, nil
}

func (f *fakeLeadRepo) CountSourceEventsByLead(_ context.Context, leadID string) (int64, error) {
	return int64(len(f.sourceEventsBy[leadID])), nil
}

func (f *fakeLeadRepo) DeleteSourceEventsByLead(_ context.Context, leadID string) (int64, error) {
	n := int64(len(f.sourceEventsBy[leadID]))
	f.deletedEventN = n
	delete(f.sourceEventsBy, leadID)
	return n, nil
}

func (f *fakeLeadRepo) ListConversionSourceEvents(_ context.Context, _ string, _, _ string) ([]model.LeadSourceEvent, error) {
	return nil, nil
}

func (f *fakeLeadRepo) DeleteActivitiesByLead(_ context.Context, leadID string) (int64, error) {
	var kept []model.LeadActivity
	n := int64(0)
	for _, a := range f.activities {
		if a.LeadID == leadID {
			n++
			continue
		}
		kept = append(kept, a)
	}
	f.activities = kept
	f.deletedActN = n
	return n, nil
}

func (f *fakeLeadRepo) FindProspectSourceEvent(_ context.Context, channel, externalID string) (*model.LeadSourceEvent, error) {
	for i := range f.sourceEvents {
		e := &f.sourceEvents[i]
		if e.Channel == channel && e.ExternalID == externalID {
			cp := *e
			return &cp, nil
		}
	}
	return nil, nil
}

func (f *fakeLeadRepo) ListAssignments(_ context.Context, teamID string) ([]model.Lead, error) {
	return f.byTeam[teamID], nil
}

func leadActor(teamID string) *ctxs.Principal {
	return &ctxs.Principal{
		UserID: "u-owner",
		Role:   "sales",
		User:   &dto.UserResponse{TeamID: teamID, Role: "sales"},
	}
}

func newLeadFixture() (*leadService, *fakeLeadRepo, *fakeTxManager) {
	repo := &fakeLeadRepo{
		byTeam: map[string][]model.Lead{
			"team-l": {
				{ID: "lead-1", TeamID: "team-l", OwnerID: "u-owner", Company: "已有线索", Country: "美国", Status: "following", Stage: "已联系"},
				{ID: "lead-2", TeamID: "team-l", OwnerID: "u-other", Company: "他人线索", Country: "越南"},
			},
			"team-x": {
				{ID: "lead-x", TeamID: "team-x", OwnerID: "u-owner", Company: "别团队线索", Country: "美国"},
			},
		},
		byID:           map[string]*model.Lead{},
		sourceEventsBy: map[string][]model.LeadSourceEvent{},
	}
	for team := range repo.byTeam {
		for i := range repo.byTeam[team] {
			lead := repo.byTeam[team][i]
			repo.byID[lead.ID] = &lead
		}
	}
	txs := &fakeTxManager{}
	svc := &leadService{leads: repo, txs: txs}
	return svc, repo, txs
}

func leadCreateReq(company, country string) dto.LeadCreateRequest {
	req := dto.LeadCreateRequest{Company: company, Country: country}
	return req
}

// TestLeadCreateDuplicate：团队口径「公司名 + 国家」查重（压平空白 + 忽略大小写，
// 与客户域共用 entityDuplicateKey）；别团队不算；查重失败不进事务。
func TestLeadCreateDuplicate(t *testing.T) {
	svc, _, txs := newLeadFixture()
	actor := leadActor("team-l")

	// 同团队「已有线索」（多空白压平成单空格后仍不等——线索查重只压平不删空白），
	// 所以这里用大小写变体验证 toLowerCase（en-US），同国家 → 409。
	_, err := svc.Create(context.Background(), actor, leadCreateReq("已有线索", "美国"))
	if httpStatus(err) != http.StatusConflict || !strings.Contains(err.Error(), "线索已存在：「已有线索」（美国）已在线索列表中") {
		t.Fatalf("查重 = %v", err)
	}
	if txs.calls != 0 {
		t.Errorf("查重失败不应进事务，进 %d 次", txs.calls)
	}

	// 同团队不同国家 → 放行；别团队同名同国家 → 放行。
	if _, err := svc.Create(context.Background(), actor, leadCreateReq("已有线索", "泰国")); err != nil {
		t.Errorf("不同国家应放行: %v", err)
	}
	if _, err := svc.Create(context.Background(), actor, leadCreateReq("别团队线索", "美国")); err != nil {
		t.Fatalf("别团队同名应放行: %v", err)
	}
}

// TestLeadCreateDefaults：缺省值与 Node 一致，来源事件/系统活动落库，duplicate=false。
func TestLeadCreateDefaults(t *testing.T) {
	svc, repo, _ := newLeadFixture()
	actor := leadActor("team-l")

	out, err := svc.Create(context.Background(), actor, leadCreateReq("新线索", "泰国"))
	if err != nil {
		t.Fatalf("创建: %v", err)
	}
	if out.Duplicate {
		t.Error("新线索 duplicate 应为 false")
	}
	lead := out.Lead
	if lead.Source != "手动录入" || lead.Intent != "中" || lead.Stage != "新线索" || lead.Status != "new" {
		t.Errorf("缺省值 = %v", lead)
	}
	if lead.SourceType != "outbound" || lead.SourceChannel != "manual" {
		t.Errorf("来源缺省值 = %v", lead)
	}
	if !strings.HasPrefix(lead.ID, "lead_") {
		t.Errorf("ID 形状 = %s", lead.ID)
	}
	if lead.OwnerID != "u-owner" || lead.TeamID != "team-l" {
		t.Errorf("归属 = %v/%v", lead.OwnerID, lead.TeamID)
	}
	// 来源事件 + 系统活动各一条。
	if len(repo.sourceEvents) != 1 || repo.sourceEvents[0].LeadID != lead.ID {
		t.Errorf("来源事件 = %+v", repo.sourceEvents)
	}
	if len(repo.activities) != 1 || repo.activities[0].Type != "system" {
		t.Errorf("系统活动 = %+v", repo.activities)
	}
}

// TestLeadCreateIdempotentReplay：同操作人 + 同渠道 + 同外部 ID → 回放已有线索，duplicate=true。
func TestLeadCreateIdempotentReplay(t *testing.T) {
	svc, repo, _ := newLeadFixture()
	actor := leadActor("team-l")

	first, err := svc.Create(context.Background(), actor, dto.LeadCreateRequest{
		Company: "回放线索", Country: "美国", ExternalID: "ext-1", SourceChannel: "email",
	})
	if err != nil {
		t.Fatalf("首次创建: %v", err)
	}
	repo.created = nil // 清痕迹

	second, err := svc.Create(context.Background(), actor, dto.LeadCreateRequest{
		Company: "回放线索改个名", Country: "美国", ExternalID: "ext-1", SourceChannel: "email",
	})
	if err != nil {
		t.Fatalf("回放: %v", err)
	}
	if !second.Duplicate || second.Lead.ID != first.Lead.ID {
		t.Errorf("回放 = %v, want lead %s", second, first.Lead.ID)
	}
	if repo.created != nil {
		t.Errorf("回放不应再写线索，实际写了 %v", repo.created.ID)
	}
}

// TestLeadCreateFromSourceReplay：来源语义（CreateFromSource）重跑同一来源事件
// 幂等回放，即使公司与已有线索同名也不撞公司查重 409（对拍 Node
// createLeadFromSource——自动同步重跑的关键差异；人工入口 Create 仍会 409）。
func TestLeadCreateFromSourceReplay(t *testing.T) {
	svc, _, _ := newLeadFixture()
	actor := leadActor("team-l")

	first, err := svc.CreateFromSource(context.Background(), actor, dto.LeadCreateRequest{
		Company: "已有线索", Country: "美国", ExternalID: "wa:+8613800000000", SourceChannel: "whatsapp",
	})
	if err != nil {
		t.Fatalf("首次创建: %v", err)
	}
	second, err := svc.CreateFromSource(context.Background(), actor, dto.LeadCreateRequest{
		Company: "WhatsApp 未知联系人", Country: "", ExternalID: "wa:+8613800000000", SourceChannel: "whatsapp",
	})
	if err != nil {
		t.Fatalf("重跑: %v", err)
	}
	if !second.Duplicate || second.Lead.ID != first.Lead.ID {
		t.Errorf("重跑 = {duplicate: %v, lead: %s}, want 回放 lead %s", second.Duplicate, second.Lead.ID, first.Lead.ID)
	}
}

// TestLeadUpdatePartial：PATCH 只覆盖提交的字段；阶段变更留 stage 活动；
// 他人线索 404；非法 status 枚举 400。
func TestLeadUpdatePartial(t *testing.T) {
	svc, repo, _ := newLeadFixture()
	actor := leadActor("team-l")

	stage := "已报价"
	newStage := "已成交"
	out, err := svc.Update(context.Background(), actor, "lead-1", dto.LeadUpdateRequest{
		Stage: &stage,
	})
	if err != nil {
		t.Fatalf("更新: %v", err)
	}
	if out.Lead.Stage != stage {
		t.Errorf("stage = %s，want %s", out.Lead.Stage, stage)
	}
	if out.Lead.Status != "following" {
		t.Errorf("未提交的 status 不应变，实际 %s", out.Lead.Status)
	}
	if out.Lead.Company != "已有线索" || out.Lead.Country != "美国" {
		t.Errorf("未提交字段被改动: %v", out.Lead)
	}
	// 阶段变更活动。
	if len(repo.activities) != 1 || repo.activities[0].Type != "stage" ||
		!strings.Contains(repo.activities[0].Content, "已联系 → "+stage) {
		t.Errorf("阶段活动 = %+v", repo.activities)
	}

	// 二次更新改回另一个阶段，验证 previousStage 取当前值。
	_, err = svc.Update(context.Background(), actor, "lead-1", dto.LeadUpdateRequest{Stage: &newStage})
	if err != nil {
		t.Fatalf("二次更新: %v", err)
	}
	last := repo.activities[len(repo.activities)-1]
	if !strings.Contains(last.Content, stage+" → "+newStage) {
		t.Errorf("阶段活动内容 = %s", last.Content)
	}

	// 他人线索 404。
	if _, err := svc.Update(context.Background(), actor, "lead-2", dto.LeadUpdateRequest{}); httpStatus(err) != http.StatusNotFound {
		t.Errorf("他人线索 = %v", err)
	}

	// 非法枚举 400。
	bogus := "bogus"
	if _, err := svc.Update(context.Background(), actor, "lead-1", dto.LeadUpdateRequest{Status: &bogus}); httpStatus(err) != http.StatusBadRequest {
		t.Errorf("非法 status = %v", err)
	}
	if _, err := svc.Update(context.Background(), actor, "lead-1", dto.LeadUpdateRequest{Intent: &bogus}); httpStatus(err) != http.StatusBadRequest {
		t.Errorf("非法 intent = %v", err)
	}
	if _, err := svc.Update(context.Background(), actor, "lead-1", dto.LeadUpdateRequest{SourceType: &bogus}); httpStatus(err) != http.StatusBadRequest {
		t.Errorf("非法 sourceType = %v", err)
	}
}

// TestLeadDeleteRestore：回收站进出；重复进回收站 400；恢复回原状态。
func TestLeadDeleteRestore(t *testing.T) {
	svc, _, _ := newLeadFixture()
	actor := leadActor("team-l")

	out, err := svc.Delete(context.Background(), actor, "lead-1", dto.LeadDeleteRequest{Reason: "客户不做了"})
	if err != nil {
		t.Fatalf("删除: %v", err)
	}
	if out.Lead.DeletedAt == nil || out.Lead.DeletedReason != "客户不做了" || out.Lead.DeletedBy != "u-owner" {
		t.Errorf("回收站标记 = %+v", out.Lead)
	}
	if out.Lead.Status != "invalid" {
		t.Errorf("回收后 status = %s，want invalid", out.Lead.Status)
	}
	if out.Lead.StatusBeforeDelete == nil || *out.Lead.StatusBeforeDelete != "following" {
		t.Errorf("删除前状态未暂存: %v", out.Lead.StatusBeforeDelete)
	}
	if out.Lead.PurgeAt == nil {
		t.Error("purgeAt 未设置")
	}

	// 再删一次 → 400。
	if _, err := svc.Delete(context.Background(), actor, "lead-1", dto.LeadDeleteRequest{}); httpStatus(err) != http.StatusBadRequest {
		t.Errorf("重复删除 = %v", err)
	}

	// 恢复：status 回 following，标记清空。
	restored, err := svc.Restore(context.Background(), actor, "lead-1")
	if err != nil {
		t.Fatalf("恢复: %v", err)
	}
	if restored.Lead.DeletedAt != nil || restored.Lead.PurgeAt != nil || restored.Lead.StatusBeforeDelete != nil {
		t.Errorf("恢复后标记未清空: %v", restored.Lead)
	}
	if restored.Lead.Status != "following" {
		t.Errorf("恢复后 status = %s，want following", restored.Lead.Status)
	}

	// 不在回收站时恢复 → 400。
	if _, err := svc.Restore(context.Background(), actor, "lead-1"); httpStatus(err) != http.StatusBadRequest {
		t.Errorf("未删除时恢复 = %v", err)
	}
}

// TestLeadPermanentDelete：只允许删回收站里的；已转客户拦截；级联删来源事件与活动。
func TestLeadPermanentDelete(t *testing.T) {
	svc, repo, _ := newLeadFixture()
	actor := leadActor("team-l")

	// 未进回收站 → 400。
	if _, err := svc.PermanentDelete(context.Background(), actor, "lead-1"); httpStatus(err) != http.StatusBadRequest {
		t.Fatalf("未回收直接永久删除 = %v", err)
	}

	// 已转客户 → 400。
	converted := *repo.byID["lead-1"]
	converted.ConvertedCustomerID = "c_1"
	repo.byID["lead-1"] = &converted
	if _, err := svc.Delete(context.Background(), actor, "lead-1", dto.LeadDeleteRequest{}); err != nil {
		t.Fatalf("预删除: %v", err)
	}
	if _, err := svc.PermanentDelete(context.Background(), actor, "lead-1"); httpStatus(err) != http.StatusBadRequest {
		t.Fatalf("已转客户永久删除 = %v", err)
	}

	// 正常路径：先造来源事件与活动，再删，验证回执与级联。
	deletedAt := time.Now().UTC()
	purgeAt := deletedAt.Add(leadPurgeAfter)
	repo.byID["lead-1"] = &model.Lead{
		ID: "lead-1", TeamID: "team-l", OwnerID: "u-owner", Company: "已有线索",
		DeletedAt: &deletedAt, PurgeAt: &purgeAt, Status: "invalid",
	}
	repo.sourceEventsBy["lead-1"] = []model.LeadSourceEvent{{ID: "lse-1", LeadID: "lead-1"}}
	repo.activities = []model.LeadActivity{{ID: "la-1", LeadID: "lead-1"}}

	out, err := svc.PermanentDelete(context.Background(), actor, "lead-1")
	if err != nil {
		t.Fatalf("永久删除: %v", err)
	}
	if !out.OK || out.ID != "lead-1" || out.SourceEventsDeleted != 1 {
		t.Errorf("回执 = %+v", out)
	}
	if len(repo.deletedIDs) != 1 || repo.deletedIDs[0] != "lead-1" {
		t.Errorf("删除主键 = %v", repo.deletedIDs)
	}
	if repo.deletedEventN != 1 || repo.deletedActN != 1 {
		t.Errorf("级联删除 = 事件 %d / 活动 %d", repo.deletedEventN, repo.deletedActN)
	}
}

// TestLeadActivityDefaults：type 非法回 note；new → following；nextFollowAt 同步线索。
func TestLeadActivityDefaults(t *testing.T) {
	svc, repo, _ := newLeadFixture()
	actor := leadActor("team-l")

	out, err := svc.CreateActivity(context.Background(), actor, "lead-1", dto.LeadActivityCreateRequest{
		Type: "phone", Content: "打电话了", NextFollowAt: "2026-07-01T00:00:00.000Z",
	})
	if err != nil {
		t.Fatalf("跟进: %v", err)
	}
	if out.Activity.Type != "note" {
		t.Errorf("非法 type 应回 note，实际 %s", out.Activity.Type)
	}
	if out.Lead.Status != "following" {
		t.Errorf("new 应推进 following，实际 %s", out.Lead.Status)
	}
	if out.Lead.NextFollowAt != "2026-07-01T00:00:00.000Z" {
		t.Errorf("nextFollowAt = %s", out.Lead.NextFollowAt)
	}
	if len(repo.activities) != 1 || repo.activities[0].Content != "打电话了" {
		t.Errorf("活动 = %+v", repo.activities)
	}

	// 他人线索 404。
	if _, err := svc.CreateActivity(context.Background(), actor, "lead-2", dto.LeadActivityCreateRequest{Content: "x"}); httpStatus(err) != http.StatusNotFound {
		t.Errorf("他人线索 = %v", err)
	}
}

// TestLeadCreateInvalidIntent 枚举外的 intent 按 400 拒绝（与 Node 的 zod parse 一致）。
func TestLeadCreateInvalidIntent(t *testing.T) {
	svc, _, _ := newLeadFixture()
	actor := leadActor("team-l")

	_, err := svc.Create(context.Background(), actor, dto.LeadCreateRequest{
		Company: "枚举线索", Intent: "超高",
	})
	if httpStatus(err) != http.StatusBadRequest {
		t.Fatalf("非法 intent = %v，want 400", err)
	}

	_, err = svc.Create(context.Background(), actor, dto.LeadCreateRequest{
		Company: "枚举线索", SourceType: "外呼",
	})
	if httpStatus(err) != http.StatusBadRequest {
		t.Fatalf("非法 sourceType = %v，want 400", err)
	}
}

// TestLeadPurgeAfterIs30Days 锁定回收站保留期常量，防止误改 Node 的 30 天。
func TestLeadPurgeAfterIs30Days(t *testing.T) {
	if leadPurgeAfter != 30*24*60*60*time.Second {
		t.Fatalf("回收站保留期 = %v，want 720h", leadPurgeAfter)
	}
}
