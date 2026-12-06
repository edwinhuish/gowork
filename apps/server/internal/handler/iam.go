package handler

import (
	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// IamHandler 处理 GET /api/iam/capabilities：返回权限能力快照。
type IamHandler struct {
	iam service.IamService
}

// NewIamHandler 构造 IAM handler。
func NewIamHandler(iam service.IamService) *IamHandler {
	return &IamHandler{iam: iam}
}

// Capabilities 处理 GET /api/iam/capabilities。
//
// 前端启动时先拉这份快照，据 source 决定进平台运营分支还是租户分支。
// 快照三态判定与降级在 service 层完成（表缺失 fallback legacy，不报错），
// 这里永远回 200 + 一个快照。
func (h *IamHandler) Capabilities(c fuego.ContextNoBody) (dto.IamCapabilitiesResult, error) {
	p, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.IamCapabilitiesResult{}, errs.ErrUnauthorized
	}
	if p.User == nil {
		p.User = &dto.UserResponse{ID: p.UserID, Role: p.Role}
	}

	snapshot := h.iam.Snapshot(c.Request().Context(), p.User)
	return dto.IamCapabilitiesResult{Snapshot: toSnapshotDto(&snapshot)}, nil
}

// toSnapshotDto 把仓储层快照视图转成对外 DTO（字段一一对应）。
func toSnapshotDto(v *repository.IamCapabilitySnapshotView) *dto.IamCapabilitySnapshot {
	if v == nil {
		return nil
	}
	return &dto.IamCapabilitySnapshot{
		SchemaVersion: v.SchemaVersion,
		TenantID:      v.TenantID,
		MembershipID:  v.MembershipID,
		Revision:      v.Revision,
		Source:        v.Source,
		Permissions:   v.Permissions,
		RoleNames:     v.RoleNames,
		GeneratedAt:   v.GeneratedAt,
	}
}
