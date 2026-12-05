package repository

// 本文件守住「跨仓储共用一个事务」这条约定。
//
// tx_test.go 用外部测试包，只能经导出接口观察行为，所以它的三段用例都只碰
// UserRepository 一张表——证明的是「事务本身能回滚」，但证明不了「另一个仓储
// 也在同一个事务里」。后者才是 TxManager 存在的理由：仓储各自持 *gorm.DB，
// 只要有一个没有走 dbFor(ctx, db)，它就会另开一条连接，失败路径上就会留下
// 「提交了一半」的脏数据，而成功路径上一切正常。
//
// 因此这里放在内部测试包里，直接用 dbFor 定义两个最小写入仓储，用两张真实
// 模型（users、todos）验证「要么都落、要么都不落」。

import (
	"context"
	"errors"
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
)

// userWriter 与 todoWriter 模拟两个各自持连接的仓储：它们唯一的共同点是
// 每次操作都从 ctx 取连接。
type userWriter struct{ db *gorm.DB }

func (w userWriter) create(ctx context.Context, u *model.User) error {
	return dbFor(ctx, w.db).Create(u).Error
}

type todoWriter struct{ db *gorm.DB }

func (w todoWriter) create(ctx context.Context, t *model.Todo) error {
	return dbFor(ctx, w.db).Create(t).Error
}

type multiRepoFixture struct {
	db    *gorm.DB
	users userWriter
	todos todoWriter
	txs   TxManager
}

func newMultiRepoFixture(t *testing.T) multiRepoFixture {
	t.Helper()

	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)",
		filepath.Join(t.TempDir(), "app.db"))
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	db, err := database.Open(config.Database{Driver: config.DriverSQLite, DSN: dsn, LogLevel: "silent"}, log)
	if err != nil {
		t.Fatalf("打开测试库: %v", err)
	}
	t.Cleanup(func() { _ = database.Close(db) })

	if err := db.AutoMigrate(&model.User{}, &model.Todo{}); err != nil {
		t.Fatalf("建表: %v", err)
	}
	return multiRepoFixture{db: db, users: userWriter{db: db}, todos: todoWriter{db: db}, txs: NewTxManager(db)}
}

func (f multiRepoFixture) counts(t *testing.T) (int64, int64) {
	t.Helper()
	var users, todos int64
	if err := f.db.Model(&model.User{}).Count(&users).Error; err != nil {
		t.Fatalf("统计账号: %v", err)
	}
	if err := f.db.Model(&model.Todo{}).Count(&todos).Error; err != nil {
		t.Fatalf("统计待办: %v", err)
	}
	return users, todos
}

func (f multiRepoFixture) createUser(ctx context.Context) error {
	return f.users.create(ctx, &model.User{
		ID:           "multi-user",
		Name:         "multi-user",
		Email:        "multi-user@example.com",
		PasswordHash: "scrypt$x$y",
		Role:         "admin",
		Status:       model.UserStatusActive,
		AuthVersion:  1,
	})
}

func (f multiRepoFixture) createTodo(ctx context.Context) error {
	return f.todos.create(ctx, &model.Todo{
		ID:        "multi-todo",
		Title:     "跨仓储事务",
		TeamID:    "team-a",
		CreatedAt: time.Now(),
	})
}

// TestTransactionSpansMultipleRepositories 验证两个仓储的写入要么一起提交、要么一起回滚。
func TestTransactionSpansMultipleRepositories(t *testing.T) {
	t.Run("回滚", func(t *testing.T) {
		f := newMultiRepoFixture(t)
		boom := errors.New("第二步失败")

		err := f.txs.Transaction(context.Background(), func(ctx context.Context) error {
			if err := f.createUser(ctx); err != nil {
				return err
			}
			if err := f.createTodo(ctx); err != nil {
				return err
			}
			return boom
		})
		if !errors.Is(err, boom) {
			t.Fatalf("Transaction 返回 %v，期望原样带回 %v", err, boom)
		}
		users, todos := f.counts(t)
		if users != 0 || todos != 0 {
			t.Errorf("回滚后 users=%d todos=%d，期望都为 0", users, todos)
		}
	})

	t.Run("提交", func(t *testing.T) {
		f := newMultiRepoFixture(t)

		err := f.txs.Transaction(context.Background(), func(ctx context.Context) error {
			if err := f.createUser(ctx); err != nil {
				return err
			}
			return f.createTodo(ctx)
		})
		if err != nil {
			t.Fatalf("Transaction: %v", err)
		}
		users, todos := f.counts(t)
		if users != 1 || todos != 1 {
			t.Errorf("提交后 users=%d todos=%d，期望都为 1", users, todos)
		}
	})
}
