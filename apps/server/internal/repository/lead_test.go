package repository_test

// 本文件守住 LeadRepository 的查询语义：团队隔离、排序、回收站行一并取出。
//
// 这些查询是线索列表端点的数据来源（见 .ai/memory/01-repo-facts.md 的 Node 口径）。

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

type leadFixture struct {
	db    *gorm.DB
	leads repository.LeadRepository
}

func newLeadFixture(t *testing.T) leadFixture {
	t.Helper()

	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)",
		filepath.Join(t.TempDir(), "lead.db"))

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	db, err := database.Open(config.Database{Driver: config.DriverSQLite, DSN: dsn, LogLevel: "silent"}, log)
	if err != nil {
		t.Fatalf("打开测试库: %v", err)
	}
	t.Cleanup(func() { _ = database.Close(db) })

	if err := db.AutoMigrate(&model.Lead{}); err != nil {
		t.Fatalf("建表: %v", err)
	}

	return leadFixture{db: db, leads: repository.NewLeadRepository(db)}
}

func (f leadFixture) mustCreate(t *testing.T, v any) {
	t.Helper()
	if err := f.db.Create(v).Error; err != nil {
		t.Fatalf("插入测试数据: %v", err)
	}
}

func leadIDs(list []model.Lead) map[string]bool {
	out := make(map[string]bool, len(list))
	for _, l := range list {
		out[l.ID] = true
	}
	return out
}

// TestLeadListByTeam 验证按团队取全部线索，且不串团队。
func TestLeadListByTeam(t *testing.T) {
	f := newLeadFixture(t)
	f.mustCreate(t, &model.Lead{ID: "l1", Company: "A", TeamID: "t1", OwnerID: "u1", Status: "new"})
	f.mustCreate(t, &model.Lead{ID: "l2", Company: "B", TeamID: "t1", OwnerID: "u2", Status: "new"})
	f.mustCreate(t, &model.Lead{ID: "l3", Company: "C", TeamID: "t2", OwnerID: "u1", Status: "new"})

	list, err := f.leads.ListByTeam(context.Background(), "t1")
	if err != nil {
		t.Fatalf("ListByTeam: %v", err)
	}
	got := leadIDs(list)
	if len(got) != 2 || !got["l1"] || !got["l2"] {
		t.Fatalf("团队 t1 应只返回 l1、l2，实际 %v", got)
	}
}

// TestLeadListIncludesDeleted 验证回收站里的行（deleted_at 非空）也被取出：
// 回收站与未回收是由 service 在内存里按 trash 开关二选一（对齐 Node GET /api/leads）。
func TestLeadListIncludesDeleted(t *testing.T) {
	f := newLeadFixture(t)
	deletedAt := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	f.mustCreate(t, &model.Lead{ID: "active", Company: "A", TeamID: "t1", OwnerID: "u1", Status: "new"})
	f.mustCreate(t, &model.Lead{
		ID: "trashed", Company: "B", TeamID: "t1", OwnerID: "u1", Status: "new",
		DeletedAt: &deletedAt, DeletedReason: "重复", DeletedBy: "u1",
	})

	list, err := f.leads.ListByTeam(context.Background(), "t1")
	if err != nil {
		t.Fatalf("ListByTeam: %v", err)
	}
	got := leadIDs(list)
	if len(got) != 2 || !got["active"] || !got["trashed"] {
		t.Fatalf("应同时返回 active 与 trashed，实际 %v", got)
	}
}

// TestLeadListOrder 验证同一团队内按 created_at 倒序。
func TestLeadListOrder(t *testing.T) {
	f := newLeadFixture(t)
	f.mustCreate(t, &model.Lead{ID: "old", Company: "Old", TeamID: "t1", OwnerID: "u1", Status: "new"})
	f.mustCreate(t, &model.Lead{ID: "new", Company: "New", TeamID: "t1", OwnerID: "u1", Status: "new"})
	// created_at 默认值在 SQLite 上可能同秒，显式改写保证顺序可判。
	f.db.Model(&model.Lead{}).Where("id = ?", "old").Update("created_at", "2026-01-01 00:00:00")
	f.db.Model(&model.Lead{}).Where("id = ?", "new").Update("created_at", "2026-06-01 00:00:00")

	list, err := f.leads.ListByTeam(context.Background(), "t1")
	if err != nil {
		t.Fatalf("ListByTeam: %v", err)
	}
	if len(list) != 2 || list[0].ID != "new" || list[1].ID != "old" {
		t.Fatalf("应按 created_at 倒序返回 new、old，实际 %v", []string{list[0].ID, list[1].ID})
	}
}
