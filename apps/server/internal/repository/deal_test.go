package repository_test

// 本文件守住 DealRepository 的查询语义：团队隔离、事件按 created_at 倒序、空 id 短路。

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

type dealFixture struct {
	db    *gorm.DB
	deals repository.DealRepository
}

func newDealFixture(t *testing.T) dealFixture {
	t.Helper()

	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)",
		filepath.Join(t.TempDir(), "deal.db"))

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	db, err := database.Open(config.Database{Driver: config.DriverSQLite, DSN: dsn, LogLevel: "silent"}, log)
	if err != nil {
		t.Fatalf("打开测试库: %v", err)
	}
	t.Cleanup(func() { _ = database.Close(db) })

	if err := db.AutoMigrate(&model.Deal{}, &model.DealEvent{}); err != nil {
		t.Fatalf("建表: %v", err)
	}

	return dealFixture{db: db, deals: repository.NewDealRepository(db)}
}

// TestDealListByTeam 验证按团队取全部商机，不串团队，且无排序依赖（只校验集合）。
func TestDealListByTeam(t *testing.T) {
	f := newDealFixture(t)
	f.db.Create(&model.Deal{ID: "d1", CustomerID: "c1", Title: "D1", Stage: "询盘", OwnerID: "u1", TeamID: "t1"})
	f.db.Create(&model.Deal{ID: "d2", CustomerID: "c2", Title: "D2", Stage: "成交", OwnerID: "u2", TeamID: "t1"})
	f.db.Create(&model.Deal{ID: "d3", CustomerID: "c3", Title: "D3", Stage: "询盘", OwnerID: "u1", TeamID: "t2"})

	list, err := f.deals.ListByTeam(context.Background(), "t1")
	if err != nil {
		t.Fatalf("ListByTeam: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("团队 t1 应返回 2 条，实际 %d", len(list))
	}
	got := map[string]bool{}
	for _, d := range list {
		got[d.ID] = true
	}
	if !got["d1"] || !got["d2"] || got["d3"] {
		t.Fatalf("团队隔离有误: %v", got)
	}
}

// TestDealEventsByDealOrder 验证按 deal_id 集合取事件且 created_at 倒序，且不串其它商机的事件。
func TestDealEventsByDealOrder(t *testing.T) {
	f := newDealFixture(t)
	base := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	f.db.Create(&model.DealEvent{ID: "e1", DealID: "d1", Type: "note", OperatorID: "u1", CreatedAt: base})
	f.db.Create(&model.DealEvent{ID: "e2", DealID: "d1", Type: "stage", OperatorID: "u1", CreatedAt: base.Add(time.Hour)})
	f.db.Create(&model.DealEvent{ID: "e3", DealID: "d2", Type: "note", OperatorID: "u1", CreatedAt: base})

	list, err := f.deals.EventsByDeal(context.Background(), []string{"d1"})
	if err != nil {
		t.Fatalf("EventsByDeal: %v", err)
	}
	if len(list) != 2 || list[0].ID != "e2" || list[1].ID != "e1" {
		t.Fatalf("应按 created_at 倒序返回 e2、e1 且只含 d1，实际 %+v", list)
	}
}

// TestDealEventsEmptyIDs 验证空 id 集合直接返回空，不发起 IN () 查询。
func TestDealEventsEmptyIDs(t *testing.T) {
	f := newDealFixture(t)
	f.db.Create(&model.DealEvent{ID: "e1", DealID: "d1", Type: "note", OperatorID: "u1", CreatedAt: time.Now().UTC()})

	list, err := f.deals.EventsByDeal(context.Background(), nil)
	if err != nil {
		t.Fatalf("EventsByDeal(nil): %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("空 id 集合应返回空，实际 %d", len(list))
	}
}
