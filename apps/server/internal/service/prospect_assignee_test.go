package service

// 守住公海负责人的三条权限口径（对齐 Node canManageProspectAssignments =
// hasIamPermission(user, "lead.assign")）以及团队过滤：
//   - 无 lead.assign（sales、super_admin 无 IAM 权限）→ 空列表；
//   - admin / manager（legacy 有权）→ 本团队在职账号；
//   - 带 IAM 权限快照时按权限码判定，而不是按 legacy 角色。

import (
	"context"
	"testing"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

func newAssigneeFixture() (ProspectAssigneeService, *fakeNameRepo) {
	repo := &fakeNameRepo{users: map[string]model.User{
		"u_mgr": {ID: "u_mgr", Name: "经理", Role: "manager", TeamID: "t1", Status: model.UserStatusActive},
		"u_s1":  {ID: "u_s1", Name: "销售一", Role: "sales", TeamID: "t1", Status: model.UserStatusActive},
		"u_off": {ID: "u_off", Name: "离职", Role: "sales", TeamID: "t1", Status: model.UserStatusDisabled},
		"u_t2":  {ID: "u_t2", Name: "他队", Role: "sales", TeamID: "t2", Status: model.UserStatusActive},
	}}
	return NewProspectAssigneeService(repo), repo
}

func assigneePrincipal(role, teamID string, iam map[string][]string) *ctxs.Principal {
	return &ctxs.Principal{
		UserID: "u_caller",
		Role:   role,
		User:   &dto.UserResponse{TeamID: teamID, Role: role, IamPermissions: iam},
	}
}

func TestProspectAssigneeService_PermissionBranches(t *testing.T) {
	cases := []struct {
		name    string
		actor   *ctxs.Principal
		wantIDs []string
	}{
		{"sales 无权限→空", assigneePrincipal("sales", "t1", nil), []string{}},
		{"super_admin 无 IAM 权限→空", assigneePrincipal("super_admin", "t1", nil), []string{}},
		{"admin legacy 有权→本团队在职", assigneePrincipal("admin", "t1", nil), []string{"u_mgr", "u_s1"}},
		{"manager legacy 有权→本团队在职", assigneePrincipal("manager", "t1", nil), []string{"u_mgr", "u_s1"}},
		{"IAM 快照含 lead.assign→放行", assigneePrincipal("sales", "t1", map[string][]string{"lead.assign": {"tenant"}}), []string{"u_mgr", "u_s1"}},
		{"IAM 快照不含 lead.assign→收紧", assigneePrincipal("admin", "t1", map[string][]string{"lead.read": {"tenant"}}), []string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newAssigneeFixture()
			got, err := svc.List(context.Background(), tc.actor)
			if err != nil {
				t.Fatalf("List: %v", err)
			}
			ids := make(map[string]bool, len(got))
			for i := range got {
				ids[got[i].ID] = true
			}
			if len(got) != len(tc.wantIDs) {
				t.Fatalf("期望 %d 条，实得 %d: %v", len(tc.wantIDs), len(got), ids)
			}
			for _, id := range tc.wantIDs {
				if !ids[id] {
					t.Fatalf("缺 %s，实得 %v", id, ids)
				}
			}
		})
	}
}

func TestProspectAssigneeService_Fields(t *testing.T) {
	svc, _ := newAssigneeFixture()
	got, err := svc.List(context.Background(), assigneePrincipal("admin", "t1", nil))
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	for i := range got {
		if got[i].ID == "" || got[i].Name == "" || got[i].Role == "" || got[i].TeamID != "t1" {
			t.Fatalf("字段缺失或团队不符: %+v", got[i])
		}
	}
}

// 保证 fake 实现贴合仓储接口（接口演进时这里会编译失败而不是运行期出错）。
var _ repository.UserRepository = (*fakeNameRepo)(nil)
