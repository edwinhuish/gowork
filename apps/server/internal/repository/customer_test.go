package repository_test

// 本文件守住 CustomerRepository 的查询语义：过滤条件、排序、空入参。
//
// 这些查询是客户列表端点的数据来源。列表形状对不对，取决于这里取出的数据
// 与 Node 原库一致（见 .ai/memory/01-repo-facts.md 的 Node 口径）。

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

type customerFixture struct {
	db        *gorm.DB
	customers repository.CustomerRepository
}

func newCustomerFixture(t *testing.T) customerFixture {
	t.Helper()

	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)",
		filepath.Join(t.TempDir(), "customer.db"))

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	db, err := database.Open(config.Database{Driver: config.DriverSQLite, DSN: dsn, LogLevel: "silent"}, log)
	if err != nil {
		t.Fatalf("打开测试库: %v", err)
	}
	t.Cleanup(func() { _ = database.Close(db) })

	if err := db.AutoMigrate(
		&model.Customer{},
		&model.CustomerActivity{},
		&model.Deal{},
		&model.WhatsAppBinding{},
		&model.CustomerIntelligenceSuggestion{},
	); err != nil {
		t.Fatalf("建表: %v", err)
	}

	return customerFixture{db: db, customers: repository.NewCustomerRepository(db)}
}

func (f customerFixture) mustCreate(t *testing.T, v any) {
	t.Helper()
	if err := f.db.Create(v).Error; err != nil {
		t.Fatalf("插入测试数据: %v", err)
	}
}

// ownersOf 把客户列表压成 id 集合，便于断言「返回了哪几条」。
func ownersOf(list []model.Customer) map[string]bool {
	out := make(map[string]bool, len(list))
	for _, c := range list {
		out[c.ID] = true
	}
	return out
}

// TestCustomerListByTeam 验证按团队取全部客户，且不串团队。
func TestCustomerListByTeam(t *testing.T) {
	f := newCustomerFixture(t)
	f.mustCreate(t, &model.Customer{ID: "c1", Company: "A", TeamID: "t1", OwnerID: "u1", Grade: "C"})
	f.mustCreate(t, &model.Customer{ID: "c2", Company: "B", TeamID: "t1", OwnerID: "u2", Grade: "C"})
	f.mustCreate(t, &model.Customer{ID: "c3", Company: "C", TeamID: "t2", OwnerID: "u1", Grade: "C"})

	list, err := f.customers.ListByTeam(context.Background(), "t1")
	if err != nil {
		t.Fatalf("ListByTeam: %v", err)
	}
	got := ownersOf(list)
	if len(got) != 2 || !got["c1"] || !got["c2"] {
		t.Fatalf("团队 t1 应只返回 c1、c2，实际 %v", got)
	}
}

// TestCustomerListByOwner 验证按团队 + 归属人过滤。
func TestCustomerListByOwner(t *testing.T) {
	f := newCustomerFixture(t)
	f.mustCreate(t, &model.Customer{ID: "c1", Company: "A", TeamID: "t1", OwnerID: "u1", Grade: "C"})
	f.mustCreate(t, &model.Customer{ID: "c2", Company: "B", TeamID: "t1", OwnerID: "u2", Grade: "C"})
	f.mustCreate(t, &model.Customer{ID: "c3", Company: "C", TeamID: "t2", OwnerID: "u1", Grade: "C"})

	list, err := f.customers.ListByOwner(context.Background(), "t1", "u1")
	if err != nil {
		t.Fatalf("ListByOwner: %v", err)
	}
	if len(list) != 1 || list[0].ID != "c1" {
		t.Fatalf("团队 t1 归属 u1 应只返回 c1，实际 %v", ownersOf(list))
	}
}

// TestCustomerListOrder 验证同一团队内按 created_at 倒序。
func TestCustomerListOrder(t *testing.T) {
	f := newCustomerFixture(t)
	f.mustCreate(t, &model.Customer{ID: "old", Company: "Old", TeamID: "t1", OwnerID: "u1", Grade: "C"})
	f.mustCreate(t, &model.Customer{ID: "new", Company: "New", TeamID: "t1", OwnerID: "u1", Grade: "C"})
	// created_at 默认值在 SQLite 上可能同秒，显式改写保证顺序可判。
	f.db.Model(&model.Customer{}).Where("id = ?", "old").Update("created_at", "2026-01-01 00:00:00")
	f.db.Model(&model.Customer{}).Where("id = ?", "new").Update("created_at", "2026-06-01 00:00:00")

	list, err := f.customers.ListByTeam(context.Background(), "t1")
	if err != nil {
		t.Fatalf("ListByTeam: %v", err)
	}
	if len(list) != 2 || list[0].ID != "new" || list[1].ID != "old" {
		t.Fatalf("应按 created_at 倒序返回 new、old，实际 %v", []string{list[0].ID, list[1].ID})
	}
}

// TestCustomerEmptyIDsShortCircuit 验证空入参直接返回空，不拼出 `IN ()` 这种非法 SQL。
func TestCustomerEmptyIDsShortCircuit(t *testing.T) {
	f := newCustomerFixture(t)
	ctx := context.Background()

	if acts, err := f.customers.ActivitiesByCustomer(ctx, nil); err != nil || acts != nil {
		t.Errorf("空 ID 的 Activities 期望 nil,nil，实际 %v,%v", acts, err)
	}
	if deals, err := f.customers.DealsByCustomer(ctx, nil); err != nil || deals != nil {
		t.Errorf("空 ID 的 Deals 期望 nil,nil，实际 %v,%v", deals, err)
	}
	if wb, err := f.customers.WhatsAppBindingsByCustomer(ctx, nil); err != nil || wb != nil {
		t.Errorf("空 ID 的 WhatsApp 期望 nil,nil，实际 %v,%v", wb, err)
	}
	if sug, err := f.customers.PendingSuggestionsByCustomer(ctx, nil); err != nil || sug != nil {
		t.Errorf("空 ID 的 Suggestions 期望 nil,nil，实际 %v,%v", sug, err)
	}
}

// TestCustomerActivitiesOrder 验证跟进记录按创建时间倒序。
func TestCustomerActivitiesOrder(t *testing.T) {
	f := newCustomerFixture(t)
	f.mustCreate(t, &model.CustomerActivity{ID: "a-old", CustomerID: "c1", Type: "note", Content: "旧"})
	f.mustCreate(t, &model.CustomerActivity{ID: "a-new", CustomerID: "c1", Type: "note", Content: "新"})
	f.mustCreate(t, &model.CustomerActivity{ID: "a-other", CustomerID: "c2", Type: "note", Content: "别家"})
	f.db.Model(&model.CustomerActivity{}).Where("id = ?", "a-old").Update("created_at", "2026-01-01 00:00:00")
	f.db.Model(&model.CustomerActivity{}).Where("id = ?", "a-new").Update("created_at", "2026-06-01 00:00:00")

	list, err := f.customers.ActivitiesByCustomer(context.Background(), []string{"c1"})
	if err != nil {
		t.Fatalf("ActivitiesByCustomer: %v", err)
	}
	if len(list) != 2 || list[0].ID != "a-new" || list[1].ID != "a-old" {
		t.Fatalf("应只返回 c1 的记录且倒序，实际 %d 条", len(list))
	}
}

// TestCustomerPendingSuggestionsFilter 验证只取 pending，且状态列名映射正确。
func TestCustomerPendingSuggestionsFilter(t *testing.T) {
	f := newCustomerFixture(t)
	f.mustCreate(t, &model.CustomerIntelligenceSuggestion{
		ID: "s-pending", TeamID: "t1", OwnerID: "u1", CustomerID: "c1", Status: "pending",
	})
	f.mustCreate(t, &model.CustomerIntelligenceSuggestion{
		ID: "s-accepted", TeamID: "t1", OwnerID: "u1", CustomerID: "c1", Status: "accepted",
	})

	list, err := f.customers.PendingSuggestionsByCustomer(context.Background(), []string{"c1"})
	if err != nil {
		t.Fatalf("PendingSuggestionsByCustomer: %v", err)
	}
	if len(list) != 1 || list[0].ID != "s-pending" {
		t.Fatalf("应只返回 pending 建议，实际 %d 条", len(list))
	}
}
