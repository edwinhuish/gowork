package repository_test

// 本文件守住 PlanTemplateRepository 的查询语义：团队隔离、sort_order ASC / updated_at DESC。

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"gorm.io/gorm"

	"example.com/app/internal/config"
	"example.com/app/internal/infra/database"
	"example.com/app/internal/model"
	"example.com/app/internal/repository"
)

type planTemplateFixture struct {
	db        *gorm.DB
	templates repository.PlanTemplateRepository
}

func newPlanTemplateFixture(t *testing.T) planTemplateFixture {
	t.Helper()

	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)",
		filepath.Join(t.TempDir(), "plan-template.db"))

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	db, err := database.Open(config.Database{Driver: config.DriverSQLite, DSN: dsn, LogLevel: "silent"}, log)
	if err != nil {
		t.Fatalf("打开测试库: %v", err)
	}
	t.Cleanup(func() { _ = database.Close(db) })

	if err := db.AutoMigrate(&model.PlanTemplate{}); err != nil {
		t.Fatalf("建表: %v", err)
	}
	return planTemplateFixture{db: db, templates: repository.NewPlanTemplateRepository(db)}
}

func (f planTemplateFixture) mustCreate(t *testing.T, v any) {
	t.Helper()
	if err := f.db.Create(v).Error; err != nil {
		t.Fatalf("插入测试数据: %v", err)
	}
}

// TestPlanTemplateListByTeam 验证按团队取全集且不串团队。
func TestPlanTemplateListByTeam(t *testing.T) {
	f := newPlanTemplateFixture(t)
	now := time.Now().UTC()
	f.mustCreate(t, &model.PlanTemplate{ID: "t1", Section: "execution", Title: "甲", Priority: "normal", OwnerID: "u1", TeamID: "team-a", UpdatedAt: &now})
	f.mustCreate(t, &model.PlanTemplate{ID: "t2", Section: "knowledge", Title: "乙", Priority: "normal", OwnerID: "u2", TeamID: "team-a", UpdatedAt: &now})
	f.mustCreate(t, &model.PlanTemplate{ID: "t3", Section: "execution", Title: "丙", Priority: "normal", OwnerID: "u1", TeamID: "team-b", UpdatedAt: &now})

	list, err := f.templates.ListByTeam(context.Background(), "team-a")
	if err != nil {
		t.Fatalf("ListByTeam: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("team-a 应返回 2 条，实际 %d", len(list))
	}
	got := map[string]bool{}
	for _, item := range list {
		got[item.ID] = true
	}
	if !got["t1"] || !got["t2"] || got["t3"] {
		t.Fatalf("团队隔离有误: %v", got)
	}
}

// TestPlanTemplateListOrder 验证 sort_order ASC、同序内 updated_at DESC。
func TestPlanTemplateListOrder(t *testing.T) {
	f := newPlanTemplateFixture(t)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	older := base
	newer := base.Add(time.Hour)
	// sort_order 更小者在前：先 0（新/旧两条依 updated_at 倒序），再 5。
	f.mustCreate(t, &model.PlanTemplate{ID: "s0-old", Section: "knowledge", Title: "旧", Priority: "normal", SortOrder: 0, OwnerID: "u1", TeamID: "tm", UpdatedAt: &older})
	f.mustCreate(t, &model.PlanTemplate{ID: "s0-new", Section: "knowledge", Title: "新", Priority: "normal", SortOrder: 0, OwnerID: "u1", TeamID: "tm", UpdatedAt: &newer})
	f.mustCreate(t, &model.PlanTemplate{ID: "s5", Section: "knowledge", Title: "后", Priority: "normal", SortOrder: 5, OwnerID: "u1", TeamID: "tm", UpdatedAt: &newer})

	list, err := f.templates.ListByTeam(context.Background(), "tm")
	if err != nil {
		t.Fatalf("ListByTeam: %v", err)
	}
	want := []string{"s0-new", "s0-old", "s5"}
	if len(list) != len(want) {
		t.Fatalf("条数 = %d，期望 %d", len(list), len(want))
	}
	for i := range want {
		if list[i].ID != want[i] {
			t.Fatalf("顺序 = %v，期望 %v", idsOf(list), want)
		}
	}
}

func idsOf(list []model.PlanTemplate) []string {
	out := make([]string, 0, len(list))
	for _, item := range list {
		out = append(out, item.ID)
	}
	return out
}
