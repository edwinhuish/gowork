package repository

import (
	"context"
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
type TenantMembership struct {
	TenantID     string
	MembershipID string
	Revision     int
	RoleNames    []string
	Permissions  map[string][]string
}

// IamRepository 读取 IAM 相关数据，供能力快照组装。
type IamRepository interface {
	// FindPlatformIdentity 查平台运营身份；用户不是平台运营返回 (nil, nil)。
	FindPlatformIdentity(ctx context.Context, userID string) (*PlatformIdentity, error)
	// FindTenantMembership 查租户成员身份；用户不是任何租户成员返回 (nil, nil)。
	FindTenantMembership(ctx context.Context, userID string) (*TenantMembership, error)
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
// platform_roles / platform_role_permissions。
//
// 表在部分部署里可能不存在（例如只跑租户版本），查询报错时交给上层决定降级，
// 这里不吞错也不 panic。
func (r *iamRepo) FindPlatformIdentity(ctx context.Context, userID string) (*PlatformIdentity, error) {
	if r.db == nil {
		return nil, nil
	}

	var op struct {
		ID     string
		Status string
	}
	err := r.db.WithContext(ctx).
		Table("platform_operators").
		Select("id, status").
		Where("user_id = ?", userID).
		Take(&op).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound || isMissingTable(err) {
			return nil, nil
		}
		return nil, err
	}
	if op.Status != "" && op.Status != "active" {
		return nil, nil
	}

	roleNames, err := r.platformRoleNames(ctx, op.ID)
	if err != nil {
		return nil, err
	}
	perms, err := r.platformPermissions(ctx, op.ID)
	if err != nil {
		return nil, err
	}
	return &PlatformIdentity{
		OperatorID:  op.ID,
		RoleNames:   roleNames,
		Permissions: perms,
	}, nil
}

func (r *iamRepo) platformRoleNames(ctx context.Context, operatorID string) ([]string, error) {
	var names []string
	err := r.db.WithContext(ctx).
		Table("platform_operator_role_assignments AS a").
		Select("DISTINCT r.code").
		Joins("JOIN platform_roles AS r ON r.id = a.role_id").
		Where("a.operator_id = ?", operatorID).
		Order("r.code").
		Scan(&names).Error
	return names, err
}

// platformPermissions 把「角色 → 权限」摊平成 permission → []scope。
func (r *iamRepo) platformPermissions(ctx context.Context, operatorID string) (map[string][]string, error) {
	type row struct {
		PermissionCode string
		ScopeMode      string
	}
	var rows []row
	err := r.db.WithContext(ctx).
		Table("platform_operator_role_assignments AS a").
		Select("DISTINCT p.permission_code AS permission_code, p.scope_mode AS scope_mode").
		Joins("JOIN platform_role_permissions AS p ON p.role_id = a.role_id").
		Where("a.operator_id = ?", operatorID).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make(map[string][]string)
	for _, it := range rows {
		if it.PermissionCode == "" {
			continue
		}
		out[it.PermissionCode] = appendUnique(out[it.PermissionCode], it.ScopeMode)
	}
	return out, nil
}

// FindTenantMembership 查 tenant_memberships → member_role_assignments → roles /
// role_permission_bindings，并合并 member_permission_grants 的直接授权。
func (r *iamRepo) FindTenantMembership(ctx context.Context, userID string) (*TenantMembership, error) {
	if r.db == nil {
		return nil, nil
	}

	var m struct {
		ID       string
		TenantID string
		Revision int
	}
	err := r.db.WithContext(ctx).
		Table("tenant_memberships").
		Select("id, tenant_id, revision").
		Where("user_id = ?", userID).
		Take(&m).Error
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
	perms, err := r.memberPermissions(ctx, m.ID)
	if err != nil {
		return nil, err
	}
	if err := r.applyMemberGrants(ctx, m.ID, perms); err != nil {
		return nil, err
	}
	return &TenantMembership{
		TenantID:     m.TenantID,
		MembershipID: m.ID,
		Revision:     m.Revision,
		RoleNames:    roleNames,
		Permissions:  perms,
	}, nil
}

func (r *iamRepo) memberRoleNames(ctx context.Context, membershipID string) ([]string, error) {
	var names []string
	err := r.db.WithContext(ctx).
		Table("member_role_assignments AS a").
		Select("DISTINCT r.code").
		Joins("JOIN roles AS r ON r.id = a.role_id").
		Where("a.membership_id = ?", membershipID).
		Order("r.code").
		Scan(&names).Error
	return names, err
}

func (r *iamRepo) memberPermissions(ctx context.Context, membershipID string) (map[string][]string, error) {
	type row struct {
		PermissionCode string
		ScopeMode      string
	}
	var rows []row
	err := r.db.WithContext(ctx).
		Table("member_role_assignments AS a").
		Select("DISTINCT b.permission_code AS permission_code, b.scope_mode AS scope_mode").
		Joins("JOIN role_permission_bindings AS b ON b.role_id = a.role_id").
		Where("a.membership_id = ?", membershipID).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make(map[string][]string)
	for _, it := range rows {
		if it.PermissionCode == "" {
			continue
		}
		out[it.PermissionCode] = appendUnique(out[it.PermissionCode], it.ScopeMode)
	}
	return out, nil
}

// applyMemberGrants 把成员直接授权（member_permission_grants）合并进权限集合。
func (r *iamRepo) applyMemberGrants(ctx context.Context, membershipID string, perms map[string][]string) error {
	type row struct {
		PermissionCode string
		ScopeMode      string
	}
	var rows []row
	err := r.db.WithContext(ctx).
		Table("member_permission_grants").
		Select("permission_code, scope_mode").
		Where("membership_id = ? AND revoked_at IS NULL", membershipID).
		Scan(&rows).Error
	if err != nil {
		return err
	}
	for _, it := range rows {
		if it.PermissionCode == "" {
			continue
		}
		perms[it.PermissionCode] = appendUnique(perms[it.PermissionCode], it.ScopeMode)
	}
	return nil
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
