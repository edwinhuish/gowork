package repository_test

// 本文件守住 TodoRepository 的查询语义：团队隔离、排序（done ASC, created_at DESC）。

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"testing"

	"gorm.io/gorm"

	"example.com/app/internal/config"
	"example.com/app/internal/infra/database"
	"example.com/app/internal/model"
	"example.com/app/internal/repository"
)

type todoFixture struct {
	db    *gorm.DB
	todos repository.TodoRepository
}

func newTodoFixture(t *testing.T) todoFixture {
	t.Helper()

	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)",
		filepath.Join(t.TempDir(), "todo.db"))

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	db, err := database.Open(config.Database{Driver: config.DriverSQLite, DSN: dsn, LogLevel: "silent"}, log)
	if err != nil {
		t.Fatalf("打开测试库: %v", err)
	}
	t.Cleanup(func() { _ = database.Close(db) })

	if err := db.AutoMigrate(&model.Todo{}); err != nil {
		t.Fatalf("建表: %v", err)
	}

	return todoFixture{db: db, todos: repository.NewTodoRepository(db)}
}

func (f todoFixture) mustCreate(t *testing.T, v any) {
	t.Helper()
	if err := f.db.Create(v).Error; err != nil {
		t.Fatalf("插入测试数据: %v", err)
	}
}

// TestTodoListByTeam 验证按团队取全部待办，且不串团队。
func TestTodoListByTeam(t *testing.T) {
	f := newTodoFixture(t)
	f.mustCreate(t, &model.Todo{ID: "t1", Title: "A", Type: "customer", Priority: "high", TeamID: "team-a", OwnerID: "u1"})
	f.mustCreate(t, &model.Todo{ID: "t2", Title: "B", Type: "customer", Priority: "normal", TeamID: "team-a", OwnerID: "u2"})
	f.mustCreate(t, &model.Todo{ID: "t3", Title: "C", Type: "other", Priority: "normal", TeamID: "team-b", OwnerID: "u1"})

	list, err := f.todos.ListByTeam(context.Background(), "team-a")
	if err != nil {
		t.Fatalf("ListByTeam: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("团队 team-a 应只返回 2 条，实际 %d", len(list))
	}
	got := map[string]bool{}
	for _, todo := range list {
		got[todo.ID] = true
	}
	if !got["t1"] || !got["t2"] || got["t3"] {
		t.Fatalf("团队隔离有误: %v", got)
	}
}

// TestTodoListOrder 验证排序对齐 Node：done ASC, created_at DESC。
func TestTodoListOrder(t *testing.T) {
	f := newTodoFixture(t)
	f.mustCreate(t, &model.Todo{ID: "done-new", Title: "完成-新", Type: "other", Priority: "normal", TeamID: "tm", OwnerID: "u1", Done: true})
	f.mustCreate(t, &model.Todo{ID: "pending-old", Title: "未完成-旧", Type: "other", Priority: "normal", TeamID: "tm", OwnerID: "u1"})
	f.mustCreate(t, &model.Todo{ID: "pending-new", Title: "未完成-新", Type: "other", Priority: "normal", TeamID: "tm", OwnerID: "u1"})
	// created_at 默认值在 SQLite 上可能同秒，显式改写保证顺序可判。
	f.db.Model(&model.Todo{}).Where("id = ?", "pending-old").Update("created_at", "2026-01-01 00:00:00")
	f.db.Model(&model.Todo{}).Where("id = ?", "pending-new").Update("created_at", "2026-06-01 00:00:00")
	f.db.Model(&model.Todo{}).Where("id = ?", "done-new").Update("created_at", "2026-03-01 00:00:00")

	list, err := f.todos.ListByTeam(context.Background(), "tm")
	if err != nil {
		t.Fatalf("ListByTeam: %v", err)
	}
	want := []string{"pending-new", "pending-old", "done-new"}
	if len(list) != len(want) {
		t.Fatalf("条数 = %d，期望 %d", len(list), len(want))
	}
	for i, id := range want {
		if list[i].ID != id {
			t.Fatalf("顺序 = %v，期望 %v", []string{list[0].ID, list[1].ID, list[2].ID}, want)
		}
	}
}
