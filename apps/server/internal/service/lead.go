package service

import (
	"context"
	"fmt"
	"strings"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// LeadService 负责线索列表：取团队全集 → 复用 canSeeOwner 过滤 → 按回收站开关二选一 → 映射 dto。
//
// 对齐 GoodJob GET /api/leads（packages/backend/src/routes/leads.ts:172-181）：
//
//	leads.filter(canSeeOwner(user, lead.ownerId, lead.teamId) &&
//	             (trash ? !!deletedAt : !deletedAt))
//
// 与客户端不同的是它没有派生字段，dto 直接映射库行。
type LeadService interface {
	// List 返回当前身份可见的线索；trash 为 true 时返回回收站（deleted_at 非空）。
	List(ctx context.Context, actor *ctxs.Principal, trash bool) ([]dto.LeadResponse, error)
}

type leadService struct {
	leads repository.LeadRepository
}

// NewLeadService 构造线索服务。
func NewLeadService(leads repository.LeadRepository) LeadService {
	return &leadService{leads: leads}
}

// List 返回当前身份可见的线索；trash 为 true 时返回回收站（deleted_at 非空）。
//
// 非平台身份但 TeamID 为空（用户没挂团队）时返回空列表：团队查询本身会按空团队串取，
// 这里显式短路，避免误把 team_id=” 的脏数据当成可见。
func (s *leadService) List(ctx context.Context, actor *ctxs.Principal, trash bool) ([]dto.LeadResponse, error) {
	if actor == nil || IsPlatformIdentity(actor) {
		return []dto.LeadResponse{}, nil
	}
	teamID := actor.TeamID()
	if teamID == "" {
		return []dto.LeadResponse{}, nil
	}

	all, err := s.leads.ListByTeam(ctx, teamID)
	if err != nil {
		return nil, fmt.Errorf("读取线索列表: %w", err)
	}

	out := make([]dto.LeadResponse, 0, len(all))
	for i := range all {
		lead := &all[i]
		if !canSeeOwner(actor, lead.OwnerID, lead.TeamID) {
			continue
		}
		if lead.IsDeleted() != trash {
			continue
		}
		out = append(out, leadToResponse(lead))
	}
	return out, nil
}

// leadToResponse 把库行映射成对外形状，并复刻 Node loadLeads 的逐列兜底默认值。
//
// 空串兜底必须与 Node 一致：旧库或手工插入的行可能缺默认值（例如 intent 为空），
// Node 读库时补成「中 / 新线索 / new / outbound / manual」，这里同样补齐，
// 否则对拍会出现差异。
func leadToResponse(l *model.Lead) dto.LeadResponse {
	return dto.LeadResponse{
		ID:      l.ID,
		Company: l.Company,
		Contact: l.Contact,
		Country: l.Country,
		Email:   l.Email,
		Phone:   l.Phone,
		Wechat:  l.Wechat,
		Source:  l.Source,

		SourceType:     firstNonEmpty(l.SourceType, "outbound"),
		SourceChannel:  firstNonEmpty(l.SourceChannel, "manual"),
		SourceCampaign: l.SourceCampaign,
		ExternalID:     l.ExternalID,
		SourceURL:      l.SourceURL,

		Intent: firstNonEmpty(l.Intent, "中"),
		Stage:  firstNonEmpty(l.Stage, "新线索"),
		Status: firstNonEmpty(l.Status, "new"),

		OwnerID: l.OwnerID,
		TeamID:  l.TeamID,

		EstimatedAmount: l.EstimatedAmount,
		NextFollowAt:    l.NextFollowAt,
		LastActivityAt:  l.LastActivityAt,
		Remark:          l.Remark,
		InquiryContent:  l.InquiryContent,

		ConvertedCustomerID: l.ConvertedCustomerID,
		ConvertedDealID:     l.ConvertedDealID,

		LastEmailReplyAt: l.LastEmailReplyAt,

		DeletedAt:          formatOptionalTime(l.DeletedAt),
		DeletedReason:      l.DeletedReason,
		DeletedBy:          l.DeletedBy,
		PurgeAt:            formatOptionalTime(l.PurgeAt),
		StatusBeforeDelete: l.StatusBeforeDelete,

		AssignedBy:     l.AssignedBy,
		AssignedAt:     formatOptionalTime(l.AssignedAt),
		AssignmentFrom: l.AssignmentFrom,
		AssignmentNote: l.AssignmentNote,

		CreatedAt: formatJSONTime(l.CreatedAt),
	}
}

// firstNonEmpty 返回第一个非空串；都为空时返回第二个参数（默认值）。
func firstNonEmpty(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}
