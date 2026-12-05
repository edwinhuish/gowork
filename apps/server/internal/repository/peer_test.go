package repository_test

// 本文件守住 PeerRepository 的查询语义：团队隔离、shared 跨团队、updated_at DESC。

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

type peerFixture struct {
	db    *gorm.DB
	peers repository.PeerRepository
}

func newPeerFixture(t *testing.T) peerFixture {
	t.Helper()

	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)",
		filepath.Join(t.TempDir(), "peer.db"))

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	db, err := database.Open(config.Database{Driver: config.DriverSQLite, DSN: dsn, LogLevel: "silent"}, log)
	if err != nil {
		t.Fatalf("打开测试库: %v", err)
	}
	t.Cleanup(func() { _ = database.Close(db) })

	if err := db.AutoMigrate(&model.Peer{}); err != nil {
		t.Fatalf("建表: %v", err)
	}
	return peerFixture{db: db, peers: repository.NewPeerRepository(db)}
}

func (f peerFixture) mustCreate(t *testing.T, v any) {
	t.Helper()
	if err := f.db.Create(v).Error; err != nil {
		t.Fatalf("插入测试数据: %v", err)
	}
}

// TestPeerListByTeam 验证按团队取全集且不串团队，并保持 updated_at DESC。
func TestPeerListByTeam(t *testing.T) {
	f := newPeerFixture(t)
	older := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	newer := older.Add(time.Hour)
	f.mustCreate(t, &model.Peer{ID: "p-old", Company: "甲", Relations: ptr("互补"), PoolStatus: ptr("private"), OwnerID: "u1", TeamID: "team-a", UpdatedAt: &older})
	f.mustCreate(t, &model.Peer{ID: "p-new", Company: "乙", Relations: ptr("竞争"), PoolStatus: ptr("private"), OwnerID: "u2", TeamID: "team-a", UpdatedAt: &newer})
	f.mustCreate(t, &model.Peer{ID: "p-other", Company: "丙", Relations: ptr(""), PoolStatus: ptr("private"), OwnerID: "u1", TeamID: "team-b", UpdatedAt: &newer})

	list, err := f.peers.ListByTeam(context.Background(), "team-a")
	if err != nil {
		t.Fatalf("ListByTeam: %v", err)
	}
	want := []string{"p-new", "p-old"}
	if len(list) != len(want) {
		t.Fatalf("team-a 应返回 2 条，实际 %d", len(list))
	}
	for i, id := range want {
		if list[i].ID != id {
			t.Fatalf("顺序 = %v，期望 %v", peerIDsOf(list), want)
		}
	}
}

// TestPeerListShared 验证 shared 分支跨团队，只取 pool_status="shared"。
func TestPeerListShared(t *testing.T) {
	f := newPeerFixture(t)
	ts := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	f.mustCreate(t, &model.Peer{ID: "s1", Company: "共享甲", PoolStatus: ptr("shared"), SharedBy: ptr("u1"), OwnerID: "u1", TeamID: "team-a", UpdatedAt: &ts})
	f.mustCreate(t, &model.Peer{ID: "s2", Company: "共享乙", PoolStatus: ptr("shared"), SharedBy: ptr("u9"), OwnerID: "u9", TeamID: "team-b", UpdatedAt: &ts})
	f.mustCreate(t, &model.Peer{ID: "priv", Company: "私有", PoolStatus: ptr("private"), OwnerID: "u1", TeamID: "team-a", UpdatedAt: &ts})

	list, err := f.peers.ListShared(context.Background())
	if err != nil {
		t.Fatalf("ListShared: %v", err)
	}
	got := map[string]bool{}
	for _, item := range list {
		got[item.ID] = true
	}
	if len(list) != 2 || !got["s1"] || !got["s2"] || got["priv"] {
		t.Fatalf("共享池取数有误: %v", got)
	}
}

func peerIDsOf(list []model.Peer) []string {
	out := make([]string, 0, len(list))
	for _, item := range list {
		out = append(out, item.ID)
	}
	return out
}

// ptr 供测试构造可空列。
func ptr(s string) *string { return &s }
