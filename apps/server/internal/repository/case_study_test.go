package repository_test

// 本文件守住 CaseStudyRepository 的查询语义：团队隔离、published 优先、updated_at DESC。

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

type caseStudyFixture struct {
	db          *gorm.DB
	caseStudies repository.CaseStudyRepository
}

func newCaseStudyFixture(t *testing.T) caseStudyFixture {
	t.Helper()

	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)",
		filepath.Join(t.TempDir(), "case-study.db"))

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	db, err := database.Open(config.Database{Driver: config.DriverSQLite, DSN: dsn, LogLevel: "silent"}, log)
	if err != nil {
		t.Fatalf("打开测试库: %v", err)
	}
	t.Cleanup(func() { _ = database.Close(db) })

	if err := db.AutoMigrate(&model.CaseStudy{}); err != nil {
		t.Fatalf("建表: %v", err)
	}
	return caseStudyFixture{db: db, caseStudies: repository.NewCaseStudyRepository(db)}
}

func (f caseStudyFixture) mustCreate(t *testing.T, v any) {
	t.Helper()
	if err := f.db.Create(v).Error; err != nil {
		t.Fatalf("插入测试数据: %v", err)
	}
}

// TestCaseStudyListByTeam 验证团队隔离，且 published 排在最前、同组内 updated_at DESC。
func TestCaseStudyListByTeam(t *testing.T) {
	f := newCaseStudyFixture(t)
	older := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	newer := older.Add(time.Hour)
	published := "published"
	draft := "draft"

	f.mustCreate(t, &model.CaseStudy{ID: "d-new", Title: "草稿新", Status: &draft, OwnerID: "u1", TeamID: "team-a", UpdatedAt: &newer})
	f.mustCreate(t, &model.CaseStudy{ID: "p-old", Title: "已发布旧", Status: &published, OwnerID: "u1", TeamID: "team-a", UpdatedAt: &older})
	f.mustCreate(t, &model.CaseStudy{ID: "d-old", Title: "草稿旧", Status: &draft, OwnerID: "u1", TeamID: "team-a", UpdatedAt: &older})
	f.mustCreate(t, &model.CaseStudy{ID: "other", Title: "别队", Status: &published, OwnerID: "u1", TeamID: "team-b", UpdatedAt: &newer})

	list, err := f.caseStudies.ListByTeam(context.Background(), "team-a")
	if err != nil {
		t.Fatalf("ListByTeam: %v", err)
	}
	want := []string{"p-old", "d-new", "d-old"}
	if len(list) != len(want) {
		t.Fatalf("team-a 应返回 %d 条，实际 %d", len(want), len(list))
	}
	for i, id := range want {
		if list[i].ID != id {
			t.Fatalf("顺序 = %v，期望 %v", caseStudyIDsOf(list), want)
		}
	}
}

func caseStudyIDsOf(list []model.CaseStudy) []string {
	out := make([]string, 0, len(list))
	for _, item := range list {
		out = append(out, item.ID)
	}
	return out
}
