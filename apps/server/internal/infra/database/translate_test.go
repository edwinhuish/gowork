package database_test

// 本文件守住「约束错误统一翻译」这条约定：唯一冲突与外键失败经 database.Open
// 注册的 gorm 回调翻成 errs 业务错误（409 / 400），不漏成原始驱动错误折 500。
//
// 测试用 sqlite 与生产 MySQL 共用同一套上层代码；驱动差异由 gorm 的
// TranslateError 选项消化，业务层只认 gorm.ErrDuplicatedKey / ErrForeignKeyViolated。

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"testing"

	"gorm.io/gorm"

	"example.com/app/internal/config"
	"example.com/app/internal/infra/database"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
)

// fkChild 引用 fkParent：用于触发外键失败。
type fkChild struct {
	ID       string `gorm:"column:id;primaryKey;size:36"`
	ParentID string `gorm:"column:parent_id"`
}

func (fkChild) TableName() string { return "fk_child" }

type fkParent struct {
	ID string `gorm:"column:id;primaryKey;size:36"`
}

func (fkParent) TableName() string { return "fk_parent" }

func newTranslateDB(t *testing.T) *gorm.DB {
	t.Helper()

	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)",
		filepath.Join(t.TempDir(), "translate.db"))
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	db, err := database.Open(config.Database{Driver: config.DriverSQLite, DSN: dsn, LogLevel: "silent"}, log)
	if err != nil {
		t.Fatalf("打开测试库: %v", err)
	}
	t.Cleanup(func() { _ = database.Close(db) })

	if err := db.AutoMigrate(&model.User{}, &fkParent{}, &fkChild{}); err != nil {
		t.Fatalf("建表: %v", err)
	}
	if err := db.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_users_email ON users(email)").Error; err != nil {
		t.Fatalf("建唯一索引: %v", err)
	}
	if err := db.Exec("CREATE TRIGGER fk_child_parent_guard BEFORE INSERT ON fk_child " +
		"WHEN NEW.parent_id NOT IN (SELECT id FROM fk_parent) " +
		"BEGIN SELECT RAISE(ABORT, 'FOREIGN KEY constraint failed'); END").Error; err != nil {
		t.Fatalf("建外键守卫触发器: %v", err)
	}
	return db
}

func mustInsertUser(t *testing.T, db *gorm.DB, id, email string) {
	t.Helper()
	if err := db.Create(&model.User{
		ID: id, Name: id, Email: email, PasswordHash: "scrypt$x$y",
		Role: "admin", Status: model.UserStatusActive, AuthVersion: 1,
	}).Error; err != nil {
		t.Fatalf("插入用户: %v", err)
	}
}

// TestUniqueConflictMappedToConflict 重复唯一键 → 409 业务错误，且不吞原始错误。
func TestUniqueConflictMappedToConflict(t *testing.T) {
	db := newTranslateDB(t)
	mustInsertUser(t, db, "u1", "dup@example.com")

	err := db.Create(&model.User{
		ID: "u2", Name: "u2", Email: "dup@example.com", PasswordHash: "scrypt$x$y",
		Role: "admin", Status: model.UserStatusActive, AuthVersion: 1,
	}).Error

	var biz *errs.Error
	if !errors.As(err, &biz) {
		t.Fatalf("期望 errs.Error，得到 %v（%T）", err, err)
	}
	if biz.Status != http.StatusConflict {
		t.Errorf("状态码 = %d，期望 409", biz.Status)
	}
	if biz.Msg == "" {
		t.Error("文案为空")
	}
}

// TestForeignKeyViolationMappedToBadRequest 引用不存在的父记录 → 400 业务错误。
func TestForeignKeyViolationMappedToBadRequest(t *testing.T) {
	db := newTranslateDB(t)

	err := db.Create(&fkChild{ID: "c1", ParentID: "missing-parent"}).Error

	var biz *errs.Error
	if !errors.As(err, &biz) {
		t.Fatalf("期望 errs.Error，得到 %v（%T）", err, err)
	}
	if biz.Status != http.StatusBadRequest {
		t.Errorf("状态码 = %d，期望 400", biz.Status)
	}
}

// TestForeignKeyOnDeleteMapped 仍被引用的父记录删除时也给出业务错误而非 500。
func TestForeignKeyOnDeleteMapped(t *testing.T) {
	db := newTranslateDB(t)
	if err := db.Create(&fkParent{ID: "p1"}).Error; err != nil {
		t.Fatalf("插入父记录: %v", err)
	}
	if err := db.Create(&fkChild{ID: "c1", ParentID: "p1"}).Error; err != nil {
		t.Fatalf("插入子记录: %v", err)
	}
	if err := db.Exec("CREATE TRIGGER fk_parent_delete_guard BEFORE DELETE ON fk_parent " +
		"WHEN OLD.id IN (SELECT parent_id FROM fk_child) " +
		"BEGIN SELECT RAISE(ABORT, 'FOREIGN KEY constraint failed'); END").Error; err != nil {
		t.Fatalf("建删除守卫触发器: %v", err)
	}

	err := db.Delete(&fkParent{}, "id = ?", "p1").Error
	var biz *errs.Error
	if !errors.As(err, &biz) {
		t.Fatalf("期望 errs.Error，得到 %v（%T）", err, err)
	}
	if biz.Status != http.StatusBadRequest {
		t.Errorf("状态码 = %d，期望 400", biz.Status)
	}
}
