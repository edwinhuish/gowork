package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"example.com/app/internal/model"
)

// IamMgmtRepository 是成员与组织域（TODO C1）的数据访问接口。
//
// 与单表业务域不同，这里的写路径大量是「按条件批量 UPDATE / 原生 SQL」，
// 全部集中在仓储层；service 只编排业务校验与事务。
type IamMgmtRepository interface {
	// ---- 查询 ----
	FindTenant(ctx context.Context, tenantID string) (*model.Tenant, error)
	ListRoles(ctx context.Context, tenantID string) ([]model.Role, error)
	ListRolesOrdered(ctx context.Context, tenantID string) ([]model.Role, error)
	FindRole(ctx context.Context, tenantID, roleID string) (*model.Role, error)
	ListMemberships(ctx context.Context, tenantID string) ([]model.TenantMembership, error)
	// FindMembership 按租户 + 用户主键取成员身份（Node 的 JOIN users 过滤）。
	FindMembership(ctx context.Context, tenantID, userID string) (*model.TenantMembership, error)
	FindMembershipByID(ctx context.Context, tenantID, membershipID string) (*model.TenantMembership, error)
	ListOrgUnits(ctx context.Context, tenantID string) ([]model.OrganizationUnit, error)
	FindOrgUnit(ctx context.Context, tenantID, orgUnitID string) (*model.OrganizationUnit, error)
	// ListOrgRelations 取成员的全部未关闭组织关系（valid_until IS NULL）。
	ListOrgRelations(ctx context.Context, tenantID string, membershipID string) ([]model.OrganizationMembership, error)
	// ListOrgRelationsForTenant 取租户下全部未关闭的组织关系（memberCount 统计用）。
	ListOrgRelationsForTenant(ctx context.Context, tenantID string) ([]model.OrganizationMembership, error)
	CountPlatformOperator(ctx context.Context, userID string) (int64, error)
	CountPendingApprovals(ctx context.Context, tenantID, membershipID string) (int64, error)
	// CountLegacyAdmins 统计某租户还有多少个 active 的 legacy_admin 角色分配
	// （membership 同为 active），供「最后一个管理员」检查。
	CountLegacyAdmins(ctx context.Context, tenantID string) (int64, error)
	// HasBusinessReference 探测某成员在业务表里是否还有引用（LIMIT 1）。
	// 表不存在等错误一律当作「无引用」返回 false（sqlite 环境里业务表可能未建）。
	HasBusinessReference(ctx context.Context, table, column, tenantID, membershipID string) bool
	// CountPrimaryOccupants 统计把某组织节点设为主组织且身份仍有效的成员数。
	CountPrimaryOccupants(ctx context.Context, tenantID, orgUnitID string) (int64, error)
	// HasActiveChildOrg 报告某组织节点是否有 active 子节点。
	HasActiveChildOrg(ctx context.Context, tenantID, orgUnitID string) (bool, error)

	// ---- 写入 ----
	CreateUser(ctx context.Context, u *model.User) error
	UpdateUserAuth(ctx context.Context, userID, teamID string, cols map[string]any) (int64, error)
	DeleteUser(ctx context.Context, userID, teamID string) (int64, error)
	FindUserByEmail(ctx context.Context, email string) (*model.User, error)
	FindUserByID(ctx context.Context, userID string) (*model.User, error)
	CreateMembership(ctx context.Context, m *model.TenantMembership) error
	UpdateMembership(ctx context.Context, membershipID, tenantID string, cols map[string]any) (int64, error)
	DeleteMembershipsByUser(ctx context.Context, tenantID, userID string) (int64, error)
	// CountOtherMemberships 统计用户在其它租户下的成员身份数（删除后的 identity 判定）。
	CountOtherMemberships(ctx context.Context, tenantID, userID string) (int64, error)
	CreateRoleAssignment(ctx context.Context, a *model.MemberRoleAssignment) error
	// UpsertOrgRelation 按 uk(tenant_id, membership_id, org_unit_id, relation_type) upsert。
	UpsertOrgRelation(ctx context.Context, rel *model.OrganizationMembership) error
	// CloseOrgRelations 关闭成员当前的全部组织关系（valid_until = now），返回关闭行数。
	CloseOrgRelations(ctx context.Context, tenantID, membershipID string, now time.Time) (int64, error)
	// ClosePrimaryRelation 只关闭 primary 关系（member.update 换主组织时用）。
	ClosePrimaryRelation(ctx context.Context, tenantID, membershipID string, now time.Time) (int64, error)
	CreateOrgUnit(ctx context.Context, u *model.OrganizationUnit) error
	UpdateOrgUnit(ctx context.Context, orgUnitID, tenantID string, cols map[string]any) (int64, error)
	// MoveOrgSubtree 重写子孙 path 并平移 depth，返回受影响行数（不含自身）。
	MoveOrgSubtree(ctx context.Context, tenantID, oldPrefix, newPrefix string, delta int) (int64, error)
	CountOrgSubtreeDepth(ctx context.Context, tenantID, oldPrefix string) (int, error)
	CreateAuditEvent(ctx context.Context, e *model.AuthorizationAuditEvent) error
	// BumpTenantRevision 租户授权版本 +1，返回新版本号。
	BumpTenantRevision(ctx context.Context, tenantID string, now time.Time) (int, error)
	// BumpMemberRevision 成员授权版本 +1（含 '' 租户级行的 upsert），返回新版本号。
	BumpMemberRevision(ctx context.Context, tenantID, membershipID string, delta int, now time.Time) (int, error)
	// DeleteMemberAuthData 级联删除成员的授权数据（角色分配 / 组织关系 / 授权版本）。
	DeleteMemberAuthData(ctx context.Context, tenantID, membershipID string) error
	// DeleteMemberGrants 删除 member_permission_grants（无模型，原生 SQL；缺表忽略）。
	DeleteMemberGrants(ctx context.Context, membershipID string) error

	// ---- 角色与权限（TODO C2） ----
	// ListActivePermissions 取 active 权限目录（module_name, code 排序）。
	ListActivePermissions(ctx context.Context) ([]model.Permission, error)
	// ListRoleBindings 取租户下全部角色权限绑定。
	ListRoleBindings(ctx context.Context, tenantID string) ([]model.RolePermissionBinding, error)
	// ListActiveAssignments 取租户下 active 的成员角色分配。
	ListActiveAssignments(ctx context.Context, tenantID string) ([]model.MemberRoleAssignment, error)
	ListActiveAssignmentsForMembership(ctx context.Context, tenantID, membershipID string) ([]model.MemberRoleAssignment, error)
	// CreateRole 写入新角色行。
	CreateRole(ctx context.Context, r *model.Role) error
	// UpdateRole 按租户 + 角色 id 更新列。
	UpdateRole(ctx context.Context, roleID, tenantID string, cols map[string]any) (int64, error)
	// FindRoleAnyStatus 按租户 + 角色 id 取角色（不限状态）。
	FindRoleAnyStatus(ctx context.Context, tenantID, roleID string) (*model.Role, error)
	// CopyRoleBindings 把源角色的绑定复制到目标角色（新 id，保留 scope_config_json）。
	CopyRoleBindings(ctx context.Context, tenantID, sourceRoleID, targetRoleID, createdBy string, now time.Time) (int64, error)
	// ReplaceRoleBindings 删除角色的全部绑定后重插，返回绑定数。
	ReplaceRoleBindings(ctx context.Context, tenantID, roleID, createdBy string, now time.Time, entries []model.RolePermissionBinding) error
	// ListActiveRoleAssignmentsForRole 取挂在某角色下的 active 成员分配。
	ListActiveRoleAssignmentsForRole(ctx context.Context, tenantID, roleID string) ([]model.MemberRoleAssignment, error)
	// RevokeActiveAssignments 把成员的全部 active 角色分配置 revoked。
	RevokeActiveAssignments(ctx context.Context, tenantID, membershipID, revokedBy string, now time.Time) (int64, error)
	// UpsertRoleAssignment 按 uk(tenant_id, membership_id, role_id) 重建 active 分配。
	UpsertRoleAssignment(ctx context.Context, a *model.MemberRoleAssignment) error
	// CountActiveAssignmentsByRole 统计角色下 active 分配数（disable 校验用）。
	CountActiveAssignmentsByRole(ctx context.Context, tenantID, roleID string) (int64, error)

	// ---- 临时授权与审计（TODO C3） ----
	// CreateGrant 插入一条 member_permission_grants。
	CreateGrant(ctx context.Context, g *model.MemberPermissionGrant) error
	// FindGrant 按租户 + id 取授权行（不限状态）。
	FindGrant(ctx context.Context, tenantID, grantID string) (*model.MemberPermissionGrant, error)
	// RevokeGrant 把 active 授权置 revoked，返回受影响行数（0 = 不存在 active 授权）。
	RevokeGrant(ctx context.Context, tenantID, grantID, revokedBy string, now time.Time) (int64, error)
	// ListGrantsForMembership 取成员的临时授权（created_at DESC）。
	ListGrantsForMembership(ctx context.Context, tenantID, membershipID string) ([]model.MemberPermissionGrant, error)
	// ListAuditEvents 按租户取审计事件（created_at DESC, id DESC，limit 已截断）。
	ListAuditEvents(ctx context.Context, tenantID, targetType string, limit int) ([]model.AuthorizationAuditEvent, error)
	// ListActiveGrantsForMembership 取成员未过期的 active 临时授权（求值用）。
	ListActiveGrantsForMembership(ctx context.Context, tenantID, membershipID string, now time.Time) ([]model.MemberPermissionGrant, error)
}

type iamMgmtRepository struct {
	db *gorm.DB
}

// NewIamMgmtRepository 构造成员与组织仓储。
func NewIamMgmtRepository(db *gorm.DB) IamMgmtRepository {
	return &iamMgmtRepository{db: db}
}

func (r *iamMgmtRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

// ---- 查询 ----

func (r *iamMgmtRepository) FindTenant(ctx context.Context, tenantID string) (*model.Tenant, error) {
	var t model.Tenant
	err := r.conn(ctx).Where("id = ?", tenantID).Take(&t).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &t, nil
}

func (r *iamMgmtRepository) ListRoles(ctx context.Context, tenantID string) ([]model.Role, error) {
	var list []model.Role
	err := r.conn(ctx).Where("tenant_id = ?", tenantID).Order("created_at").Find(&list).Error
	return list, err
}

// ListRolesOrdered 对齐 Node queryOverview：is_protected DESC, name ASC。
func (r *iamMgmtRepository) ListRolesOrdered(ctx context.Context, tenantID string) ([]model.Role, error) {
	var list []model.Role
	err := r.conn(ctx).
		Where("tenant_id = ?", tenantID).
		Order("is_protected DESC, name").
		Find(&list).Error
	return list, err
}

func (r *iamMgmtRepository) FindRole(ctx context.Context, tenantID, roleID string) (*model.Role, error) {
	var role model.Role
	err := r.conn(ctx).
		Where("tenant_id = ? AND id = ? AND status = ?", tenantID, roleID, "active").
		Take(&role).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &role, nil
}

func (r *iamMgmtRepository) ListMemberships(ctx context.Context, tenantID string) ([]model.TenantMembership, error) {
	var list []model.TenantMembership
	err := r.conn(ctx).
		Where("tenant_id = ?", tenantID).
		Order("status, created_at").
		Find(&list).Error
	return list, err
}

func (r *iamMgmtRepository) FindMembership(ctx context.Context, tenantID, userID string) (*model.TenantMembership, error) {
	var m model.TenantMembership
	err := r.conn(ctx).
		Where("tenant_id = ? AND user_id = ?", tenantID, userID).
		Take(&m).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *iamMgmtRepository) FindMembershipByID(ctx context.Context, tenantID, membershipID string) (*model.TenantMembership, error) {
	var m model.TenantMembership
	err := r.conn(ctx).
		Where("tenant_id = ? AND id = ?", tenantID, membershipID).
		Take(&m).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *iamMgmtRepository) ListOrgUnits(ctx context.Context, tenantID string) ([]model.OrganizationUnit, error) {
	var list []model.OrganizationUnit
	err := r.conn(ctx).
		Where("tenant_id = ?", tenantID).
		Order("path, sort_order, name").
		Find(&list).Error
	return list, err
}

func (r *iamMgmtRepository) FindOrgUnit(ctx context.Context, tenantID, orgUnitID string) (*model.OrganizationUnit, error) {
	var u model.OrganizationUnit
	err := r.conn(ctx).
		Where("tenant_id = ? AND id = ?", tenantID, orgUnitID).
		Take(&u).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &u, nil
}

func (r *iamMgmtRepository) ListOrgRelations(ctx context.Context, tenantID string, membershipID string) ([]model.OrganizationMembership, error) {
	var list []model.OrganizationMembership
	err := r.conn(ctx).
		Where("tenant_id = ? AND membership_id = ? AND valid_until IS NULL", tenantID, membershipID).
		Find(&list).Error
	return list, err
}

func (r *iamMgmtRepository) ListOrgRelationsForTenant(ctx context.Context, tenantID string) ([]model.OrganizationMembership, error) {
	var list []model.OrganizationMembership
	err := r.conn(ctx).
		Where("tenant_id = ? AND valid_until IS NULL", tenantID).
		Find(&list).Error
	return list, err
}

func (r *iamMgmtRepository) CountPlatformOperator(ctx context.Context, userID string) (int64, error) {
	var n int64
	err := r.conn(ctx).Model(&model.PlatformOperator{}).
		Where("user_id = ?", userID).Count(&n).Error
	if isMissingTable(err) {
		return 0, nil
	}
	return n, err
}

func (r *iamMgmtRepository) CountPendingApprovals(ctx context.Context, tenantID, membershipID string) (int64, error) {
	var n int64
	err := r.conn(ctx).Model(&model.ApprovalTask{}).
		Where("tenant_id = ? AND assignee_membership_id = ? AND status = ?", tenantID, membershipID, "pending").
		Count(&n).Error
	if isMissingTable(err) {
		return 0, nil
	}
	return n, err
}

func (r *iamMgmtRepository) CountLegacyAdmins(ctx context.Context, tenantID string) (int64, error) {
	var n int64
	err := r.conn(ctx).Model(&model.MemberRoleAssignment{}).
		Where("member_role_assignments.tenant_id = ? AND member_role_assignments.status = ?", tenantID, "active").
		Joins("JOIN roles ON roles.id = member_role_assignments.role_id AND roles.tenant_id = member_role_assignments.tenant_id AND roles.code = ?", "legacy_admin").
		Joins("JOIN tenant_memberships ON tenant_memberships.id = member_role_assignments.membership_id AND tenant_memberships.tenant_id = member_role_assignments.tenant_id AND tenant_memberships.status = ?", "active").
		Count(&n).Error
	return n, err
}

func (r *iamMgmtRepository) HasBusinessReference(ctx context.Context, table, column, tenantID, membershipID string) bool {
	var n int64
	err := r.conn(ctx).Table(table).
		Where(column+" = ? AND tenant_id = ?", membershipID, tenantID).
		Limit(1).Count(&n).Error
	return err == nil && n > 0
}

func (r *iamMgmtRepository) CountPrimaryOccupants(ctx context.Context, tenantID, orgUnitID string) (int64, error) {
	var n int64
	err := r.conn(ctx).Model(&model.TenantMembership{}).
		Where("tenant_id = ? AND primary_org_unit_id = ? AND status IN ?", tenantID, orgUnitID, []string{"active", "invited"}).
		Count(&n).Error
	return n, err
}

func (r *iamMgmtRepository) HasActiveChildOrg(ctx context.Context, tenantID, orgUnitID string) (bool, error) {
	var n int64
	err := r.conn(ctx).Model(&model.OrganizationUnit{}).
		Where("tenant_id = ? AND parent_id = ? AND status = ?", tenantID, orgUnitID, "active").
		Count(&n).Error
	return n > 0, err
}

// ---- 写入 ----

func (r *iamMgmtRepository) CreateUser(ctx context.Context, u *model.User) error {
	return r.conn(ctx).Create(u).Error
}

// UpdateUserAuth 按 team_id 限定更新 users 行（对齐 Node 的 WHERE id AND team_id），
// 返回受影响行数：0 行表示「账号不属于当前公司」。
func (r *iamMgmtRepository) UpdateUserAuth(ctx context.Context, userID, teamID string, cols map[string]any) (int64, error) {
	res := r.conn(ctx).Model(&model.User{}).
		Where("id = ? AND team_id = ?", userID, teamID).
		Updates(cols)
	return res.RowsAffected, res.Error
}

func (r *iamMgmtRepository) DeleteUser(ctx context.Context, userID, teamID string) (int64, error) {
	res := r.conn(ctx).
		Where("id = ? AND team_id = ?", userID, teamID).
		Delete(&model.User{})
	return res.RowsAffected, res.Error
}

func (r *iamMgmtRepository) FindUserByEmail(ctx context.Context, email string) (*model.User, error) {
	var u model.User
	err := r.conn(ctx).Where("email = ?", email).Take(&u).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &u, nil
}

func (r *iamMgmtRepository) FindUserByID(ctx context.Context, userID string) (*model.User, error) {
	var u model.User
	err := r.conn(ctx).Where("id = ?", userID).Take(&u).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &u, nil
}

func (r *iamMgmtRepository) CreateMembership(ctx context.Context, m *model.TenantMembership) error {
	return r.conn(ctx).Create(m).Error
}

func (r *iamMgmtRepository) UpdateMembership(ctx context.Context, membershipID, tenantID string, cols map[string]any) (int64, error) {
	res := r.conn(ctx).Model(&model.TenantMembership{}).
		Where("id = ? AND tenant_id = ?", membershipID, tenantID).
		Updates(cols)
	return res.RowsAffected, res.Error
}

func (r *iamMgmtRepository) DeleteMembershipsByUser(ctx context.Context, tenantID, userID string) (int64, error) {
	res := r.conn(ctx).
		Where("tenant_id = ? AND user_id = ?", tenantID, userID).
		Delete(&model.TenantMembership{})
	return res.RowsAffected, res.Error
}

func (r *iamMgmtRepository) CountOtherMemberships(ctx context.Context, tenantID, userID string) (int64, error) {
	var n int64
	err := r.conn(ctx).Model(&model.TenantMembership{}).
		Where("user_id = ? AND tenant_id <> ?", userID, tenantID).
		Count(&n).Error
	return n, err
}

func (r *iamMgmtRepository) CreateRoleAssignment(ctx context.Context, a *model.MemberRoleAssignment) error {
	return r.conn(ctx).Create(a).Error
}

func (r *iamMgmtRepository) UpsertOrgRelation(ctx context.Context, rel *model.OrganizationMembership) error {
	return r.conn(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "tenant_id"}, {Name: "membership_id"},
			{Name: "org_unit_id"}, {Name: "relation_type"}},
		DoUpdates: clause.Assignments(map[string]any{
			"valid_from":  rel.ValidFrom,
			"valid_until": nil,
		}),
	}).Create(rel).Error
}

func (r *iamMgmtRepository) CloseOrgRelations(ctx context.Context, tenantID, membershipID string, now time.Time) (int64, error) {
	res := r.conn(ctx).Model(&model.OrganizationMembership{}).
		Where("tenant_id = ? AND membership_id = ? AND valid_until IS NULL", tenantID, membershipID).
		Update("valid_until", now)
	return res.RowsAffected, res.Error
}

func (r *iamMgmtRepository) ClosePrimaryRelation(ctx context.Context, tenantID, membershipID string, now time.Time) (int64, error) {
	res := r.conn(ctx).Model(&model.OrganizationMembership{}).
		Where("tenant_id = ? AND membership_id = ? AND relation_type = ? AND valid_until IS NULL", tenantID, membershipID, "primary").
		Update("valid_until", now)
	return res.RowsAffected, res.Error
}

func (r *iamMgmtRepository) CreateOrgUnit(ctx context.Context, u *model.OrganizationUnit) error {
	return r.conn(ctx).Create(u).Error
}

func (r *iamMgmtRepository) UpdateOrgUnit(ctx context.Context, orgUnitID, tenantID string, cols map[string]any) (int64, error) {
	res := r.conn(ctx).Model(&model.OrganizationUnit{}).
		Where("id = ? AND tenant_id = ?", orgUnitID, tenantID).
		Updates(cols)
	return res.RowsAffected, res.Error
}

// MoveOrgSubtree 重写子孙节点的 path 前缀并平移 depth。
//
// Node 用 CONCAT + SUBSTRING，sqlite 等价写法是 substr(path, len(oldPrefix)+1)。
// 返回受影响行数（不含被移动节点自身——它由 UpdateOrgUnit 单独改）。
func (r *iamMgmtRepository) MoveOrgSubtree(ctx context.Context, tenantID, oldPrefix, newPrefix string, delta int) (int64, error) {
	res := r.conn(ctx).Exec(
		"UPDATE organization_units SET path = ? || substr(path, ?), depth = depth + ?, updated_at = ? WHERE tenant_id = ? AND path LIKE ?",
		newPrefix, len(oldPrefix)+1, delta, time.Now().UTC(), tenantID, oldPrefix+"%")
	return res.RowsAffected, res.Error
}

// CountOrgSubtreeDepth 统计子孙（含自身）的最大 depth，供「移动后层级超 8」检查。
func (r *iamMgmtRepository) CountOrgSubtreeDepth(ctx context.Context, tenantID, oldPrefix string) (int, error) {
	var maxDepth *int
	err := r.conn(ctx).Model(&model.OrganizationUnit{}).
		Select("MAX(depth)").
		Where("tenant_id = ? AND path LIKE ?", tenantID, oldPrefix+"%").
		Scan(&maxDepth).Error
	if err != nil || maxDepth == nil {
		return 0, err
	}
	return *maxDepth, nil
}

func (r *iamMgmtRepository) CreateAuditEvent(ctx context.Context, e *model.AuthorizationAuditEvent) error {
	return r.conn(ctx).Create(e).Error
}

func (r *iamMgmtRepository) BumpTenantRevision(ctx context.Context, tenantID string, now time.Time) (int, error) {
	res := r.conn(ctx).Model(&model.Tenant{}).
		Where("id = ?", tenantID).
		Updates(map[string]any{
			"authz_revision": gorm.Expr("authz_revision + 1"),
			"updated_at":     now,
		})
	if err := res.Error; err != nil {
		return 0, err
	}
	var rev int
	if err := r.conn(ctx).Model(&model.Tenant{}).
		Select("authz_revision").
		Where("id = ?", tenantID).
		Scan(&rev).Error; err != nil {
		return 0, err
	}
	return rev, nil
}

func (r *iamMgmtRepository) BumpMemberRevision(ctx context.Context, tenantID, membershipID string, delta int, now time.Time) (int, error) {
	// 先 upsert '' 租户级行（Node 的 upsertRevision('')），再更新成员行。
	err := r.conn(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "tenant_id"}, {Name: "membership_id"}},
		DoNothing: true,
	}).Create(&model.AuthorizationRevision{
		TenantID:     tenantID,
		MembershipID: "",
		Revision:     1,
		UpdatedAt:    now,
	}).Error
	if err != nil {
		return 0, err
	}
	if membershipID != "" {
		err = r.conn(ctx).Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "tenant_id"}, {Name: "membership_id"}},
			DoNothing: true,
		}).Create(&model.AuthorizationRevision{
			TenantID:     tenantID,
			MembershipID: membershipID,
			Revision:     1,
			UpdatedAt:    now,
		}).Error
		if err != nil {
			return 0, err
		}
	}
	err = r.conn(ctx).Exec(
		"UPDATE authorization_revisions SET revision = revision + ?, updated_at = ? WHERE tenant_id = ? AND membership_id IN ('', ?)",
		delta, now, tenantID, membershipID).Error
	if err != nil {
		return 0, err
	}
	var rev int
	err = r.conn(ctx).Model(&model.AuthorizationRevision{}).
		Select("revision").
		Where("tenant_id = ? AND membership_id = ?", tenantID, membershipID).
		Scan(&rev).Error
	return rev, err
}

func (r *iamMgmtRepository) DeleteMemberAuthData(ctx context.Context, tenantID, membershipID string) error {
	if err := r.conn(ctx).
		Where("tenant_id = ? AND membership_id = ?", tenantID, membershipID).
		Delete(&model.MemberRoleAssignment{}).Error; err != nil {
		return err
	}
	if err := r.conn(ctx).
		Where("tenant_id = ? AND membership_id = ?", tenantID, membershipID).
		Delete(&model.OrganizationMembership{}).Error; err != nil {
		return err
	}
	return r.conn(ctx).
		Where("tenant_id = ? AND membership_id = ?", tenantID, membershipID).
		Delete(&model.AuthorizationRevision{}).Error
}

func (r *iamMgmtRepository) DeleteMemberGrants(ctx context.Context, membershipID string) error {
	err := r.conn(ctx).Exec(
		"DELETE FROM member_permission_grants WHERE membership_id = ?", membershipID).Error
	if err != nil && !isMissingTable(err) {
		return err
	}
	return nil
}

// ---- 角色与权限（TODO C2） ----

func (r *iamMgmtRepository) ListActivePermissions(ctx context.Context) ([]model.Permission, error) {
	var list []model.Permission
	err := r.conn(ctx).
		Where("status = ?", "active").
		Order("module_name, code").
		Find(&list).Error
	return list, err
}

func (r *iamMgmtRepository) ListRoleBindings(ctx context.Context, tenantID string) ([]model.RolePermissionBinding, error) {
	var list []model.RolePermissionBinding
	err := r.conn(ctx).
		Where("tenant_id = ?", tenantID).
		Find(&list).Error
	return list, err
}

func (r *iamMgmtRepository) ListActiveAssignments(ctx context.Context, tenantID string) ([]model.MemberRoleAssignment, error) {
	var list []model.MemberRoleAssignment
	err := r.conn(ctx).
		Where("tenant_id = ? AND status = ?", tenantID, "active").
		Find(&list).Error
	return list, err
}

// ListActiveAssignmentsForMembership 取单个成员的 active 角色分配。
func (r *iamMgmtRepository) ListActiveAssignmentsForMembership(ctx context.Context, tenantID, membershipID string) ([]model.MemberRoleAssignment, error) {
	var list []model.MemberRoleAssignment
	err := r.conn(ctx).
		Where("tenant_id = ? AND membership_id = ? AND status = ?", tenantID, membershipID, "active").
		Order("granted_at").
		Find(&list).Error
	return list, err
}

func (r *iamMgmtRepository) CreateRole(ctx context.Context, role *model.Role) error {
	return r.conn(ctx).Create(role).Error
}

func (r *iamMgmtRepository) UpdateRole(ctx context.Context, roleID, tenantID string, cols map[string]any) (int64, error) {
	res := r.conn(ctx).Model(&model.Role{}).
		Where("id = ? AND tenant_id = ?", roleID, tenantID).
		Updates(cols)
	return res.RowsAffected, res.Error
}

func (r *iamMgmtRepository) FindRoleAnyStatus(ctx context.Context, tenantID, roleID string) (*model.Role, error) {
	var role model.Role
	err := r.conn(ctx).
		Where("tenant_id = ? AND id = ?", tenantID, roleID).
		Take(&role).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &role, nil
}

// CopyRoleBindings 复制源角色的绑定到目标角色：绑定 id 用「rpb_ + sha256(目标角色
// id + 权限码 + scope) 前 40 hex」，与 Node 的生成口径一致（sqlite 没有 sha256
// 内置函数，复制在 Go 侧逐行计算）。
func (r *iamMgmtRepository) CopyRoleBindings(ctx context.Context, tenantID, sourceRoleID, targetRoleID, createdBy string, now time.Time) (int64, error) {
	var source []model.RolePermissionBinding
	if err := r.conn(ctx).
		Where("tenant_id = ? AND role_id = ?", tenantID, sourceRoleID).
		Find(&source).Error; err != nil {
		return 0, err
	}
	if len(source) == 0 {
		return 0, nil
	}
	rows := make([]model.RolePermissionBinding, 0, len(source))
	for _, b := range source {
		sum := sha256.Sum256([]byte(targetRoleID + b.PermissionCode + b.ScopeMode))
		rows = append(rows, model.RolePermissionBinding{
			ID:              "rpb_" + hex.EncodeToString(sum[:])[:40],
			TenantID:        tenantID,
			RoleID:          targetRoleID,
			PermissionCode:  b.PermissionCode,
			ScopeMode:       b.ScopeMode,
			ScopeConfigJSON: b.ScopeConfigJSON,
			CreatedBy:       createdBy,
			CreatedAt:       now,
		})
	}
	if err := r.conn(ctx).Create(&rows).Error; err != nil {
		return 0, err
	}
	return int64(len(rows)), nil
}

// ReplaceRoleBindings 全删角色绑定后按 entries 重插（Node 的 delete + 逐条 insert）。
func (r *iamMgmtRepository) ReplaceRoleBindings(ctx context.Context, tenantID, roleID, createdBy string, now time.Time, entries []model.RolePermissionBinding) error {
	if err := r.conn(ctx).
		Where("tenant_id = ? AND role_id = ?", tenantID, roleID).
		Delete(&model.RolePermissionBinding{}).Error; err != nil {
		return err
	}
	if len(entries) == 0 {
		return nil
	}
	return r.conn(ctx).Create(&entries).Error
}

func (r *iamMgmtRepository) ListActiveRoleAssignmentsForRole(ctx context.Context, tenantID, roleID string) ([]model.MemberRoleAssignment, error) {
	var list []model.MemberRoleAssignment
	err := r.conn(ctx).
		Where("tenant_id = ? AND role_id = ? AND status = ?", tenantID, roleID, "active").
		Find(&list).Error
	return list, err
}

func (r *iamMgmtRepository) RevokeActiveAssignments(ctx context.Context, tenantID, membershipID, revokedBy string, now time.Time) (int64, error) {
	res := r.conn(ctx).Model(&model.MemberRoleAssignment{}).
		Where("tenant_id = ? AND membership_id = ? AND status = ?", tenantID, membershipID, "active").
		Updates(map[string]any{
			"status":     "revoked",
			"revoked_by": revokedBy,
			"revoked_at": now,
		})
	return res.RowsAffected, res.Error
}

// UpsertRoleAssignment 按 uk(tenant_id, membership_id, role_id) 重置为 active。
// 该唯一索引需要 MemberRoleAssignment 的 gorm tag 提供三列 uniqueIndex。
func (r *iamMgmtRepository) UpsertRoleAssignment(ctx context.Context, a *model.MemberRoleAssignment) error {
	return r.conn(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "tenant_id"}, {Name: "membership_id"}, {Name: "role_id"}},
		DoUpdates: clause.Assignments(map[string]any{
			"status":     "active",
			"reason":     a.Reason,
			"granted_by": a.GrantedBy,
			"granted_at": a.GrantedAt,
			"revoked_by": nil,
			"revoked_at": nil,
		}),
	}).Create(a).Error
}

func (r *iamMgmtRepository) CountActiveAssignmentsByRole(ctx context.Context, tenantID, roleID string) (int64, error) {
	var n int64
	err := r.conn(ctx).Model(&model.MemberRoleAssignment{}).
		Where("tenant_id = ? AND role_id = ? AND status = ?", tenantID, roleID, "active").
		Count(&n).Error
	return n, err
}

// ---- 临时授权与审计（TODO C3） ----

func (r *iamMgmtRepository) CreateGrant(ctx context.Context, g *model.MemberPermissionGrant) error {
	return r.conn(ctx).Create(g).Error
}

func (r *iamMgmtRepository) FindGrant(ctx context.Context, tenantID, grantID string) (*model.MemberPermissionGrant, error) {
	var g model.MemberPermissionGrant
	err := r.conn(ctx).
		Where("tenant_id = ? AND id = ?", tenantID, grantID).
		Take(&g).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &g, nil
}

func (r *iamMgmtRepository) RevokeGrant(ctx context.Context, tenantID, grantID, revokedBy string, now time.Time) (int64, error) {
	res := r.conn(ctx).Model(&model.MemberPermissionGrant{}).
		Where("tenant_id = ? AND id = ? AND status = ?", tenantID, grantID, "active").
		Updates(map[string]any{
			"status":     "revoked",
			"revoked_by": revokedBy,
			"revoked_at": now,
		})
	return res.RowsAffected, res.Error
}

func (r *iamMgmtRepository) ListGrantsForMembership(ctx context.Context, tenantID, membershipID string) ([]model.MemberPermissionGrant, error) {
	var list []model.MemberPermissionGrant
	err := r.conn(ctx).
		Where("tenant_id = ? AND membership_id = ?", tenantID, membershipID).
		Order("created_at DESC").
		Find(&list).Error
	return list, err
}

func (r *iamMgmtRepository) ListAuditEvents(ctx context.Context, tenantID, targetType string, limit int) ([]model.AuthorizationAuditEvent, error) {
	q := r.conn(ctx).
		Where("tenant_id = ?", tenantID).
		Order("created_at DESC, id DESC").
		Limit(limit)
	if targetType != "" {
		q = q.Where("target_type = ?", targetType)
	}
	var list []model.AuthorizationAuditEvent
	err := q.Find(&list).Error
	return list, err
}

// ListActiveGrantsForMembership 取成员 status=active 且 valid_until > now 的临时授权。
func (r *iamMgmtRepository) ListActiveGrantsForMembership(ctx context.Context, tenantID, membershipID string, now time.Time) ([]model.MemberPermissionGrant, error) {
	var list []model.MemberPermissionGrant
	err := r.conn(ctx).
		Where("tenant_id = ? AND membership_id = ? AND status = ? AND valid_until > ?",
			tenantID, membershipID, "active", now).
		Find(&list).Error
	return list, err
}
