package repository_test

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

// openCommissionDB 建一套只含提成相关表的 sqlite 内存库，用于验证查询与过滤条件。
func openCommissionDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)",
		filepath.Join(t.TempDir(), "commission.db"))
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	db, err := database.Open(config.Database{Driver: config.DriverSQLite, DSN: dsn, LogLevel: "silent"}, log)
	if err != nil {
		t.Fatalf("打开测试库: %v", err)
	}
	t.Cleanup(func() { _ = database.Close(db) })
	if err := db.AutoMigrate(
		&model.User{},
		&model.CommissionProduct{},
		&model.CommissionRule{},
		&model.MonthlySalesRecord{},
		&model.CommissionCalculation{},
		&model.CommissionItem{},
	); err != nil {
		t.Fatalf("建表: %v", err)
	}
	return db
}

func mustCreate(t *testing.T, db *gorm.DB, v any) {
	t.Helper()
	if err := db.Create(v).Error; err != nil {
		t.Fatalf("插入测试数据: %v", err)
	}
}

func TestCommissionRepositoryListProductsByTeam(t *testing.T) {
	db := openCommissionDB(t)
	mustCreate(t, db, &model.CommissionProduct{ID: "p1", Name: "本团队", TeamID: "t1"})
	mustCreate(t, db, &model.CommissionProduct{ID: "p2", Name: "全公司通用", TeamID: "all"})
	mustCreate(t, db, &model.CommissionProduct{ID: "p3", Name: "别的团队", TeamID: "t2"})

	repo := repository.NewCommissionRepository(db)
	got, err := repo.ListProductsByTeam(context.Background(), "t1")
	if err != nil {
		t.Fatalf("查询: %v", err)
	}
	ids := make(map[string]bool, len(got))
	for _, p := range got {
		ids[p.ID] = true
	}
	if len(got) != 2 || !ids["p1"] || !ids["p2"] {
		t.Fatalf("期望 p1、p2 可见，实际 %v", ids)
	}
}

func TestCommissionRepositoryListRulesByProductIDs(t *testing.T) {
	db := openCommissionDB(t)
	mustCreate(t, db, &model.CommissionRule{ID: "r1", ProductID: "p1"})
	mustCreate(t, db, &model.CommissionRule{ID: "r2", ProductID: "p2"})

	repo := repository.NewCommissionRepository(db)
	got, err := repo.ListRulesByProductIDs(context.Background(), []string{"p1"})
	if err != nil {
		t.Fatalf("查询: %v", err)
	}
	if len(got) != 1 || got[0].ID != "r1" {
		t.Fatalf("期望只返回 r1，实际 %+v", got)
	}

	empty, err := repo.ListRulesByProductIDs(context.Background(), nil)
	if err != nil {
		t.Fatalf("空入参查询: %v", err)
	}
	if empty == nil || len(empty) != 0 {
		t.Fatalf("空入参应返回空切片而不是 nil/全集，实际 %+v", empty)
	}
}

func TestCommissionRepositoryListSalesRecordsByMonth(t *testing.T) {
	db := openCommissionDB(t)
	mustCreate(t, db, &model.MonthlySalesRecord{ID: "s1", MonthValue: "2026-12", OwnerID: "u1", TeamID: "t1"})
	mustCreate(t, db, &model.MonthlySalesRecord{ID: "s2", MonthValue: "2026-11", OwnerID: "u1", TeamID: "t1"})

	repo := repository.NewCommissionRepository(db)
	got, err := repo.ListSalesRecordsByMonth(context.Background(), "2026-12")
	if err != nil {
		t.Fatalf("查询: %v", err)
	}
	if len(got) != 1 || got[0].ID != "s1" {
		t.Fatalf("期望只返回当月记录 s1，实际 %+v", got)
	}
}

func TestCommissionRepositoryListCalculationsAndItems(t *testing.T) {
	db := openCommissionDB(t)
	current := true
	old := false
	mustCreate(t, db, &model.CommissionCalculation{ID: "c1", MonthValue: "2026-12", OwnerID: "u1", TeamID: "t1", IsCurrent: &current})
	mustCreate(t, db, &model.CommissionCalculation{ID: "c0", MonthValue: "2026-12", OwnerID: "u1", TeamID: "t1", IsCurrent: &old})
	mustCreate(t, db, &model.CommissionItem{ID: "i1", CalculationID: "c1"})
	mustCreate(t, db, &model.CommissionItem{ID: "i2", CalculationID: "c0"})

	repo := repository.NewCommissionRepository(db)
	calcs, err := repo.ListCalculationsByMonth(context.Background(), "2026-12")
	if err != nil {
		t.Fatalf("查询计算单: %v", err)
	}
	if len(calcs) != 2 {
		t.Fatalf("历史版本也应返回，期望 2 条，实际 %d", len(calcs))
	}

	items, err := repo.ListItemsByCalculationIDs(context.Background(), []string{"c1"})
	if err != nil {
		t.Fatalf("查询明细: %v", err)
	}
	if len(items) != 1 || items[0].ID != "i1" {
		t.Fatalf("期望只返回 c1 的明细 i1，实际 %+v", items)
	}
}

func TestCommissionRepositoryActiveUsersAndTeamIDs(t *testing.T) {
	db := openCommissionDB(t)
	mustCreate(t, db, &model.User{ID: "u1", Name: "在职", TeamID: "t1", Status: model.UserStatusActive})
	mustCreate(t, db, &model.User{ID: "u2", Name: "停用", TeamID: "t1", Status: model.UserStatusDisabled})
	mustCreate(t, db, &model.User{ID: "u3", Name: "别队", TeamID: "t2", Status: model.UserStatusActive})

	repo := repository.NewCommissionRepository(db)
	users, err := repo.ListActiveUsersByTeam(context.Background(), "t1")
	if err != nil {
		t.Fatalf("查询账号: %v", err)
	}
	if len(users) != 1 || users[0].ID != "u1" {
		t.Fatalf("期望只返回在职的 u1，实际 %+v", users)
	}

	ids, err := repo.TeamUserIDs(context.Background(), "t1")
	if err != nil {
		t.Fatalf("查询账号 id: %v", err)
	}
	if len(ids) != 2 {
		t.Fatalf("团队 id 集合不限状态，期望 2 个，实际 %v", ids)
	}
}
