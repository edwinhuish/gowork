package repository_test

// 本文件守住 MemoRepository 的查询语义：团队隔离、排序（pinned DESC, archived ASC, updated_at DESC）、
// 回收站行不被仓储层过滤（过滤留给 service）。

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

type memoFixture struct {
	db    *gorm.DB
	memos repository.MemoRepository
}

func newMemoFixture(t *testing.T) memoFixture {
	t.Helper()

	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)",
		filepath.Join(t.TempDir(), "memo.db"))

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	db, err := database.Open(config.Database{Driver: config.DriverSQLite, DSN: dsn, LogLevel: "silent"}, log)
	if err != nil {
		t.Fatalf("打开测试库: %v", err)
	}
	t.Cleanup(func() { _ = database.Close(db) })

	if err := db.AutoMigrate(&model.Memo{}); err != nil {
		t.Fatalf("建表: %v", err)
	}

	return memoFixture{db: db, memos: repository.NewMemoRepository(db)}
}

func (f memoFixture) mustCreate(t *testing.T, v any) {
	t.Helper()
	if err := f.db.Create(v).Error; err != nil {
		t.Fatalf("插入测试数据: %v", err)
	}
}

func intPtr(v int) *int { return &v }

// TestMemoListByTeam 验证按团队取全集（含回收站行）且不串团队。
func TestMemoListByTeam(t *testing.T) {
	f := newMemoFixture(t)
	now := time.Now().UTC()
	f.mustCreate(t, &model.Memo{ID: "m1", Title: "甲", OwnerID: "u1", TeamID: "team-a", UpdatedAt: &now})
	f.mustCreate(t, &model.Memo{ID: "m2", Title: "乙", OwnerID: "u1", TeamID: "team-a", DeletedAt: &now, UpdatedAt: &now})
	f.mustCreate(t, &model.Memo{ID: "m3", Title: "丙", OwnerID: "u1", TeamID: "team-b", UpdatedAt: &now})

	list, err := f.memos.ListByTeam(context.Background(), "team-a")
	if err != nil {
		t.Fatalf("ListByTeam: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("team-a 应返回 2 条（含回收站），实际 %d", len(list))
	}
	got := map[string]bool{}
	for _, memo := range list {
		got[memo.ID] = true
	}
	if !got["m1"] || !got["m2"] || got["m3"] {
		t.Fatalf("团队隔离或回收站行处理有误: %v", got)
	}
}

// TestMemoListOrder 验证排序对齐 Node：pinned DESC, archived ASC, updated_at DESC。
func TestMemoListOrder(t *testing.T) {
	f := newMemoFixture(t)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	t1 := base
	t2 := base.Add(time.Hour)
	t3 := base.Add(2 * time.Hour)
	f.mustCreate(t, &model.Memo{ID: "plain-old", Title: "普通-旧", OwnerID: "u1", TeamID: "tm", Pinned: intPtr(0), Archived: intPtr(0), UpdatedAt: &t1})
	f.mustCreate(t, &model.Memo{ID: "archived-new", Title: "归档-新", OwnerID: "u1", TeamID: "tm", Pinned: intPtr(0), Archived: intPtr(1), UpdatedAt: &t3})
	f.mustCreate(t, &model.Memo{ID: "pinned-old", Title: "置顶-旧", OwnerID: "u1", TeamID: "tm", Pinned: intPtr(1), Archived: intPtr(0), UpdatedAt: &t2})

	list, err := f.memos.ListByTeam(context.Background(), "tm")
	if err != nil {
		t.Fatalf("ListByTeam: %v", err)
	}
	want := []string{"pinned-old", "plain-old", "archived-new"}
	if len(list) != len(want) {
		t.Fatalf("条数 = %d，期望 %d", len(list), len(want))
	}
	for i, id := range want {
		if list[i].ID != id {
			t.Fatalf("第 %d 条 = %s，期望 %s（顺序 %v）", i, list[i].ID, id, []string{list[0].ID, list[1].ID, list[2].ID})
		}
	}
}
