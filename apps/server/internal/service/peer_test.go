package service

// 本文件守住同行池的可见性、scope 选择与计数口径（对齐 Node 的
// visiblePeersFor / sharedPeersFor / peerPoolCounts）以及 loadPeers 的序列化兜底。

import (
	"context"
	"net/http"
	"testing"
	"time"

	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/pkg/role"
)

type fakePeerRepo struct {
	byTeam map[string][]model.Peer
	shared []model.Peer
}

func (f *fakePeerRepo) ListByTeam(_ context.Context, teamID string) ([]model.Peer, error) {
	return f.byTeam[teamID], nil
}

func (f *fakePeerRepo) ListShared(context.Context) ([]model.Peer, error) { return f.shared, nil }

func (f *fakePeerRepo) ListAll(context.Context) ([]model.Peer, error) {
	out := make([]model.Peer, 0, len(f.byTeam)+len(f.shared))
	for _, list := range f.byTeam {
		out = append(out, list...)
	}
	return append(out, f.shared...), nil
}

func (f *fakePeerRepo) GetByID(_ context.Context, id string) (*model.Peer, error) {
	for _, list := range f.byTeam {
		for i := range list {
			if list[i].ID == id {
				return &list[i], nil
			}
		}
	}
	for i := range f.shared {
		if f.shared[i].ID == id {
			return &f.shared[i], nil
		}
	}
	return nil, errs.ErrNotFound
}

func (f *fakePeerRepo) Create(_ context.Context, p *model.Peer) error {
	f.byTeam[p.TeamID] = append([]model.Peer{*p}, f.byTeam[p.TeamID]...)
	return nil
}

func (f *fakePeerRepo) Update(context.Context, *model.Peer) error { return nil }

func (f *fakePeerRepo) Delete(_ context.Context, id string) error {
	for team, list := range f.byTeam {
		out := list[:0]
		for _, p := range list {
			if p.ID != id {
				out = append(out, p)
			}
		}
		f.byTeam[team] = out
	}
	return nil
}

func strPtr(s string) *string { return &s }

func peerServiceFixture() *peerService {
	return &peerService{peers: &fakePeerRepo{
		byTeam: map[string][]model.Peer{
			"team-a": {
				{ID: "p-own", Company: "本人", OwnerID: "u-sales", TeamID: "team-a", PoolStatus: strPtr("shared"), SharedBy: strPtr("u-sales"), Relations: strPtr("互补,竞争")},
				{ID: "p-mate", Company: "同事", OwnerID: "u-mate", TeamID: "team-a", PoolStatus: strPtr("private")},
				{ID: "p-admin", Company: "管理员", OwnerID: "u-admin", TeamID: "team-a", PoolStatus: strPtr("private")},
			},
		},
		shared: []model.Peer{
			{ID: "p-own", Company: "本人", OwnerID: "u-sales", TeamID: "team-a", PoolStatus: strPtr("shared"), SharedBy: strPtr("u-sales")},
			{ID: "p-other", Company: "别队", OwnerID: "u-outsider", TeamID: "team-b", PoolStatus: strPtr("shared"), SharedBy: strPtr("u-outsider")},
		},
	}}
}

// TestPeerListMineScope 验证 mine 分支按 canSeeOwner 过滤，计数来自同一批结果。
func TestPeerListMineScope(t *testing.T) {
	svc := peerServiceFixture()
	actor := scopeActor("u-sales", "team-a", role.Sales, "")

	resp, err := svc.List(context.Background(), actor, PeerScopeMine)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if resp.Scope != PeerScopeMine {
		t.Fatalf("scope = %q，期望 %q", resp.Scope, PeerScopeMine)
	}
	// sales 只看本人：visible = {p-own}。
	if len(resp.Peers) != 1 || resp.Peers[0].ID != "p-own" {
		t.Fatalf("mine 列表 = %+v，期望只有 p-own", resp.Peers)
	}
	if resp.MineCount != 1 {
		t.Fatalf("mineCount = %d，期望 1", resp.MineCount)
	}
	if resp.SharedCount != 2 {
		t.Fatalf("sharedCount = %d，期望 2（全公司共享池）", resp.SharedCount)
	}
	if resp.SharedByMeCount != 1 {
		t.Fatalf("sharedByMeCount = %d，期望 1", resp.SharedByMeCount)
	}
}

// TestPeerListSharedScope 验证 shared 分支跨团队，平台身份为空。
func TestPeerListSharedScope(t *testing.T) {
	svc := peerServiceFixture()
	actor := scopeActor("u-sales", "team-a", role.Sales, "")

	resp, err := svc.List(context.Background(), actor, PeerScopeShared)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(resp.Peers) != 2 {
		t.Fatalf("shared 列表应含跨团队 2 条，实际 %d", len(resp.Peers))
	}

	platform := scopeActor("u-op", "", role.SuperAdmin, "")
	resp, err = svc.List(context.Background(), platform, PeerScopeShared)
	if err != nil {
		t.Fatalf("平台身份 List: %v", err)
	}
	if len(resp.Peers) != 0 || resp.MineCount != 0 || resp.SharedCount != 0 || resp.SharedByMeCount != 0 {
		t.Fatalf("平台身份应全空: %+v", resp)
	}
}

// TestPeerListInvalidScope 验证非法 scope 回 400。
func TestPeerListInvalidScope(t *testing.T) {
	svc := peerServiceFixture()
	actor := scopeActor("u-sales", "team-a", role.Sales, "")
	_, err := svc.List(context.Background(), actor, "team")
	if err == nil {
		t.Fatal("期望 400，实际无错误")
	}
	e, ok := errs.From(err)
	if !ok || e.Status != http.StatusBadRequest {
		t.Fatalf("期望 400，实际 %v", err)
	}
	if e.Msg != peerScopeInvalidMsg {
		t.Fatalf("文案 = %q，期望 %q", e.Msg, peerScopeInvalidMsg)
	}
}

// TestPeerToListResponse 验证 loadPeers 的兜底：relations 拆分、poolStatus 默认 private、
// sharedAt 空串、可空列保留 nil。
func TestPeerToListResponse(t *testing.T) {
	sharedAt := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	p := model.Peer{
		ID:        "p1",
		Company:   "甲公司",
		Country:   strPtr("DE"),
		Industry:  nil,
		Relations: strPtr("互补, ,竞争"),
		Contact:   nil,
		OwnerID:   "u1",
		TeamID:    "t1",
		// 模拟 NULL 与空串两种来源。
		PoolStatus:        nil,
		SharedBy:          strPtr("u1"),
		SharedAt:          &sharedAt,
		ShareReason:       nil,
		SharedFromTeamID:  strPtr("t9"),
		AdoptedFromPeerID: strPtr(""),
	}

	got := peerToResponse(&p)
	// Node 是 `split(",").filter(Boolean)`：只丢空串，空格项（truthy）会保留。
	if len(got.Relations) != 3 || got.Relations[0] != "互补" || got.Relations[1] != " " || got.Relations[2] != "竞争" {
		t.Fatalf("relations = %#v，期望 [互补 \" \" 竞争]", got.Relations)
	}
	if got.PoolStatus != "private" {
		t.Fatalf("poolStatus = %q，期望 private", got.PoolStatus)
	}
	if got.SharedAt != "2026-02-03T04:05:06.000Z" {
		t.Fatalf("sharedAt = %q", got.SharedAt)
	}
	if got.Industry != nil || got.Contact != nil {
		t.Fatalf("可空列应保持 nil: industry=%v contact=%v", got.Industry, got.Contact)
	}
	// 共享四列一律 `|| ""`：NULL 也要变空串，且键恒存在。
	if got.SharedBy != "u1" || got.ShareReason != "" || got.SharedFromTeamID != "t9" || got.AdoptedFromPeerID != "" {
		t.Fatalf("共享列兜底有误: %+v", got)
	}
	if got.CreatedAt != nil || got.UpdatedAt != nil {
		t.Fatalf("时间为空应保持 nil")
	}

	// 空 relations → 空数组而不是 nil。
	empty := peerToResponse(&model.Peer{ID: "p2"})
	if empty.Relations == nil || len(empty.Relations) != 0 {
		t.Fatalf("空 relations 应是空数组，实际 %#v", empty.Relations)
	}
	if empty.SharedAt != "" {
		t.Fatalf("空 sharedAt 应是 \"\"，实际 %q", empty.SharedAt)
	}
	if empty.PoolStatus != "private" {
		t.Fatalf("NULL poolStatus 应是 private，实际 %q", empty.PoolStatus)
	}
}
