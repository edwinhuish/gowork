package service

import (
	"context"
	"fmt"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/authz"
	"example.com/app/internal/pkg/role"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// WecomMessageService 负责企微消息列表：取团队全集 → canSeeOwner 过滤 → 映射 dto。
//
// 企微消息是**业务数据**，可见性与提醒列表一致：sales 只看本人、admin/manager 看同团队、
// super_admin 全量、平台身份不可见。
type WecomMessageService interface {
	// List 返回当前身份可见的企微消息。
	List(ctx context.Context, actor *ctxs.Principal) ([]dto.WecomMessageResponse, error)
}

type wecomMessageService struct {
	messages repository.WecomMessageRepository
}

// NewWecomMessageService 构造企微消息服务。
func NewWecomMessageService(messages repository.WecomMessageRepository) WecomMessageService {
	return &wecomMessageService{messages: messages}
}

// List 返回当前身份可见的企微消息。
//
// 未登录 / 平台身份 / 没挂团队都返回空列表：平台身份不属于任何公司业务数据，
// 团队为空时仓储取不到全集，直接短路。
func (s *wecomMessageService) List(ctx context.Context, actor *ctxs.Principal) ([]dto.WecomMessageResponse, error) {
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return nil, err
	}

	// super_admin 不受团队限制（canSeeOwner 对其恒真），其余身份只取本人团队。
	var all []model.WecomMessage
	var err error
	if actor.Role == role.SuperAdmin {
		all, err = s.messages.ListAll(ctx)
	} else {
		teamID := actor.TeamID()
		if teamID == "" {
			return []dto.WecomMessageResponse{}, nil
		}
		all, err = s.messages.ListByTeam(ctx, teamID)
	}
	if err != nil {
		return nil, fmt.Errorf("读取企微消息列表: %w", err)
	}

	out := make([]dto.WecomMessageResponse, 0, len(all))
	for i := range all {
		m := &all[i]
		if !authz.CanSeeOwner(actor, m.OwnerID, m.TeamID) {
			continue
		}
		out = append(out, dto.WecomMessageResponse{
			ID:      m.ID,
			Summary: derefString(m.Summary),
			Status:  derefString(m.Status),
		})
	}
	return out, nil
}
