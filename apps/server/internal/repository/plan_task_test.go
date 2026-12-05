package repository_test

// 本文件守住 PlanTaskRepository 的查询语义：团队隔离、顺序（updated_at DESC, created_at DESC）。
// 最终的业务排序（status → priority → updatedAt）在 service 层，见 service 的 sortPlanTasks。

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

type planTaskFixture struct {
	db    *gorm.DB
	tasks repository.PlanTaskRepository
}

func newPlanTaskFixture(t *testing.T) planTaskFixture {
	t.Helper()

	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)",
		filepath.Join(t.TempDir(), "plan-task.db"))

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	db, err := database.Open(config.Database{Driver: config.DriverSQLite, DSN: dsn, LogLevel: "silent"}, log)
	if err != nil {
		t.Fatalf("打开测试库: %v", err)
	}
	t.Cleanup(func() { _ = database.Close(db) })

	if err := db.AutoMigrate(&model.PlanTask{}); err != nil {
		t.Fatalf("建表: %v", err)
	}

	return planTaskFixture{db: db, tasks: repository.NewPlanTaskRepository(db)}
}

func (f planTaskFixture) mustCreate(t *testing.T, v any) {
	t.Helper()
	if err := f.db.Create(v).Error; err != nil {
		t.Fatalf("插入测试数据: %v", err)
	}
}

// TestPlanTaskListByTeam 验证按团队取全集，且不串团队。
func TestPlanTaskListByTeam(t *testing.T) {
	f := newPlanTaskFixture(t)
	now := time.Now().UTC()
	f.mustCreate(t, &model.PlanTask{ID: "p1", Title: "甲", Status: "planned", Priority: "normal", OwnerID: "u1", TeamID: "team-a", CreatedAt: &now, UpdatedAt: &now})
	f.mustCreate(t, &model.PlanTask{ID: "p2", Title: "乙", Status: "done", Priority: "high", OwnerID: "u2", TeamID: "team-a", CreatedAt: &now, UpdatedAt: &now})
	f.mustCreate(t, &model.PlanTask{ID: "p3", Title: "丙", Status: "planned", Priority: "normal", OwnerID: "u1", TeamID: "team-b", CreatedAt: &now, UpdatedAt: &now})

	list, err := f.tasks.ListByTeam(context.Background(), "team-a")
	if err != nil {
		t.Fatalf("ListByTeam: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("team-a 应返回 2 条，实际 %d", len(list))
	}
	got := map[string]bool{}
	for _, task := range list {
		got[task.ID] = true
	}
	if !got["p1"] || !got["p2"] || got["p3"] {
		t.Fatalf("团队隔离有误: %v", got)
	}
}

// TestPlanTaskListOrder 验证仓储层按 updated_at DESC 给出（同团队内）。
func TestPlanTaskListOrder(t *testing.T) {
	f := newPlanTaskFixture(t)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	older := base
	newer := base.Add(time.Hour)
	f.mustCreate(t, &model.PlanTask{ID: "old", Title: "旧", Status: "planned", Priority: "normal", OwnerID: "u1", TeamID: "tm", CreatedAt: &older, UpdatedAt: &older})
	f.mustCreate(t, &model.PlanTask{ID: "new", Title: "新", Status: "planned", Priority: "normal", OwnerID: "u1", TeamID: "tm", CreatedAt: &newer, UpdatedAt: &newer})

	list, err := f.tasks.ListByTeam(context.Background(), "tm")
	if err != nil {
		t.Fatalf("ListByTeam: %v", err)
	}
	if len(list) != 2 || list[0].ID != "new" || list[1].ID != "old" {
		t.Fatalf("顺序应为 new, old，实际 %v", []string{list[0].ID, list[1].ID})
	}
}
