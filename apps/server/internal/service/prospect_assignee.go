package service

import (
	"context"
	"fmt"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/role"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// ProspectAssigneeService 负责公海负责人下拉：GET /api/prospect-list/assignees。
//
// 对齐 GoodJob（packages/backend/src/routes/prospect-list.ts:549-555）：
//
//	if (!canManageProspectAssignments(user)) return { assignees: [] };
//	return { assignees: prospectAssigneesFor(user) };
//
// 其中 canManageProspectAssignments = hasIamPermission(user, "lead.assign")，
// prospectAssigneesFor = users.filter(status==="active" && teamId===user.teamId)
//
//	.map(({id,name,role,teamId}) => ({id,name,role,teamId}))
type ProspectAssigneeService interface {
	// List 返回当前身份有权管理时可选的负责人；无权限或平台身份返回空列表。
	List(ctx context.Context, actor *ctxs.Principal) ([]dto.ProspectAssignee, error)
}

type prospectAssigneeService struct {
	users repository.UserRepository
}

// NewProspectAssigneeService 构造公海负责人服务。
func NewProspectAssigneeService(users repository.UserRepository) ProspectAssigneeService {
	return &prospectAssigneeService{users: users}
}

// List 返回当前身份有权管理时可选的负责人；无权限或平台身份返回空列表。
//
// 无权限不是错误：Node 同样回 { assignees: [] }（200），前端据此隐藏分配入口。
func (s *prospectAssigneeService) List(ctx context.Context, actor *ctxs.Principal) ([]dto.ProspectAssignee, error) {
	if !canManageProspectAssignments(actor) {
		return []dto.ProspectAssignee{}, nil
	}
	teamID := actor.TeamID()
	if teamID == "" {
		return []dto.ProspectAssignee{}, nil
	}

	users, err := s.users.ListActiveByTeam(ctx, teamID)
	if err != nil {
		return nil, fmt.Errorf("读取公海负责人: %w", err)
	}

	out := make([]dto.ProspectAssignee, 0, len(users))
	for i := range users {
		u := &users[i]
		out = append(out, dto.ProspectAssignee{
			ID:     u.ID,
			Name:   u.Name,
			Role:   u.Role,
			TeamID: u.TeamID,
		})
	}
	return out, nil
}

// canManageProspectAssignments 复刻 Node canManageProspectAssignments =
// hasIamPermission(user, "lead.assign") 的 legacy 部分。
//
// 对齐 auth.ts:278-283 的 hasIamPermission：
//   - 带了 iamPermissions 快照：看 permissions["lead.assign"] 是否非空；
//   - 否则 super_admin 返回 false（GoodJob 平台超管不带 legacy 权限）；
//   - 其余按 legacyPermissionScope(role, "lead.assign") 判断。
//
// "lead.assign" 的 scopeModes 是 [org_unit, org_subtree, tenant]，不在 salesPermissions、
// 而在 managerExtraPermissions 里——所以 legacy 口径下只有 admin / manager 具备；
// sales 与 super_admin（无 IAM 权限时）都没有。
func canManageProspectAssignments(actor *ctxs.Principal) bool {
	if actor == nil || actor.User == nil {
		return false
	}
	if actor.HasIamPermissions() {
		return len(actor.User.IamPermissions["lead.assign"]) > 0
	}
	if actor.Role == role.SuperAdmin {
		return false
	}
	return actor.Role == role.Admin || actor.Role == role.Manager
}
