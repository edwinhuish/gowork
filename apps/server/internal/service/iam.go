package service

import (
	"context"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/repository"
)

// IamService 产出能力快照（GET /api/iam/capabilities 与登录 / 校验时给 user 填权限字段）。
type IamService interface {
	Snapshot(ctx context.Context, userID, legacyRole string) (*dto.IamCapabilitySnapshot, error)
}

type iamService struct {
	iam repository.IamRepository
}

// NewIamService 构造 IAM 服务。
func NewIamService(iam repository.IamRepository) IamService {
	return &iamService{iam: iam}
}

// Snapshot 组装能力快照，优先数据库角色绑定，缺数据时回退到 legacy 角色规则。
//
// 分支顺序与 GoodJob getIamCapabilitySnapshot 一致：
//  1. 用户在 platform_operators 且有角色 → source=platform，权限取平台权限集；
//  2. 用户在 tenant_memberships 且有角色绑定 → source=iam；
//  3. 否则 → source=legacy_compatibility，按 users.role 推导。
//
// 任一查询出错都返回 error，由调用方决定降级策略（Verify 降级留空，capabilities 端点回 503）。
func (s *iamService) Snapshot(ctx context.Context, userID, legacyRole string) (*dto.IamCapabilitySnapshot, error) {
	now := time.Now().UTC()

	// 1. 平台运营身份。
	platform, err := s.iam.FindPlatformIdentity(ctx, userID)
	if err != nil {
		return nil, err
	}
	if platform != nil && len(platform.RoleNames) > 0 {
		return &dto.IamCapabilitySnapshot{
			SchemaVersion: 1,
			TenantID:      "",
			MembershipID:  platform.OperatorID,
			Revision:      1,
			Source:        dto.IamSourcePlatform,
			Permissions:   platform.Permissions,
			RoleNames:     platform.RoleNames,
			GeneratedAt:   now.Format(time.RFC3339),
		}, nil
	}

	// 2. 租户成员身份。
	member, err := s.iam.FindTenantMembership(ctx, userID)
	if err != nil {
		return nil, err
	}
	if member != nil && len(member.RoleNames) > 0 {
		perms := member.Permissions
		if perms == nil {
			perms = map[string][]string{}
		}
		return &dto.IamCapabilitySnapshot{
			SchemaVersion: 1,
			TenantID:      member.TenantID,
			MembershipID:  member.MembershipID,
			Revision:      member.Revision,
			Source:        dto.IamSourceIam,
			Permissions:   perms,
			RoleNames:     member.RoleNames,
			GeneratedAt:   now.Format(time.RFC3339),
		}, nil
	}

	// 3. legacy 兼容：按 users.role 推导。
	return &dto.IamCapabilitySnapshot{
		SchemaVersion: 1,
		Source:        dto.IamSourceLegacyCompatibility,
		Permissions:   buildLegacyPermissions(legacyRole),
		RoleNames:     []string{legacyRole},
		GeneratedAt:   now.Format(time.RFC3339),
	}, nil
}
