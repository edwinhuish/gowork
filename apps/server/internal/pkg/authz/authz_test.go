package authz

import (
	"testing"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/role"
	"example.com/app/internal/server/ctxs"
)

// 纯函数测试：不建库，只构造身份，断言「谁能看到谁 / 哪些身份被守卫拦下」。
// 场景取自 Node 侧典型分支（service/customer_scope_test.go 的同源用例）。
func actor(id, teamID, roleName, iamSource string) *ctxs.Principal {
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

func TestIsPlatformIdentity(t *testing.T) {
	cases := []struct {
		name  string
		input *ctxs.Principal
		want  bool
	}{
		{"iamSource=platform", actor("u1", "t1", role.Admin, dto.IamSourcePlatform), true},
		{"无 iamSource 的 super_admin", actor("u1", "", role.SuperAdmin, ""), true},
		{"有 iamSource 的 super_admin 走租户身份", actor("u1", "t1", role.SuperAdmin, dto.IamSourceIam), false},
		{"legacy admin", actor("u1", "t1", role.Admin, dto.IamSourceLegacyCompatibility), false},
		{"无身份", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsPlatformIdentity(tc.input); got != tc.want {
				t.Fatalf("IsPlatformIdentity() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCanSeeOwner(t *testing.T) {
	cases := []struct {
		name    string
		input   *ctxs.Principal
		ownerID string
		teamID  string
		want    bool
	}{
		{"sales 本人", actor("u1", "t1", role.Sales, dto.IamSourceLegacyCompatibility), "u1", "t1", true},
		{"sales 他人", actor("u1", "t1", role.Sales, dto.IamSourceLegacyCompatibility), "u2", "t1", false},
		{"admin 同团队", actor("u1", "t1", role.Admin, dto.IamSourceLegacyCompatibility), "u2", "t1", true},
		{"admin 跨团队", actor("u1", "t1", role.Admin, dto.IamSourceLegacyCompatibility), "u2", "t2", false},
		{"manager 同团队", actor("u1", "t1", role.Manager, dto.IamSourceLegacyCompatibility), "u2", "t1", true},
		{"manager 跨团队", actor("u1", "t1", role.Manager, dto.IamSourceLegacyCompatibility), "u2", "t2", false},
		{"租户内 super_admin", actor("u1", "t1", role.SuperAdmin, dto.IamSourceIam), "u2", "t2", true},
		{"平台身份不可见", actor("u1", "", role.SuperAdmin, dto.IamSourcePlatform), "u1", "t1", false},
		{"无身份不可见", nil, "u1", "t1", false},
		{"未知角色按本人", actor("u1", "t1", "sales_lead", dto.IamSourceLegacyCompatibility), "u2", "t1", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := CanSeeOwner(tc.input, tc.ownerID, tc.teamID); got != tc.want {
				t.Fatalf("CanSeeOwner(%q, %q) = %v, want %v", tc.ownerID, tc.teamID, got, tc.want)
			}
		})
	}
}

func TestCanSeeOwnerIamPermissions(t *testing.T) {
	// 带 IAM 权限但未解析出数据范围：一律收紧为不可见（对齐 Node 分支）。
	a := actor("u1", "t1", role.Admin, dto.IamSourceIam)
	a.User.IamPermissions = map[string][]string{"customer.read": {"*"}}
	if CanSeeOwner(a, "u1", "t1") {
		t.Fatal("带 permissions 的身份应一律不可见")
	}
}

func TestRequireBusinessIdentity(t *testing.T) {
	cases := []struct {
		name    string
		input   *ctxs.Principal
		wantErr bool
	}{
		{"普通 sales", actor("u1", "t1", role.Sales, dto.IamSourceLegacyCompatibility), false},
		{"无身份", nil, true},
		{"无 UserID", actor("", "t1", role.Sales, dto.IamSourceLegacyCompatibility), true},
		{"平台身份", actor("u1", "", role.SuperAdmin, dto.IamSourcePlatform), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := RequireBusinessIdentity(tc.input)
			if (err != nil) != tc.wantErr {
				t.Fatalf("RequireBusinessIdentity() = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}
