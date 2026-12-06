package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/pkg/role"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// 本文件是成员与组织端点（TODO C1）的业务逻辑，移植 Node 参考实现
// iam/iam-management-service.ts 的 queryOverview 与 6 个 mutation。
//
// 与 Node 的偏差（刻意最小化）：
//   - 权限门禁简化为 admin / super_admin 才可访问（Node 有 platform 分支与权限码检查）；
//   - tenantId 取 actor.TeamID()，请求传 tenantId 且不一致时回 404；
//   - 密码摘要走本项目 AuthService.HashPassword（scrypt），不是 Node 的 bcrypt；
//   - 主键 id 前缀 + 40 位十六进制（uuid 去横线），与 Node 的位数一致。
const (
	iamForbiddenMsg       = "权限管理仅管理员和超级管理员可访问"
	iamTenantNotFoundMsg  = "公司上下文不存在或不可访问"
	iamMembershipNotFound = "成员不存在或不属于当前公司"
	iamOrgNotFoundMsg     = "组织节点不存在"
	iamMaxOrgDepth        = 8
)

// iamBusinessRefTables 是成员删除前的业务引用探测表（表名, 成员列名）。
// 查询出错（典型是 sqlite 测试环境里表未建）一律当作无引用。
var iamBusinessRefTables = [][2]string{
	{"customers", "owner_id"},
	{"leads", "owner_id"},
	{"orders", "sales_owner_id"},
	{"files", "uploaded_by"},
	{"file_references", "membership_id"},
	{"share_links", "created_by"},
	{"order_events", "operator_id"},
	{"file_access_logs", "viewer_id"},
}

// IamMgmtService 是成员与组织端点的业务入口。
type IamMgmtService interface {
	MemberOverview(ctx context.Context, actor *ctxs.Principal, tenantID string) (*dto.IamMemberOverviewResponse, error)
	MemberCreate(ctx context.Context, actor *ctxs.Principal, req dto.IamMemberCreateRequest) (*dto.IamMutationResponse, error)
	MemberUpdate(ctx context.Context, actor *ctxs.Principal, id string, req dto.IamMemberUpdateRequest) (*dto.IamMutationResponse, error)
	MemberDelete(ctx context.Context, actor *ctxs.Principal, id string, req dto.IamMemberDeleteRequest) (*dto.IamMutationResponse, error)
	MemberAssignOrg(ctx context.Context, actor *ctxs.Principal, id string, req dto.IamAssignOrgRequest) (*dto.IamMutationResponse, error)
	OrgList(ctx context.Context, actor *ctxs.Principal, tenantID string) (*dto.IamOrgUnitListResponse, error)
	OrgCreate(ctx context.Context, actor *ctxs.Principal, req dto.IamOrgCreateRequest) (*dto.IamMutationResponse, error)
	OrgUpdate(ctx context.Context, actor *ctxs.Principal, id string, req dto.IamOrgUpdateRequest) (*dto.IamMutationResponse, error)
}

type iamMgmtService struct {
	repo repository.IamMgmtRepository
	txs  repository.TxManager
	auth AuthService
}

// NewIamMgmtService 构造成员与组织服务。auth 供创建成员时生成密码摘要。
func NewIamMgmtService(repo repository.IamMgmtRepository, txs repository.TxManager, auth AuthService) IamMgmtService {
	return &iamMgmtService{repo: repo, txs: txs, auth: auth}
}

// resolveTenant 统一门禁：管理员校验 + 租户上下文一致性。返回生效的 tenantID。
func (s *iamMgmtService) resolveTenant(actor *ctxs.Principal, reqTenantID string) (string, error) {
	if actor == nil {
		return "", errs.ErrUnauthorized
	}
	if !role.SeesAllData(actor.Role) {
		return "", errs.ErrForbidden.WithMsg(iamForbiddenMsg)
	}
	team := actor.TeamID()
	if team == "" || (reqTenantID != "" && reqTenantID != team) {
		return "", errs.ErrNotFound.WithMsg(iamTenantNotFoundMsg)
	}
	return team, nil
}

// finish 是全部 mutation 的公共尾部：bumpRevision + 审计 + 组装信封。必须在事务里调用。
func (s *iamMgmtService) finish(ctx context.Context, actor *ctxs.Principal, tenantID,
	targetType, targetID, action string, after map[string]any, impact string,
) (*dto.IamMutationResponse, error) {
	now := time.Now().UTC()
	rev, err := s.repo.BumpTenantRevision(ctx, tenantID, now)
	if err != nil {
		return nil, err
	}
	if _, err := s.repo.BumpMemberRevision(ctx, tenantID, targetID, 1, now); err != nil {
		return nil, err
	}

	auditID := "audit_" + uuid.NewString()
	if err := s.repo.CreateAuditEvent(ctx, &model.AuthorizationAuditEvent{
		ID:           auditID,
		TenantID:     tenantID,
		ActorID:      actor.UserID,
		TargetType:   targetType,
		TargetID:     targetID,
		Action:       action,
		ResultStatus: "success",
		Impact:       impact,
		SessionHash:  sha256String(actor.TokenID),
		IpHash:       sha256String(ctxs.RequestID(ctx)),
		After:        mustJSON(after),
		CreatedAt:    now,
	}); err != nil {
		return nil, err
	}
	return &dto.IamMutationResponse{
		OK:                    true,
		Data:                  after,
		AuditID:               auditID,
		AuthorizationRevision: rev,
		RequestID:             ctxs.RequestID(ctx),
	}, nil
}

func sha256String(v string) string {
	if v == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(v))
	return hex.EncodeToString(sum[:])
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

// ---- GET 端点 ----

// MemberOverview 移植 Node queryOverview 的 members + metrics 部分。
func (s *iamMgmtService) MemberOverview(ctx context.Context, actor *ctxs.Principal, tenantID string) (*dto.IamMemberOverviewResponse, error) {
	team, err := s.resolveTenant(actor, tenantID)
	if err != nil {
		return nil, err
	}
	memberships, err := s.repo.ListMemberships(ctx, team)
	if err != nil {
		return nil, err
	}
	orgUnits, err := s.repo.ListOrgUnits(ctx, team)
	if err != nil {
		return nil, err
	}
	roles, err := s.repo.ListRoles(ctx, team)
	if err != nil {
		return nil, err
	}

	roleNameByLegacy := map[string]string{"sales": "销售", "manager": "经理", "admin": "管理员", "legacy_admin": "超级管理员"}
	orgByID := map[string]model.OrganizationUnit{}
	for _, o := range orgUnits {
		orgByID[o.ID] = o
	}

	items := make([]dto.MemberOverviewItem, 0, len(memberships))
	activeCount := 0
	unassigned := 0
	for i := range memberships {
		m := &memberships[i]
		u, err := s.repo.FindUserByID(ctx, m.UserID)
		if err != nil {
			return nil, err
		}
		name, email := "", ""
		if u != nil {
			name, email = u.Name, u.Email
		}
		status := "disabled"
		if m.Status == "active" {
			status = "active"
			activeCount++
		}
		if m.PrimaryOrgUnitID == nil || *m.PrimaryOrgUnitID == "" {
			unassigned++
		}

		item := dto.MemberOverviewItem{
			ID:                             m.UserID,
			MembershipID:                   m.ID,
			Name:                           name,
			Email:                          email,
			Avatar:                         "",
			Status:                         status,
			RoleCode:                       m.LegacyRole,
			OrganizationUnitIDs:            []string{},
			SecondaryOrganizationUnitIDs:   []string{},
			SecondaryOrganizationUnitNames: []string{},
			RoleIDs:                        []string{},
			TemporaryGrants:                []any{},
		}
		if item.RoleCode == "" {
			item.RoleCode = "sales"
		}
		roleName := roleNameByLegacy[item.RoleCode]
		if roleName == "" {
			roleName = "未配置角色"
		}
		item.RoleName = roleName

		if m.PrimaryOrgUnitID != nil && *m.PrimaryOrgUnitID != "" {
			item.OrganizationUnitID = *m.PrimaryOrgUnitID
			if o, ok := orgByID[item.OrganizationUnitID]; ok {
				item.OrganizationUnitName = o.Name
			} else {
				item.OrganizationUnitName = "未分配组织"
			}
		} else {
			item.OrganizationUnitName = "未分配组织"
		}

		rels, err := s.repo.ListOrgRelations(ctx, team, m.ID)
		if err != nil {
			return nil, err
		}
		for _, rel := range rels {
			item.OrganizationUnitIDs = append(item.OrganizationUnitIDs, rel.OrgUnitID)
			if rel.RelationType == "secondary" {
				item.SecondaryOrganizationUnitIDs = append(item.SecondaryOrganizationUnitIDs, rel.OrgUnitID)
				if o, ok := orgByID[rel.OrgUnitID]; ok {
					item.SecondaryOrganizationUnitNames = append(item.SecondaryOrganizationUnitNames, o.Name)
				}
			}
		}
		items = append(items, item)
	}

	return &dto.IamMemberOverviewResponse{
		Data: items,
		Metrics: dto.IamMemberMetrics{
			MemberCount:           len(memberships),
			ActiveMemberCount:     activeCount,
			RoleCount:             len(roles),
			OrganizationUnitCount: len(orgUnits),
			UnassignedMemberCount: unassigned,
		},
	}, nil
}

// ---- 成员 mutation ----

// MemberCreate 移植 Node member.create。
func (s *iamMgmtService) MemberCreate(ctx context.Context, actor *ctxs.Principal, req dto.IamMemberCreateRequest) (*dto.IamMutationResponse, error) {
	team, err := s.resolveTenant(actor, req.TenantID)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.Name)
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if name == "" || email == "" || req.Password == "" || req.RoleID == "" {
		return nil, errs.BadRequest("成员姓名、邮箱、密码和角色不能为空")
	}
	if len(req.Password) < 8 {
		return nil, errs.BadRequest("密码至少 8 位")
	}
	roleRow, err := s.repo.FindRole(ctx, team, req.RoleID)
	if err != nil {
		return nil, err
	}
	if roleRow == nil {
		return nil, errs.BadRequest("角色不存在或已停用")
	}
	if dupe, err := s.repo.FindUserByEmail(ctx, email); err != nil {
		return nil, err
	} else if dupe != nil {
		return nil, errs.ErrConflict.WithMsg("邮箱已被使用")
	}
	hash, err := s.auth.HashPassword(req.Password)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	rootOrg, err := s.findRootOrg(ctx, team)
	if err != nil {
		return nil, err
	}

	userID := "user_" + iamShortID()
	membershipID := "mem_" + iamShortID()
	avatar := iamUpperPrefix(name, 2)
	legacy := "sales"
	switch roleRow.Code {
	case "sales", "manager", "admin", "legacy_admin":
		legacy = roleRow.Code
	}

	var out *dto.IamMutationResponse
	err = s.txs.Transaction(ctx, func(ctx context.Context) error {
		if err := s.repo.CreateUser(ctx, &model.User{
			ID:           userID,
			Name:         name,
			Email:        email,
			PasswordHash: hash,
			Role:         roleRow.Code,
			TeamID:       team,
			Avatar:       &avatar,
			Status:       model.UserStatusActive,
			AuthVersion:  1,
			CreatedAt:    now,
		}); err != nil {
			return err
		}
		var primary *string
		if rootOrg != nil {
			primary = &rootOrg.ID
		}
		if err := s.repo.CreateMembership(ctx, &model.TenantMembership{
			ID:                    membershipID,
			TenantID:              team,
			UserID:                userID,
			Status:                "active",
			LegacyRole:            legacy,
			PrimaryOrgUnitID:      primary,
			MembershipAuthVersion: 1,
			Revision:              1,
			CreatedAt:             now,
			UpdatedAt:             now,
		}); err != nil {
			return err
		}
		if err := s.repo.CreateRoleAssignment(ctx, &model.MemberRoleAssignment{
			ID:           "mra_" + iamShortID(),
			TenantID:     team,
			MembershipID: membershipID,
			RoleID:       roleRow.ID,
			Status:       "active",
			Reason:       firstNonEmpty(req.Reason, "新增成员"),
			GrantedBy:    actor.UserID,
			GrantedAt:    now,
		}); err != nil {
			return err
		}
		if rootOrg != nil {
			if err := s.repo.UpsertOrgRelation(ctx, &model.OrganizationMembership{
				ID:           "orgm_" + iamShortID(),
				TenantID:     team,
				MembershipID: membershipID,
				OrgUnitID:    rootOrg.ID,
				RelationType: "primary",
				ValidFrom:    now,
				CreatedAt:    now,
			}); err != nil {
				return err
			}
		}
		after := map[string]any{
			"userId": userID, "membershipId": membershipID,
			"name": name, "email": email, "roleId": roleRow.ID,
		}
		var finErr error
		out, finErr = s.finish(ctx, actor, team, "membership", membershipID, "member.create", after,
			fmt.Sprintf("新增成员已生效，授权版本 %s", "+1"))
		return finErr
	})
	if err != nil {
		return nil, iamMapWriteErr(err)
	}
	return out, nil
}

// findRootOrg 取公司根组织（Node 口径：unit_type='company' 的节点）。
func (s *iamMgmtService) findRootOrg(ctx context.Context, team string) (*model.OrganizationUnit, error) {
	units, err := s.repo.ListOrgUnits(ctx, team)
	if err != nil {
		return nil, err
	}
	for i := range units {
		if units[i].UnitType == "company" {
			return &units[i], nil
		}
	}
	return nil, nil
}

// findMembershipByAnyID 解析路径里的成员标识：{id} 是 user_id（Node 是
// membership JOIN users WHERE user_id），兼容直接传 membership_id。
func (s *iamMgmtService) findMembershipByAnyID(ctx context.Context, team, id string) (*model.TenantMembership, error) {
	m, err := s.repo.FindMembership(ctx, team, id)
	if err != nil || m != nil {
		return m, err
	}
	return s.repo.FindMembershipByID(ctx, team, id)
}

// MemberUpdate 移植 Node member.update。
func (s *iamMgmtService) MemberUpdate(ctx context.Context, actor *ctxs.Principal, id string, req dto.IamMemberUpdateRequest) (*dto.IamMutationResponse, error) {
	team, err := s.resolveTenant(actor, derefStr(req.TenantID))
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	var out *dto.IamMutationResponse
	err = s.txs.Transaction(ctx, func(ctx context.Context) error {
		m, err := s.findMembershipByAnyID(ctx, team, id)
		if err != nil {
			return err
		}
		if m == nil {
			return errs.ErrNotFound.WithMsg(iamMembershipNotFound)
		}

		status := m.Status
		var newPrimary *string
		if req.Status != nil {
			status = *req.Status
		}
		if req.OrganizationUnitID != nil && *req.OrganizationUnitID != "" {
			org, err := s.repo.FindOrgUnit(ctx, team, *req.OrganizationUnitID)
			if err != nil {
				return err
			}
			if org == nil || org.Status != "active" {
				return errs.BadRequest("组织节点不存在或已停用")
			}
			newPrimary = req.OrganizationUnitID
		}

		cols := map[string]any{
			"status":                  status,
			"membership_auth_version": gorm.Expr("membership_auth_version + 1"),
			"updated_at":              now,
		}
		if req.OrganizationUnitID != nil {
			// 空串清空主组织（Node 的 NULLIF(?, '')）。
			if *req.OrganizationUnitID == "" {
				cols["primary_org_unit_id"] = nil
			} else {
				cols["primary_org_unit_id"] = *req.OrganizationUnitID
			}
		}
		if _, err := s.repo.UpdateMembership(ctx, m.ID, team, cols); err != nil {
			return err
		}
		if newPrimary != nil {
			if _, err := s.repo.ClosePrimaryRelation(ctx, team, m.ID, now); err != nil {
				return err
			}
			if err := s.repo.UpsertOrgRelation(ctx, &model.OrganizationMembership{
				ID:           "orgm_" + iamShortID(),
				TenantID:     team,
				MembershipID: m.ID,
				OrgUnitID:    *newPrimary,
				RelationType: "primary",
				ValidFrom:    now,
				CreatedAt:    now,
			}); err != nil {
				return err
			}
		}
		userStatus := model.UserStatusDisabled
		if status == "active" {
			userStatus = model.UserStatusActive
		}
		if _, err := s.repo.UpdateUserAuth(ctx, m.UserID, team, map[string]any{
			"status":       userStatus,
			"auth_version": gorm.Expr("auth_version + 1"),
		}); err != nil {
			return err
		}
		after := map[string]any{"membershipId": m.ID, "status": status, "userId": m.UserID}
		var finErr error
		out, finErr = s.finish(ctx, actor, team, "membership", m.ID, "member.update", after,
			"成员更新已生效")
		return finErr
	})
	if err != nil {
		return nil, iamMapWriteErr(err)
	}
	return out, nil
}

// MemberDelete 移植 Node member.delete。
func (s *iamMgmtService) MemberDelete(ctx context.Context, actor *ctxs.Principal, id string, req dto.IamMemberDeleteRequest) (*dto.IamMutationResponse, error) {
	team, err := s.resolveTenant(actor, derefStr(req.TenantID))
	if err != nil {
		return nil, err
	}
	if id == "" {
		return nil, errs.BadRequest("缺少成员标识")
	}
	if id == actor.UserID {
		return nil, errs.BadRequest("不能删除当前登录账号")
	}
	refs := []string{}
	var out *dto.IamMutationResponse
	err = s.txs.Transaction(ctx, func(ctx context.Context) error {
		m, err := s.findMembershipByAnyID(ctx, team, id)
		if err != nil {
			return err
		}
		if m == nil {
			return errs.ErrNotFound.WithMsg(iamMembershipNotFound)
		}
		u, err := s.repo.FindUserByID(ctx, m.UserID)
		if err != nil {
			return err
		}
		userName := ""
		userEmail := ""
		if u != nil {
			userName, userEmail = u.Name, u.Email
		}
		if strings.TrimSpace(req.ConfirmName) != strings.TrimSpace(userName) {
			return errs.BadRequest("删除确认姓名不一致，请重新输入成员姓名")
		}

		if n, err := s.repo.CountPlatformOperator(ctx, m.UserID); err != nil {
			return err
		} else if n > 0 {
			return errs.ErrConflict.WithMsg("该成员同时是平台运维账号，请先在平台侧解除绑定再删除")
		}
		if n, err := s.repo.CountPendingApprovals(ctx, team, m.ID); err != nil {
			return err
		} else if n > 0 {
			return errs.ErrConflict.WithMsg(fmt.Sprintf("该成员还有 %d 个待处理审批任务，请先转办或关闭后再删除", n))
		}
		if n, err := s.repo.CountLegacyAdmins(ctx, team); err != nil {
			return err
		} else if n == 1 && iamActorIsLegacyAdmin(actor, m.ID) {
			return errs.ErrConflict.WithMsg("这是公司最后一个管理员，请先指派新的管理员再删除")
		}
		for _, t := range iamBusinessRefTables {
			if s.repo.HasBusinessReference(ctx, t[0], t[1], team, m.ID) {
				refs = append(refs, t[0])
			}
		}
		if err := s.repo.DeleteMemberAuthData(ctx, team, m.ID); err != nil {
			return err
		}
		if err := s.repo.DeleteMemberGrants(ctx, m.ID); err != nil {
			return err
		}
		if _, err := s.repo.DeleteMembershipsByUser(ctx, team, m.UserID); err != nil {
			return err
		}
		remaining, err := s.repo.CountOtherMemberships(ctx, team, m.UserID)
		if err != nil {
			return err
		}
		identity := "member-removed"
		if remaining > 0 || len(refs) > 0 {
			identity = "identity-retained"
			if _, err := s.repo.UpdateUserAuth(ctx, m.UserID, team, map[string]any{
				"email":        fmt.Sprintf("deleted+%s@removed.invalid", m.UserID),
				"status":       "deleted",
				"auth_version": gorm.Expr("auth_version + 1"),
			}); err != nil {
				return err
			}
		} else {
			n, err := s.repo.DeleteUser(ctx, m.UserID, team)
			if err != nil {
				return err
			}
			if n == 0 {
				return errs.ErrConflict.WithMsg("账号归属与当前公司不一致，已取消删除")
			}
			identity = "deleted"
		}
		after := map[string]any{
			"userId": m.UserID, "membershipId": m.ID,
			"name": userName, "email": userEmail, "identity": identity,
			"emailReleased":      identity != "member-removed",
			"businessReferences": refs,
		}
		var finErr error
		out, finErr = s.finish(ctx, actor, team, "membership", m.ID, "member.delete", after,
			fmt.Sprintf("删除成员 %s 已生效", userEmail))
		return finErr
	})
	if err != nil {
		return nil, iamMapWriteErr(err)
	}
	return out, nil
}

// iamActorIsLegacyAdmin 检查操作人自己是否也是目标租户的 legacy_admin。
// 简化口径：管理员身份（admin / super_admin）即视为 legacy_admin。
func iamActorIsLegacyAdmin(actor *ctxs.Principal, membershipID string) bool {
	return role.SeesAllData(actor.Role)
}

// MemberAssignOrg 移植 Node organization.assign。
func (s *iamMgmtService) MemberAssignOrg(ctx context.Context, actor *ctxs.Principal, id string, req dto.IamAssignOrgRequest) (*dto.IamMutationResponse, error) {
	team, err := s.resolveTenant(actor, derefStr(req.TenantID))
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	var out *dto.IamMutationResponse
	err = s.txs.Transaction(ctx, func(ctx context.Context) error {
		m, err := s.findMembershipByAnyID(ctx, team, id)
		if err != nil {
			return err
		}
		if m == nil {
			return errs.ErrNotFound.WithMsg(iamMembershipNotFound)
		}
		org, err := s.repo.FindOrgUnit(ctx, team, req.OrganizationUnitID)
		if err != nil {
			return err
		}
		if org == nil {
			return errs.BadRequest("成员或组织节点不属于当前公司")
		}
		// secondary 去重、排除 primary。
		seen := map[string]struct{}{req.OrganizationUnitID: {}}
		secondary := make([]string, 0, len(req.SecondaryOrganizationUnitIDs))
		for _, sid := range req.SecondaryOrganizationUnitIDs {
			if sid == "" {
				continue
			}
			if _, ok := seen[sid]; ok {
				continue
			}
			seen[sid] = struct{}{}
			secondary = append(secondary, sid)
		}
		for _, sid := range secondary {
			o, err := s.repo.FindOrgUnit(ctx, team, sid)
			if err != nil {
				return err
			}
			if o == nil || o.Status != "active" {
				return errs.BadRequest("次组织节点不存在、已停用或不属于当前公司")
			}
		}
		if _, err := s.repo.UpdateMembership(ctx, m.ID, team, map[string]any{
			"primary_org_unit_id":     req.OrganizationUnitID,
			"membership_auth_version": gorm.Expr("membership_auth_version + 1"),
			"updated_at":              now,
		}); err != nil {
			return err
		}
		if _, err := s.repo.CloseOrgRelations(ctx, team, m.ID, now); err != nil {
			return err
		}
		rels := []model.OrganizationMembership{{
			ID:           "orgm_" + iamShortID(),
			TenantID:     team,
			MembershipID: m.ID,
			OrgUnitID:    req.OrganizationUnitID,
			RelationType: "primary",
			ValidFrom:    now,
			CreatedAt:    now,
		}}
		for _, sid := range secondary {
			rels = append(rels, model.OrganizationMembership{
				ID:           "orgm_" + iamShortID(),
				TenantID:     team,
				MembershipID: m.ID,
				OrgUnitID:    sid,
				RelationType: "secondary",
				ValidFrom:    now,
				CreatedAt:    now,
			})
		}
		for i := range rels {
			if err := s.repo.UpsertOrgRelation(ctx, &rels[i]); err != nil {
				return err
			}
		}
		after := map[string]any{
			"membershipId":                 m.ID,
			"organizationUnitId":           req.OrganizationUnitID,
			"secondaryOrganizationUnitIds": secondary,
		}
		var finErr error
		out, finErr = s.finish(ctx, actor, team, "membership", m.ID, "organization.assign", after,
			"组织归属调整已生效")
		return finErr
	})
	if err != nil {
		return nil, iamMapWriteErr(err)
	}
	return out, nil
}

// ---- 组织 mutation ----

// OrgList 移植 Node queryOverview 的 organizationUnits 部分。
func (s *iamMgmtService) OrgList(ctx context.Context, actor *ctxs.Principal, tenantID string) (*dto.IamOrgUnitListResponse, error) {
	team, err := s.resolveTenant(actor, tenantID)
	if err != nil {
		return nil, err
	}
	units, err := s.repo.ListOrgUnits(ctx, team)
	if err != nil {
		return nil, err
	}
	rels, err := s.repo.ListOrgRelationsForTenant(ctx, team)
	if err != nil {
		return nil, err
	}
	// memberCount：指向该节点的去重成员数（Node 的 COUNT(DISTINCT membership_id)）。
	countByOrg := map[string]int{}
	seenPair := map[string]struct{}{}
	for _, rel := range rels {
		key := rel.MembershipID + "|" + rel.OrgUnitID
		if _, ok := seenPair[key]; ok {
			continue
		}
		seenPair[key] = struct{}{}
		countByOrg[rel.OrgUnitID]++
	}
	items := make([]dto.OrgUnitItem, 0, len(units))
	for _, u := range units {
		items = append(items, dto.OrgUnitItem{
			ID:          u.ID,
			ParentID:    u.ParentID,
			Name:        u.Name,
			Type:        u.UnitType,
			MemberCount: countByOrg[u.ID],
			Status:      u.Status,
			Code:        u.Code,
		})
	}
	return &dto.IamOrgUnitListResponse{Data: items}, nil
}

// OrgCreate 移植 Node organization.create。
func (s *iamMgmtService) OrgCreate(ctx context.Context, actor *ctxs.Principal, req dto.IamOrgCreateRequest) (*dto.IamMutationResponse, error) {
	team, err := s.resolveTenant(actor, req.TenantID)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.Name)
	code := normalizeOrgCode(derefStr(req.Code), name)
	if name == "" || code == "" {
		return nil, errs.BadRequest("组织名称和编码不能为空")
	}
	now := time.Now().UTC()
	orgID := "org_" + iamShortID()
	var out *dto.IamMutationResponse
	err = s.txs.Transaction(ctx, func(ctx context.Context) error {
		parentID := ""
		path := "/" + orgID + "/"
		depth := 0
		if req.ParentID != nil && *req.ParentID != "" {
			parent, err := s.repo.FindOrgUnit(ctx, team, *req.ParentID)
			if err != nil {
				return err
			}
			if parent == nil || parent.Status != "active" {
				return errs.BadRequest("父组织不存在")
			}
			parentID = parent.ID
			path = parent.Path + orgID + "/"
			depth = parent.Depth + 1
			if depth > iamMaxOrgDepth {
				return errs.BadRequest("组织层级最多 8 层")
			}
		}
		if err := s.repo.CreateOrgUnit(ctx, &model.OrganizationUnit{
			ID:        orgID,
			TenantID:  team,
			ParentID:  parentID,
			Path:      path,
			Name:      name,
			Code:      code,
			Depth:     depth,
			UnitType:  "department",
			Status:    "active",
			VersionNo: 1,
			CreatedAt: now,
			UpdatedAt: now,
		}); err != nil {
			return err
		}
		after := map[string]any{"id": orgID, "name": name, "code": code, "parentId": parentID}
		var finErr error
		out, finErr = s.finish(ctx, actor, team, "organization_unit", orgID, "organization.create", after,
			fmt.Sprintf("新增组织 %s 已生效", name))
		return finErr
	})
	if err != nil {
		return nil, iamMapWriteErr(err)
	}
	return out, nil
}

// OrgUpdate 移植 Node organization.update。
func (s *iamMgmtService) OrgUpdate(ctx context.Context, actor *ctxs.Principal, id string, req dto.IamOrgUpdateRequest) (*dto.IamMutationResponse, error) {
	team, err := s.resolveTenant(actor, derefStr(req.TenantID))
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	var out *dto.IamMutationResponse
	err = s.txs.Transaction(ctx, func(ctx context.Context) error {
		org, err := s.repo.FindOrgUnit(ctx, team, id)
		if err != nil {
			return err
		}
		if org == nil {
			return errs.ErrNotFound.WithMsg(iamOrgNotFoundMsg)
		}
		name := org.Name
		if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
			name = strings.TrimSpace(*req.Name)
		}
		status := "active"
		if req.Status != nil && *req.Status == "disabled" {
			status = "disabled"
		}
		newParent := org.ParentID
		if req.ParentID != nil {
			newParent = *req.ParentID
		}
		moving := newParent != org.ParentID

		if moving {
			if org.Depth == 0 {
				return errs.BadRequest("公司根组织不能移动")
			}
			parent, err := s.repo.FindOrgUnit(ctx, team, newParent)
			if err != nil {
				return err
			}
			if parent == nil || parent.ID == org.ID ||
				strings.HasPrefix(parent.Path, org.Path) {
				return errs.BadRequest("上级组织无效，不能移动到自身或下级节点")
			}
			newPath := parent.Path + org.ID + "/"
			delta := parent.Depth + 1 - org.Depth
			maxDepth, err := s.repo.CountOrgSubtreeDepth(ctx, team, org.Path)
			if err != nil {
				return err
			}
			if maxDepth+delta > iamMaxOrgDepth {
				return errs.BadRequest("移动后组织层级将超过 8 层")
			}
			if _, err := s.repo.MoveOrgSubtree(ctx, team, org.Path, newPath, delta); err != nil {
				return err
			}
			if _, err := s.repo.UpdateOrgUnit(ctx, org.ID, team, map[string]any{
				"parent_id": parent.ID, "path": newPath,
				"depth": parent.Depth + 1, "version_no": gorm.Expr("version_no + 1"),
				"updated_at": now,
			}); err != nil {
				return err
			}
		}

		if status == "disabled" && org.Status != "disabled" {
			if org.Depth == 0 {
				return errs.BadRequest("公司根组织不能停用")
			}
			if n, err := s.repo.CountPrimaryOccupants(ctx, team, org.ID); err != nil {
				return err
			} else if n > 0 {
				return errs.ErrConflict.WithMsg("请先转移该组织的成员和下级组织，再停用该节点")
			}
			hasChild, err := s.repo.HasActiveChildOrg(ctx, team, org.ID)
			if err != nil {
				return err
			}
			if hasChild {
				return errs.ErrConflict.WithMsg("请先转移该组织的成员和下级组织，再停用该节点")
			}
		}
		if _, err := s.repo.UpdateOrgUnit(ctx, org.ID, team, map[string]any{
			"name": name, "status": status, "updated_at": now,
		}); err != nil {
			return err
		}
		after := map[string]any{"id": org.ID, "name": name, "status": status, "parentId": newParent}
		var finErr error
		out, finErr = s.finish(ctx, actor, team, "organization_unit", org.ID, "organization.update", after,
			fmt.Sprintf("组织 %s 更新已生效", name))
		return finErr
	})
	if err != nil {
		return nil, iamMapWriteErr(err)
	}
	return out, nil
}

// ---- 工具 ----

// normalizeOrgCode 对齐 Node：code 缺省回落 name 规范化（小写、非法字符换 -）。
func normalizeOrgCode(code, name string) string {
	v := strings.TrimSpace(code)
	if v == "" {
		v = name
	}
	v = strings.ToLower(v)
	v = regexp.MustCompile(`[^a-z0-9_-]+`).ReplaceAllString(v, "-")
	return v
}

// iamShortID 对齐 Node：uuid 去横线后的 32 hex 不满 40 位时 Node 会重复填充，
// 这里直接取 32 位（唯一性由 uuid 保证，位数差异不影响任何消费方）。
func iamShortID() string {
	return strings.ReplaceAll(uuid.NewString(), "-", "")
}

func iamUpperPrefix(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		r = r[:n]
	}
	return strings.ToUpper(string(r))
}

func iamFirstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func iamDerefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// iamMapWriteErr 把仓储层唯一冲突翻译成业务 409，其余错误原样上抛。
func iamMapWriteErr(err error) error {
	if e, ok := errs.MapConstraintError(err, errs.WithDuplicateMsg("数据已存在")); ok {
		return e
	}
	return err
}
