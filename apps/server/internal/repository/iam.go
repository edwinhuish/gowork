package repository

import (
	"context"
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// PlatformIdentity 是「平台运营身份」的查询结果。
type PlatformIdentity struct {
	OperatorID  string
	RoleNames   []string
	Permissions map[string][]string
}

// TenantMembership 是「租户成员身份」的查询结果。
// Revision 对齐 Node 的 `${tenants.authz_revision}:${membership_auth_version}`。
type TenantMembership struct {
	TenantID     string
	MembershipID string
	Revision     string
	RoleNames    []string
}

// IamCapabilitySnapshotView 是能力快照的仓储层载体，字段与前端 models.ts 的
// IamCapabilitySnapshot 一一对应（handler 层转成 dto.IamCapabilitySnapshot 输出）。
// permissions 是 permissionCode → scope 数组；roleNames 是角色展示名。
type IamCapabilitySnapshotView struct {
	SchemaVersion string
	TenantID      string
	MembershipID  string
	Revision      string
	Source        string
	Permissions   map[string][]string
	RoleNames     []string
	GeneratedAt   string
}

// IamRepository 读取 IAM 相关数据，供能力快照组装。
type IamRepository interface {
	// FindPlatformIdentity 查平台运营身份；用户不是平台运营返回 (nil, nil)。
	FindPlatformIdentity(ctx context.Context, userID string) (*PlatformIdentity, error)
	// FindTenantMembership 查租户成员身份；teamID 非空时限定该租户（Node 查询带
	// tm.tenant_id = actor.teamId）。用户不是任何租户成员返回 (nil, nil)。
	FindTenantMembership(ctx context.Context, userID, teamID string) (*TenantMembership, error)
}

type iamRepo struct {
	db *gorm.DB
}

// NewIamRepository 构造 IAM 仓储。db 为 nil 时（仓储未接线）一律返回「无身份」，
// 让上层自然回退到 legacy 分支，而不是把服务启动失败。
func NewIamRepository(db *gorm.DB) IamRepository {
	return &iamRepo{db: db}
}

// FindPlatformIdentity 查 platform_operators → platform_operator_role_assignments →
// platform_roles / platform_role_permissions。权限一律 tenant 全范围（Node 的
// loadIamCapabilitySnapshot 平台分支就是 addScope(..., "tenant")），角色名取
// platform_roles.name。表在部分部署里可能不存在（例如只跑租户版本），
// 查询报错时交给上层决定降级，这里不吞错也不 panic。
func (r *iamRepo) FindPlatformIdentity(ctx context.Context, userID string) (*PlatformIdentity, error) {
	if r.db == nil {
		return nil, nil
	}

	type opRow struct {
		ID         string
		Status     string
		Permission string
		RoleName   string
	}
	var rows []opRow
	err := r.db.WithContext(ctx).
		Table("platform_operators AS po").
		Select("DISTINCT po.id AS id, po.status AS status, prp.permission_code AS permission, pr.name AS role_name").
		Joins("JOIN platform_operator_role_assignments AS pora ON pora.operator_id = po.id AND pora.status = 'active'").
		Joins("JOIN platform_roles AS pr ON pr.id = pora.role_id AND pr.status = 'active'").
		Joins("JOIN platform_role_permissions AS prp ON prp.role_id = pr.id").
		Where("po.user_id = ? AND po.status = 'active'", userID).
		Scan(&rows).Error
	if err != nil {
		if isMissingTable(err) {
			return nil, nil
		}
		return nil, err
	}
	if len(rows) == 0 {
		// 有 platform_operator 行但没有任何 active 角色/权限绑定：不进平台分支。
		var op struct {
			ID     string
			Status string
		}
		if err := r.db.WithContext(ctx).
			Table("platform_operators").
			Select("id, status").
			Where("user_id = ? AND status = 'active'", userID).
			Take(&op).Error; err == nil && op.Status == "active" {
			return &PlatformIdentity{OperatorID: op.ID}, nil
		}
		return nil, nil
	}

	perms := make(map[string][]string)
	roleNames := []string{}
	seenRoles := map[string]bool{}
	for _, it := range rows {
		if it.Permission != "" {
			perms[it.Permission] = appendUnique(perms[it.Permission], "tenant")
		}
		if it.RoleName != "" && !seenRoles[it.RoleName] {
			seenRoles[it.RoleName] = true
			roleNames = append(roleNames, it.RoleName)
		}
	}
	return &PlatformIdentity{OperatorID: rows[0].ID, RoleNames: roleNames, Permissions: perms}, nil
}

// FindTenantMembership 查 active 的 tenant_memberships（租户须 trial/active），返回
// membership 与租户授权版本；角色名与权限聚合由上层走求值正本（ResolvePermissionScopes）。
func (r *iamRepo) FindTenantMembership(ctx context.Context, userID, teamID string) (*TenantMembership, error) {
	if r.db == nil {
		return nil, nil
	}

	var m struct {
		ID                    string
		TenantID              string
		AuthzRevision         int
		MembershipAuthVersion int
	}
	q := r.db.WithContext(ctx).
		Table("tenant_memberships AS tm").
		Select("tm.id, tm.tenant_id, t.authz_revision, tm.membership_auth_version").
		Joins("JOIN tenants AS t ON t.id = tm.tenant_id AND t.status IN ('trial','active')").
		Where("tm.user_id = ? AND tm.status = 'active'", userID)
	if teamID != "" {
		q = q.Where("tm.tenant_id = ?", teamID)
	}
	err := q.Limit(1).Take(&m).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound || isMissingTable(err) {
			return nil, nil
		}
		return nil, err
	}

	roleNames, err := r.memberRoleNames(ctx, m.ID)
	if err != nil {
		return nil, err
	}
	return &TenantMembership{
		TenantID:     m.TenantID,
		MembershipID: m.ID,
		Revision:     fmt.Sprintf("%d:%d", m.AuthzRevision, m.MembershipAuthVersion),
		RoleNames:    roleNames,
	}, nil
}

func (r *iamRepo) memberRoleNames(ctx context.Context, membershipID string) ([]string, error) {
	var names []string
	err := r.db.WithContext(ctx).
		Table("member_role_assignments AS a").
		Select("DISTINCT r.name").
		Joins("JOIN roles AS r ON r.tenant_id = a.tenant_id AND r.id = a.role_id AND r.status = 'active'").
		Where("a.membership_id = ?", membershipID).
		Scan(&names).Error
	return names, err
}

// isMissingTable 识别「表不存在」这类驱动错误（SQLite / MySQL / PostgreSQL 措辞不同）。
//
// IAM 表在部分部署里缺失是正常形态（只跑租户版或 legacy 库）：此时上层应回退到
// legacy 分支，而不是把权限快照接口打成 5xx。
func isMissingTable(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "no such table") || // sqlite
		strings.Contains(msg, "doesn't exist") || // mysql
		strings.Contains(msg, "does not exist") // postgres (relation ... does not exist)
}

func appendUnique(list []string, v string) []string {
	if v == "" {
		return list
	}
	for _, it := range list {
		if it == v {
			return list
		}
	}
	return append(list, v)
}
