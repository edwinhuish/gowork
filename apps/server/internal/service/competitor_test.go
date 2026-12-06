package service

// 本文件守住竞争对手与案例的可见性（canSeeOwner）与可空列序列化（NULL 原样输出）。

import (
	"context"
	"testing"
	"time"

	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/pkg/role"
)

type fakeCompetitorRepo struct{ byTeam map[string][]model.Competitor }

func (f *fakeCompetitorRepo) ListByTeam(_ context.Context, teamID string) ([]model.Competitor, error) {
	return f.byTeam[teamID], nil
}

func (f *fakeCompetitorRepo) GetByID(context.Context, string) (*model.Competitor, error) {
	return nil, errs.ErrNotFound
}

func (f *fakeCompetitorRepo) Create(context.Context, *model.Competitor) error { return nil }

func (f *fakeCompetitorRepo) Update(context.Context, *model.Competitor) error { return nil }

type fakeCaseStudyRepo struct{ byTeam map[string][]model.CaseStudy }

func (f *fakeCaseStudyRepo) ListByTeam(_ context.Context, teamID string) ([]model.CaseStudy, error) {
	return f.byTeam[teamID], nil
}

func (f *fakeCaseStudyRepo) GetByID(context.Context, string) (*model.CaseStudy, error) {
	return nil, errs.ErrNotFound
}

func (f *fakeCaseStudyRepo) Create(context.Context, *model.CaseStudy) error { return nil }

func (f *fakeCaseStudyRepo) Update(context.Context, *model.CaseStudy) error { return nil }

func TestCompetitorListScope(t *testing.T) {
	svc := &competitorService{competitors: &fakeCompetitorRepo{byTeam: map[string][]model.Competitor{
		"team-a": {
			{ID: "cp-own", Company: "本人", OwnerID: "u-sales", TeamID: "team-a"},
			{ID: "cp-mate", Company: "同事", OwnerID: "u-mate", TeamID: "team-a"},
		},
	}}}
	actor := scopeActor("u-sales", "team-a", role.Sales, "")

	list, err := svc.List(context.Background(), actor)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 1 || list[0].ID != "cp-own" {
		t.Fatalf("sales 应只看本人，实际 %+v", list)
	}

	platform := scopeActor("u-op", "", role.SuperAdmin, "")
	list, err = svc.List(context.Background(), platform)
	if err != nil {
		t.Fatalf("平台身份 List: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("平台身份应为空，实际 %d", len(list))
	}
}

func TestCaseStudyListScope(t *testing.T) {
	svc := &caseStudyService{caseStudies: &fakeCaseStudyRepo{byTeam: map[string][]model.CaseStudy{
		"team-a": {
			{ID: "cs-own", Title: "本人", OwnerID: "u-sales", TeamID: "team-a"},
			{ID: "cs-mate", Title: "同事", OwnerID: "u-mate", TeamID: "team-a"},
		},
	}}}
	actor := scopeActor("u-sales", "team-a", role.Sales, "")

	list, err := svc.List(context.Background(), actor)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 1 || list[0].ID != "cs-own" {
		t.Fatalf("sales 应只看本人，实际 %+v", list)
	}
}

// TestCompetitorToResponseNulls 验证可空列为 NULL 时输出 nil（JSON null）。
func TestCompetitorToResponseNulls(t *testing.T) {
	ts := time.Date(2026, 5, 6, 7, 8, 9, 0, time.UTC)
	c := model.Competitor{
		ID:          "cp1",
		Company:     "EuroLift",
		ThreatLevel: strPtr("high"),
		OwnerID:     "u1",
		TeamID:      "t1",
		UpdatedAt:   &ts,
	}
	got := competitorToResponse(&c)
	if got.Country != nil || got.Segment != nil || got.Strengths != nil {
		t.Fatalf("可空列应为 nil: %+v", got)
	}
	if got.ThreatLevel == nil || *got.ThreatLevel != "high" {
		t.Fatalf("threatLevel = %v", got.ThreatLevel)
	}
	if got.UpdatedAt == nil || *got.UpdatedAt != "2026-05-06T07:08:09.000Z" {
		t.Fatalf("updatedAt = %v", got.UpdatedAt)
	}
}

// TestCaseStudyToResponseNulls 验证列改名与 NULL 处理。
func TestCaseStudyToResponseNulls(t *testing.T) {
	c := model.CaseStudy{
		ID:       "cs1",
		Title:    "案例",
		Result:   strPtr("翻倍"),
		OwnerID:  "u1",
		TeamID:   "t1",
		Customer: nil,
	}
	got := caseStudyToResponse(&c)
	if got.Result == nil || *got.Result != "翻倍" {
		t.Fatalf("result = %v", got.Result)
	}
	if got.Customer != nil || got.ReusablePoints != nil || got.Status != nil {
		t.Fatalf("可空列应为 nil: %+v", got)
	}
	if got.UpdatedAt != nil {
		t.Fatalf("空 updatedAt 应为 nil")
	}
}
