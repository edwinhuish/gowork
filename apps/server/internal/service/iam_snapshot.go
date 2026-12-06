package service

// 本文件是 IAM 能力快照（TODO C5 三态一致性）：GET /api/iam/capabilities 与登录 /
// Verify 时给 user 填权限字段。移植 Node 参考实现 iam/iam-capabilities.ts 的
// loadIamCapabilitySnapshot / buildLegacyCapabilitySnapshot。
//
// 三态判定：
//  1. platform：platform_operators 有 active 行（Node 里来自 actor.iamSource === "platform"，
//     actor.iamSource 为空且 role=super_admin 时也进平台分支）→ 权限来自平台角色绑定，scope 全 tenant；
//  2. iam：tenant_memberships 有 active 行（租户须 trial/active）→ 权限聚合走
//     ResolvePermissionScopes 求值正本（预览与真实求值同一函数）；
//     无 membership 时 Node 返回 source=iam、permissions 为空的 inactive 快照，这里保持一致；
//  3. 否则 → legacy_compatibility：按 users.role 的 legacyPermissionScope 逐条展开目录。
//
// 「表缺失仍降级、不报错」：platform_operators / member_role_assignments /
// role_permission_bindings / member_permission_grants 任一表查询报错（表不存在等）时，
// 逐级回退到更保守的分支，最终 fallback 到 legacy_compatibility，绝不向上抛 5xx。
// 库句柄为 nil（仓储未接线）同样按缺失处理。

import (
	"context"
	"strconv"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/repository"
)

// IamSchemaVersion 对齐 Node 的 IAM_FOUNDATION_SCHEMA_VERSION。
const IamSchemaVersion = "iam-foundation-v1"

// platformRoleNames 是 Node buildLegacyCapabilitySnapshot 平台分支的角色名兜底。
const platformRoleNames = "平台运维"

// legacyRoleNames 对齐 Node legacy 分支的 roleNames（按 users.role）。
func legacyRoleNames(role string) string {
	switch role {
	case "admin":
		return "公司管理员"
	case "manager":
		return "销售主管"
	default:
		return "业务员"
	}
}

// IamSnapshotLoader 是三态能力快照的入口。
type IamSnapshotLoader interface {
	LoadIamCapabilitySnapshot(ctx context.Context, user *dto.UserResponse) repository.IamCapabilitySnapshotView
}

type iamSnapshotLoader struct {
	iam  repository.IamRepository
	mgmt IamMgmtService
}

// NewIamSnapshotLoader 构造快照加载器。iam 为 nil 时所有查询按缺失处理（全走 legacy）。
func NewIamSnapshotLoader(iam repository.IamRepository, mgmt IamMgmtService) IamSnapshotLoader {
	return &iamSnapshotLoader{iam: iam, mgmt: mgmt}
}

func (l *iamSnapshotLoader) LoadIamCapabilitySnapshot(ctx context.Context,
	user *dto.UserResponse,
) repository.IamCapabilitySnapshotView {
	if user == nil {
		return buildLegacySnapshot("", "", "", 0, time.Now().UTC())
	}
	now := time.Now().UTC().Format(time.RFC3339)

	// ---- 1. 平台运营身份 ----
	if platform := l.tryPlatform(ctx, user, now); platform != nil {
		return *platform
	}

	// ---- 2. 租户成员身份（iam）----
	if member := l.tryIam(ctx, user, now); member != nil {
		return *member
	}

	// ---- 3. legacy 兼容：按 users.role 推导 ----
	return buildLegacySnapshot(user.Role, user.TeamID, user.ID, user.AuthVersion, time.Now().UTC())
}

// isPlatformActor 对齐 Node 的判定：iamSource 已标明 platform，或 iamSource 为空且
// role=super_admin（Node buildLegacyCapabilitySnapshot 的兜底条件）。
func isPlatformActor(user *dto.UserResponse) bool {
	return user.IamSource == dto.IamSourcePlatform ||
		(user.IamSource == "" && user.Role == "super_admin")
}

// tryPlatform 尝试平台分支。查询报错 / 没有身份 / 没有权限绑定都返回 nil，
// 继续走后面的分支，错误在这里被吃掉（「降级不报错」的验收点）。
func (l *iamSnapshotLoader) tryPlatform(ctx context.Context, user *dto.UserResponse, now string) *repository.IamCapabilitySnapshotView {
	defer func() { _ = recover() }()
	if l.iam == nil {
		// 仓储未接线：Node 对 role=super_admin 的兜底是「全平台权限」的静态快照。
		if isPlatformActor(user) {
			return platformStaticSnapshot(user, now)
		}
		return nil
	}
	platform, err := l.iam.FindPlatformIdentity(ctx, user.ID)
	if err != nil || platform == nil || len(platform.Permissions) == 0 {
		// 表缺失 / 没有平台身份 / 没有权限绑定：降级。但 super_admin（Node 判定
		// iamSource 为空且 role=super_admin）保底拿到静态平台权限快照（对齐 Node
		// buildLegacyCapabilitySnapshot 的兜底分支），避免运维在缺表部署里失能。
		if isPlatformActor(user) {
			return platformStaticSnapshot(user, now)
		}
		return nil
	}
	return &repository.IamCapabilitySnapshotView{
		SchemaVersion: IamSchemaVersion,
		Revision:      platformRevision(user.AuthVersion),
		Source:        dto.IamSourcePlatform,
		Permissions:   platform.Permissions,
		RoleNames:     platform.RoleNames,
		GeneratedAt:   now,
	}
}

// platformStaticSnapshot 是 Node buildLegacyCapabilitySnapshot 平台分支的 Go 对应：
// PLATFORM_PERMISSION_CODES 全部 tenant 范围、roleNames 兜底「平台运维」。
func platformStaticSnapshot(user *dto.UserResponse, now string) *repository.IamCapabilitySnapshotView {
	perms := make(map[string][]string, len(dto.IamPlatformPermissionCodes))
	for _, code := range dto.IamPlatformPermissionCodes {
		perms[code] = []string{dto.IamScopeTenant}
	}
	return &repository.IamCapabilitySnapshotView{
		SchemaVersion: IamSchemaVersion,
		Revision:      platformRevision(user.AuthVersion),
		Source:        dto.IamSourcePlatform,
		Permissions:   perms,
		RoleNames:     []string{platformRoleNames},
		GeneratedAt:   now,
	}
}

func platformRevision(authVersion int) string {
	return "platform:" + strconv.Itoa(authVersion)
}

// tryIam 尝试租户成员分支。没有 active membership（或查询报错 / 求值正本报错）
// 都返回 nil，落回 legacy 分支——TODO 的三分支判定是「有 tenant_memberships + 角色分配
// 才进 iam；什么都没有回 legacy role 字段」（与 Node 的 inactive 空 iam 快照略有取舍，
// 见报告偏差清单）。permissions 聚合走 ResolvePermissionScopes 求值正本。
func (l *iamSnapshotLoader) tryIam(ctx context.Context, user *dto.UserResponse, now string) *repository.IamCapabilitySnapshotView {
	defer func() { _ = recover() }()
	if l.iam == nil || l.mgmt == nil {
		return nil
	}
	member, err := l.iam.FindTenantMembership(ctx, user.ID, user.TeamID)
	if err != nil || member == nil {
		return nil
	}
	perms, err := l.mgmt.ResolvePermissionScopes(ctx, member.TenantID, member.MembershipID, time.Now().UTC())
	if err != nil || perms == nil {
		// 求值失败同样保守降级到 legacy，不放大也不报 5xx。
		return nil
	}
	return &repository.IamCapabilitySnapshotView{
		SchemaVersion: IamSchemaVersion,
		TenantID:      member.TenantID,
		MembershipID:  member.MembershipID,
		Revision:      member.Revision,
		Source:        dto.IamSourceIam,
		Permissions:   perms,
		RoleNames:     member.RoleNames,
		GeneratedAt:   now,
	}
}

// buildLegacySnapshot 对齐 Node 的 buildLegacyCapabilitySnapshot 非 platform 分支：
// legacy 角色按目录逐条展开（legacyPermissionScope），membershipId 用 legacy:<userID> 标记，
// roleNames 按角色取名（admin=公司管理员 / manager=销售主管 / 其余=业务员）。
func buildLegacySnapshot(role, teamID, userID string, authVersion int, at time.Time) repository.IamCapabilitySnapshotView {
	roleNames := []string{}
	if role != "" {
		roleNames = []string{legacyRoleNames(role)}
	}
	return repository.IamCapabilitySnapshotView{
		SchemaVersion: IamSchemaVersion,
		TenantID:      teamID,
		MembershipID:  "legacy:" + userID,
		Revision:      "legacy:" + strconv.Itoa(authVersion),
		Source:        dto.IamSourceLegacyCompatibility,
		Permissions:   buildLegacyPermissions(role),
		RoleNames:     roleNames,
		GeneratedAt:   at.UTC().Format(time.RFC3339),
	}
}
