package service

// 本文件是临时授权与审计端点（TODO C3）的业务逻辑，移植 Node 参考实现
// iam/iam-management-service.ts 的 member.grants.create / member.grants.revoke /
// listAudit / evaluatePreview。写端点复用 C1/C2 的门禁、事务、bumpRevision 与审计；
// evaluate-preview 与后续真实鉴权共用同一个快照求值函数 ResolvePermissionScopes。

import (
	"context"
	"strings"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/pkg/role"
	"example.com/app/internal/server/ctxs"
)

// iamMaxTemporaryGrant 对齐 Node MAX_TEMPORARY_GRANT_MS = 90 天。
const iamMaxTemporaryGrant = 90 * 24 * time.Hour

const (
	iamGrantInvalidMsg = "临时授权参数无效，截止时间必须在未来 90 天内"
	iamGrantNotFound   = "临时授权不存在"
	iamAuditForbidden  = "权限审计仅管理员和超级管理员可访问"
)

// iamGrantTimeFormats 是 validUntil 接受的解析格式：先标准 RFC3339（带时区），
// 再兼容无时区的 ISO 本地时间（Node z.string().datetime() 实际只放行 Z 结尾，
// 这里放宽为按 UTC 解释，属已知偏差）。
var iamGrantTimeFormats = []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05"}

func parseIAMGrantTime(raw string) (time.Time, bool) {
	for _, f := range iamGrantTimeFormats {
		if t, err := time.Parse(f, raw); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

// TemporaryGrantCreate 移植 Node member.grants.create：给成员发一条临时授权。
func (s *iamMgmtService) TemporaryGrantCreate(ctx context.Context, actor *ctxs.Principal,
	membershipID string, req dto.TemporaryGrantCreateReq,
) (*dto.IamMutationResponse, error) {
	team, err := s.resolveTenant(actor, req.TenantID)
	if err != nil {
		return nil, err
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" || len([]rune(reason)) > 500 {
		return nil, errs.BadRequest(iamGrantInvalidMsg)
	}
	def, ok := iamCatalogIndex[req.PermissionCode]
	if !ok || !contains(def.ScopeModes, req.ScopeMode) {
		return nil, errs.BadRequest(iamGrantInvalidMsg)
	}
	validUntil, ok := parseIAMGrantTime(req.ValidUntil)
	now := time.Now().UTC()
	if !ok || !validUntil.After(now) || validUntil.Sub(now) > iamMaxTemporaryGrant {
		return nil, errs.BadRequest(iamGrantInvalidMsg)
	}

	var out *dto.IamMutationResponse
	err = s.txs.Transaction(ctx, func(ctx context.Context) error {
		m, err := s.findMembershipByAnyID(ctx, team, membershipID)
		if err != nil {
			return err
		}
		if m == nil {
			return errs.ErrNotFound.WithMsg("成员不存在")
		}
		if err := s.repo.CreateGrant(ctx, &model.MemberPermissionGrant{
			ID:             "grant_" + iamShortID(),
			TenantID:       team,
			MembershipID:   m.ID,
			PermissionCode: req.PermissionCode,
			ScopeMode:      req.ScopeMode,
			ValidUntil:     validUntil,
			Reason:         reason,
			TicketNo:       req.TicketNo,
			GrantedBy:      actor.UserID,
			Status:         "active",
			CreatedAt:      now,
		}); err != nil {
			return err
		}
		after := map[string]any{
			"permissionCode": req.PermissionCode,
			"scopeMode":      req.ScopeMode,
			"validUntil":     validUntil.Format(time.RFC3339),
		}
		out, err = s.finishRoleWith(ctx, actor, team, m.ID, "member.grants.create", after,
			[]string{m.ID}, "成员临时授权已生效", reason, req.TicketNo)
		return err
	})
	if err != nil {
		return nil, iamMapWriteErr(err)
	}
	return out, nil
}

// TemporaryGrantRevoke 移植 Node member.grants.revoke：撤销一条 active 临时授权。
func (s *iamMgmtService) TemporaryGrantRevoke(ctx context.Context, actor *ctxs.Principal,
	grantID string, req dto.GrantRevokeReq,
) (*dto.IamMutationResponse, error) {
	team, err := s.resolveTenant(actor, req.TenantID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	var out *dto.IamMutationResponse
	err = s.txs.Transaction(ctx, func(ctx context.Context) error {
		g, err := s.repo.FindGrant(ctx, team, grantID)
		if err != nil {
			return err
		}
		if g == nil || g.Status != "active" {
			return errs.ErrNotFound.WithMsg(iamGrantNotFound)
		}
		if _, err := s.repo.RevokeGrant(ctx, team, grantID, actor.UserID, now); err != nil {
			return err
		}
		out, err = s.finishRoleWith(ctx, actor, team, g.MembershipID, "member.grants.revoke",
			map[string]any{"status": "revoked"}, []string{g.MembershipID}, "成员临时授权已撤销",
			req.Reason, "")
		return err
	})
	if err != nil {
		return nil, iamMapWriteErr(err)
	}
	return out, nil
}

// AuditList 移植 Node listAudit：门禁文案独立（「权限审计…」），limit 夹取 [1,200]。
func (s *iamMgmtService) AuditList(ctx context.Context, actor *ctxs.Principal,
	tenantID string, limit int, targetType string,
) (*dto.AuditListResp, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	if !role.SeesAllData(actor.Role) {
		return nil, errs.ErrForbidden.WithMsg(iamAuditForbidden)
	}
	team := actor.TeamID()
	if team == "" || (tenantID != "" && tenantID != team) {
		return nil, errs.ErrNotFound.WithMsg(iamTenantNotFoundMsg)
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	events, err := s.repo.ListAuditEvents(ctx, team, targetType, limit)
	if err != nil {
		return nil, err
	}
	out := make([]dto.AuditEventDTO, 0, len(events))
	for _, e := range events {
		out = append(out, dto.AuditEventDTO{
			ID:              e.ID,
			ActorIdentityID: e.ActorID,
			TargetType:      e.TargetType,
			TargetID:        e.TargetID,
			ActionCode:      e.Action,
			ImpactSummary:   e.Impact,
			Reason:          e.Reason,
			TicketNo:        e.TicketNo,
			ResultStatus:    e.ResultStatus,
			CreatedAt:       e.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return &dto.AuditListResp{TenantID: team, Events: out}, nil
}

// ResolvePermissionScopes 是权限快照求值正本：member_role_assignments(active) →
// roles(active) → role_permission_bindings 按 code 聚合 scope_mode，再合并
// member_permission_grants 里 active 且未过期的直接授权。
// evaluate-preview 与后续 C5 真实鉴权都必须走这里，保证预览与真实求值同一函数。
func (s *iamMgmtService) ResolvePermissionScopes(ctx context.Context,
	tenantID, membershipID string, now time.Time,
) (map[string][]string, error) {
	perms := map[string][]string{}

	assignments, err := s.repo.ListActiveAssignmentsForMembership(ctx, tenantID, membershipID)
	if err != nil {
		return nil, err
	}
	if len(assignments) > 0 {
		bindings, err := s.repo.ListRoleBindings(ctx, tenantID)
		if err != nil {
			return nil, err
		}
		activeRoles := map[string]bool{}
		for _, a := range assignments {
			r, err := s.repo.FindRoleAnyStatus(ctx, tenantID, a.RoleID)
			if err != nil {
				return nil, err
			}
			if r != nil && r.Status == "active" {
				activeRoles[a.RoleID] = true
			}
		}
		for _, b := range bindings {
			if !activeRoles[b.RoleID] || b.PermissionCode == "" {
				continue
			}
			perms[b.PermissionCode] = appendUniqueScope(perms[b.PermissionCode], b.ScopeMode)
		}
	}

	grants, err := s.repo.ListActiveGrantsForMembership(ctx, tenantID, membershipID, now)
	if err != nil {
		return nil, err
	}
	for _, g := range grants {
		perms[g.PermissionCode] = appendUniqueScope(perms[g.PermissionCode], g.ScopeMode)
	}
	return perms, nil
}

func appendUniqueScope(list []string, v string) []string {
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

// EvaluatePreview 移植 Node evaluatePreview：预览与真实求值同一函数
// （ResolvePermissionScopes）。平台身份简化为租户全范围（tenant）。
func (s *iamMgmtService) EvaluatePreview(ctx context.Context, actor *ctxs.Principal,
	req dto.EvaluatePreviewReq,
) (*dto.EvaluatePreviewResp, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	team := actor.TeamID()
	tenant := req.ObjectTenantID
	if tenant == "" {
		tenant = team
	}

	var scopes []string
	isPlatform, err := s.repo.CountPlatformOperator(ctx, actor.UserID)
	if err != nil {
		return nil, err
	}
	if isPlatform > 0 {
		// 平台身份偏差：Node 取 platform_role_permissions，这里简化为 tenant 全范围。
		scopes = []string{"tenant"}
	} else {
		// 快照只对本人租户有效；跨租户对象一律按未命中处理（对齐 Node 的
		// snapshot.tenantId === tenantId 分支）。
		if team != "" && tenant == team {
			m, err := s.repo.FindMembership(ctx, team, actor.UserID)
			if err != nil {
				return nil, err
			}
			if m != nil {
				permMap, err := s.ResolvePermissionScopes(ctx, team, m.ID, time.Now().UTC())
				if err != nil {
					return nil, err
				}
				scopes = permMap[req.PermissionCode]
			}
		}
	}
	allowed := len(scopes) > 0 && (req.ScopeMode == "" || contains(scopes, req.ScopeMode))
	reason := "默认拒绝：未命中权限或数据范围"
	if allowed {
		reason = "命中当前授权快照"
	}
	if scopes == nil {
		scopes = []string{}
	}
	return &dto.EvaluatePreviewResp{
		Allowed:        allowed,
		PermissionCode: req.PermissionCode,
		RequestedScope: req.ScopeMode,
		MatchedScopes:  scopes,
		TenantID:       tenant,
		Reason:         reason,
	}, nil
}

// grantToDTO 把授权行转成 GET /api/v1/members 里 temporaryGrants 的元素形状。
func grantToDTO(g model.MemberPermissionGrant) dto.GrantDTO {
	return dto.GrantDTO{
		ID:             g.ID,
		PermissionCode: g.PermissionCode,
		ScopeMode:      g.ScopeMode,
		ValidUntil:     g.ValidUntil.UTC().Format(time.RFC3339),
		Reason:         g.Reason,
		TicketNo:       g.TicketNo,
		Status:         g.Status,
		GrantedBy:      g.GrantedBy,
		CreatedAt:      g.CreatedAt.UTC().Format(time.RFC3339),
	}
}
