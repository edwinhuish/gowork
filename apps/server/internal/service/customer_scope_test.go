package service

import (
	"testing"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/authz"
	"example.com/app/internal/pkg/role"
	"example.com/app/internal/server/ctxs"
)

// 本文件的用例全部是纯函数测试：不建库、不连 MySQL，只构造客户切片与身份，
// 断言「谁能看到哪条客户」。数据取自 Node 侧三类典型场景：
//   - 本团队自有客户（owner 是本人 / 同事 / 主管）
//   - 本团队公池客户
//   - 其他团队客户
func scopeFixture() []model.Customer {
	return []model.Customer{
		{ID: "c-sales-own", OwnerID: "u-sales", TeamID: "t1", PoolStatus: "owned"},
		{ID: "c-manager-own", OwnerID: "u-manager", TeamID: "t1", PoolStatus: "owned"},
		{ID: "c-admin-own", OwnerID: "u-admin", TeamID: "t1", PoolStatus: "owned"},
		{ID: "c-public", OwnerID: "", TeamID: "t1", PoolStatus: "public"},
		{ID: "c-other-team", OwnerID: "u-outsider", TeamID: "t2", PoolStatus: "owned"},
		{ID: "c-other-team-public", OwnerID: "", TeamID: "t2", PoolStatus: "public"},
	}
}

func scopeActor(id, teamID, roleName, iamSource string) *ctxs.Principal {
	return &ctxs.Principal{
		UserID: id,
		Role:   roleName,
		User: &dto.UserResponse{
			ID:        id,
			TeamID:    teamID,
			Role:      roleName,
			IamSource: iamSource,
		},
	}
}

func customerIDs(list []model.Customer) map[string]bool {
	out := make(map[string]bool, len(list))
	for _, c := range list {
		out[c.ID] = true
	}
	return out
}

func TestIsPublicCustomer(t *testing.T) {
	cases := []struct {
		name   string
		status string
		want   bool
	}{
		{"公池", "public", true},
		{"已归属", "owned", false},
		{"空串按已归属处理", "", false},
		{"其他值按已归属处理", "claimed", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := model.Customer{PoolStatus: tc.status}
			if got := IsPublicCustomer(&c); got != tc.want {
				t.Fatalf("IsPublicCustomer(%q) = %v, want %v", tc.status, got, tc.want)
			}
		})
	}
}

func TestIsPlatformIdentity(t *testing.T) {
	cases := []struct {
		name  string
		actor *ctxs.Principal
		want  bool
	}{
		{"iamSource=platform", scopeActor("u1", "t1", role.Admin, dto.IamSourcePlatform), true},
		{"无 iamSource 的 super_admin", scopeActor("u1", "", role.SuperAdmin, ""), true},
		{"有 iamSource 的 super_admin 走租户身份", scopeActor("u1", "t1", role.SuperAdmin, dto.IamSourceIam), false},
		{"legacy admin", scopeActor("u1", "t1", role.Admin, dto.IamSourceLegacyCompatibility), false},
		{"无身份", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := authz.IsPlatformIdentity(tc.actor); got != tc.want {
				t.Fatalf("authz.IsPlatformIdentity() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestOwnedCustomersFor(t *testing.T) {
	customers := scopeFixture()

	t.Run("sales 只看本人", func(t *testing.T) {
		got := customerIDs(OwnedCustomersFor(customers, scopeActor("u-sales", "t1", role.Sales, dto.IamSourceLegacyCompatibility)))
		want := map[string]bool{"c-sales-own": true}
		assertIDs(t, got, want)
	})

	t.Run("manager 看同团队非公池", func(t *testing.T) {
		got := customerIDs(OwnedCustomersFor(customers, scopeActor("u-manager", "t1", role.Manager, dto.IamSourceLegacyCompatibility)))
		want := map[string]bool{"c-sales-own": true, "c-manager-own": true, "c-admin-own": true}
		assertIDs(t, got, want)
	})

	t.Run("admin 看同团队非公池", func(t *testing.T) {
		got := customerIDs(OwnedCustomersFor(customers, scopeActor("u-admin", "t1", role.Admin, dto.IamSourceLegacyCompatibility)))
		want := map[string]bool{"c-sales-own": true, "c-manager-own": true, "c-admin-own": true}
		assertIDs(t, got, want)
	})

	t.Run("租户内 super_admin 看全部非公池", func(t *testing.T) {
		got := customerIDs(OwnedCustomersFor(customers, scopeActor("u-root", "t1", role.SuperAdmin, dto.IamSourceIam)))
		want := map[string]bool{
			"c-sales-own":   true,
			"c-manager-own": true,
			"c-admin-own":   true,
			"c-other-team":  true,
		}
		assertIDs(t, got, want)
	})

	t.Run("平台身份看不到任何客户", func(t *testing.T) {
		got := OwnedCustomersFor(customers, scopeActor("u-platform", "", role.SuperAdmin, dto.IamSourcePlatform))
		if len(got) != 0 {
			t.Fatalf("平台身份应返回空，实际 %d 条", len(got))
		}
	})

	t.Run("未知角色按本人处理", func(t *testing.T) {
		got := customerIDs(OwnedCustomersFor(customers, scopeActor("u-sales", "t1", "sales_lead", dto.IamSourceLegacyCompatibility)))
		assertIDs(t, got, map[string]bool{"c-sales-own": true})
	})

	t.Run("无身份返回空", func(t *testing.T) {
		if got := OwnedCustomersFor(customers, nil); len(got) != 0 {
			t.Fatalf("nil 身份应返回空，实际 %d 条", len(got))
		}
	})
}

func TestPublicPoolCustomersFor(t *testing.T) {
	customers := scopeFixture()

	t.Run("sales 看本团队公池", func(t *testing.T) {
		got := customerIDs(PublicPoolCustomersFor(customers, scopeActor("u-sales", "t1", role.Sales, dto.IamSourceLegacyCompatibility)))
		assertIDs(t, got, map[string]bool{"c-public": true})
	})

	t.Run("manager 看本团队公池", func(t *testing.T) {
		got := customerIDs(PublicPoolCustomersFor(customers, scopeActor("u-manager", "t1", role.Manager, dto.IamSourceLegacyCompatibility)))
		assertIDs(t, got, map[string]bool{"c-public": true})
	})

	t.Run("平台身份返回空", func(t *testing.T) {
		got := PublicPoolCustomersFor(customers, scopeActor("u-platform", "", role.SuperAdmin, dto.IamSourcePlatform))
		if len(got) != 0 {
			t.Fatalf("平台身份公池应返回空，实际 %d 条", len(got))
		}
	})

	t.Run("无身份返回空", func(t *testing.T) {
		if got := PublicPoolCustomersFor(customers, nil); len(got) != 0 {
			t.Fatalf("nil 身份应返回空，实际 %d 条", len(got))
		}
	})
}

func TestPoolCounts(t *testing.T) {
	customers := scopeFixture()

	cases := []struct {
		name       string
		actor      *ctxs.Principal
		wantMine   int
		wantPublic int
	}{
		{"sales", scopeActor("u-sales", "t1", role.Sales, dto.IamSourceLegacyCompatibility), 1, 1},
		{"admin", scopeActor("u-admin", "t1", role.Admin, dto.IamSourceLegacyCompatibility), 3, 1},
		{"平台身份", scopeActor("u-platform", "", role.SuperAdmin, dto.IamSourcePlatform), 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mine, public := PoolCounts(customers, tc.actor)
			if mine != tc.wantMine || public != tc.wantPublic {
				t.Fatalf("PoolCounts() = (%d, %d), want (%d, %d)", mine, public, tc.wantMine, tc.wantPublic)
			}
		})
	}
}

func assertIDs(t *testing.T, got, want map[string]bool) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("返回 %d 条 %v，期望 %d 条 %v", len(got), got, len(want), want)
	}
	for id := range want {
		if !got[id] {
			t.Fatalf("缺少客户 %q，实际 %v", id, got)
		}
	}
}
