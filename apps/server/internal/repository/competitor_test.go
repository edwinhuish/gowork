package repository_test

// 本文件守住 CompetitorRepository 的查询语义：团队隔离、威胁等级优先、updated_at DESC。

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

type competitorFixture struct {
	db          *gorm.DB
	competitors repository.CompetitorRepository
}

func newCompetitorFixture(t *testing.T) competitorFixture {
	t.Helper()

	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)",
		filepath.Join(t.TempDir(), "competitor.db"))

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	db, err := database.Open(config.Database{Driver: config.DriverSQLite, DSN: dsn, LogLevel: "silent"}, log)
	if err != nil {
		t.Fatalf("打开测试库: %v", err)
	}
	t.Cleanup(func() { _ = database.Close(db) })

	if err := db.AutoMigrate(&model.Competitor{}); err != nil {
		t.Fatalf("建表: %v", err)
	}
	return competitorFixture{db: db, competitors: repository.NewCompetitorRepository(db)}
}

func (f competitorFixture) mustCreate(t *testing.T, v any) {
	t.Helper()
	if err := f.db.Create(v).Error; err != nil {
		t.Fatalf("插入测试数据: %v", err)
	}
}

// TestCompetitorListByTeam 验证团队隔离，且 high 威胁排在最前、同组内 updated_at DESC。
func TestCompetitorListByTeam(t *testing.T) {
	f := newCompetitorFixture(t)
	older := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	newer := older.Add(time.Hour)
	high := "high"
	medium := "medium"

	f.mustCreate(t, &model.Competitor{ID: "m-new", Company: "中威胁新", ThreatLevel: &medium, OwnerID: "u1", TeamID: "team-a", UpdatedAt: &newer})
	f.mustCreate(t, &model.Competitor{ID: "h-old", Company: "高威胁旧", ThreatLevel: &high, OwnerID: "u1", TeamID: "team-a", UpdatedAt: &older})
	f.mustCreate(t, &model.Competitor{ID: "m-old", Company: "中威胁旧", ThreatLevel: &medium, OwnerID: "u1", TeamID: "team-a", UpdatedAt: &older})
	f.mustCreate(t, &model.Competitor{ID: "other", Company: "别队", ThreatLevel: &high, OwnerID: "u1", TeamID: "team-b", UpdatedAt: &newer})

	list, err := f.competitors.ListByTeam(context.Background(), "team-a")
	if err != nil {
		t.Fatalf("ListByTeam: %v", err)
	}
	want := []string{"h-old", "m-new", "m-old"}
	if len(list) != len(want) {
		t.Fatalf("team-a 应返回 %d 条，实际 %d", len(want), len(list))
	}
	for i, id := range want {
		if list[i].ID != id {
			t.Fatalf("顺序 = %v，期望 %v", competitorIDsOf(list), want)
		}
	}
}

func competitorIDsOf(list []model.Competitor) []string {
	out := make([]string, 0, len(list))
	for _, item := range list {
		out = append(out, item.ID)
	}
	return out
}
