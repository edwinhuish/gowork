package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// 线索域写端点的固定文案与机器码：与 Node routes/leads.ts / server-core.ts 逐字一致
// （Node 的 errorCode 字段名按本项目错误体约定写作 code）。
const (
	leadNotFoundMsg          = "线索不存在或无权访问"
	leadNotFoundDeletedMsg   = "线索不存在、已删除或无权访问"
	leadDuplicateCode        = "LEAD_DUPLICATE"
	leadDefaultSource        = "手动录入"
	leadDefaultIntent        = "中"
	leadDefaultStage         = "新线索"
	leadDefaultSourceType    = "outbound"
	leadDefaultSourceChannel = "manual"
	leadLastActivityNow      = "刚刚"
	leadDefaultDeleteReason  = "暂时无效或不适合继续跟进"
	// 回收站保留 30 天后彻底清除（Node routes/leads.ts:425）。
	leadPurgeAfter = 30 * 24 * time.Hour
)

// leadStatuses 是 PATCH 允许的 status 枚举（Node routes/leads.ts:384）。
var leadStatuses = map[string]bool{"new": true, "following": true, "converted": true, "invalid": true}

// leadIntents 是创建入参允许的 intent 枚举（Node leadWritableSchema）。
var leadIntents = map[string]bool{"高": true, "中": true, "低": true}

// leadSourceTypes 是创建入参允许的 sourceType 枚举（Node server-core.ts:1616）。
var leadSourceTypes = map[string]bool{
	"outbound": true, "inbound": true, "offline": true, "referral": true, "import": true,
}

// leadActivityTypes 是跟进记录允许的 type 枚举（Node routes/leads.ts:503）。
var leadActivityTypes = map[string]bool{
	"call": true, "wechat": true, "whatsapp": true, "linkedin": true,
	"email": true, "meeting": true, "note": true,
}

// LeadService 负责线索列表与线索写端点。
//
// 列表对齐 GoodJob GET /api/leads（packages/backend/src/routes/leads.ts:172-181）：
//
//	leads.filter(canSeeOwner(user, lead.ownerId, lead.teamId) &&
//	             (trash ? !!deletedAt : !deletedAt))
//
// 与客户端不同的是它没有派生字段，dto 直接映射库行。
type LeadService interface {
	// List 返回当前身份可见的线索；trash 为 true 时返回回收站（deleted_at 非空）。
	List(ctx context.Context, actor *ctxs.Principal, trash bool) ([]dto.LeadResponse, error)
	// Create 新建线索，返回 {lead, sourceEvent, duplicate}（契约 6a.1）。
	Create(ctx context.Context, actor *ctxs.Principal, req dto.LeadCreateRequest) (*dto.LeadCreateResponse, error)
	// Update 更新线索，阶段变更时留一条 stage 活动（契约 6a.2）。
	Update(ctx context.Context, actor *ctxs.Principal, id string, req dto.LeadUpdateRequest) (*dto.LeadUpdateResponse, error)
	// Delete 移入回收站（契约 6a.3）。
	Delete(ctx context.Context, actor *ctxs.Principal, id string, req dto.LeadDeleteRequest) (*dto.LeadDeleteResponse, error)
	// Restore 从回收站恢复（契约 6a.4）。
	Restore(ctx context.Context, actor *ctxs.Principal, id string) (*dto.LeadRestoreResponse, error)
	// PermanentDelete 彻底删除回收站里的线索（契约 6a.5）。
	PermanentDelete(ctx context.Context, actor *ctxs.Principal, id string) (*dto.LeadPermanentDeleteResponse, error)
	// CreateActivity 新增跟进记录（契约 6a.6）。
	CreateActivity(ctx context.Context, actor *ctxs.Principal, id string, req dto.LeadActivityCreateRequest) (*dto.LeadActivityCreateResponse, error)
}

type leadService struct {
	leads repository.LeadRepository
	txs   repository.TxManager
}

// NewLeadService 构造线索服务。txs 供写端点包事务（单表也包，见规范第 3 节）。
func NewLeadService(leads repository.LeadRepository, txs repository.TxManager) LeadService {
	return &leadService{leads: leads, txs: txs}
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

// ---- 写端点（契约 6a 节，移植 Node routes/leads.ts:354-530）----

// Create 新建线索（契约 6a.1，Node routes/leads.ts:354-369 与 server-core.ts:1662-1731）。
//
// 顺序：团队口径「公司名 + 国家」查重（409 LEAD_DUPLICATE）→ 来源事件幂等查重
// （操作人 + 渠道 + 外部 ID 命中即回放已有线索）→ 组装并落库（线索 + 来源事件 + 系统活动）。
// 团队查重与 Node 一致在事务外先做。
func (s *leadService) Create(ctx context.Context, actor *ctxs.Principal, req dto.LeadCreateRequest) (*dto.LeadCreateResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	team := actor.TeamID()

	// 团队口径查重（server-core.ts:1627-1634）：与客户域共用 entityDuplicateKey。
	// 回收站里的线索也算重复（Node 不过滤 deletedAt），避免同一公司反复进垃圾箱又反复建。
	existing, err := s.leads.ListByTeam(ctx, team)
	if err != nil {
		return nil, err
	}
	key := entityDuplicateKey(req.Company, req.Country)
	for i := range existing {
		row := &existing[i]
		if entityDuplicateKey(row.Company, row.Country) == key {
			country := row.Country
			if country == "" {
				country = "国家未知"
			}
			return nil, errs.ErrConflict.WithMsg(fmt.Sprintf(
				"线索已存在：「%s」（%s）已在线索列表中，不能重复添加", row.Company, country)).
				WithCode(leadDuplicateCode)
		}
	}

	// 来源清洗（leadWritableSchema）：sourceType 是枚举，非法值按 400 拒绝（Node 的
	// zod 在 parse 阶段就报错，不会静默回退）；channel/externalId trim 后补缺省。
	channel := strings.TrimSpace(req.SourceChannel)
	if channel == "" {
		channel = leadDefaultSourceChannel
	}
	externalID := strings.TrimSpace(req.ExternalID)
	if req.SourceType != "" && !leadSourceTypes[req.SourceType] {
		return nil, errs.BadRequest("sourceType 取值无效")
	}
	sourceType := req.SourceType
	if sourceType == "" {
		sourceType = leadDefaultSourceType
	}
	if req.Intent != "" && !leadIntents[req.Intent] {
		return nil, errs.BadRequest("intent 取值无效")
	}

	// 幂等回放：同操作人 + 同渠道 + 同外部 ID 已有来源事件 → 返回原线索。
	if externalID != "" {
		priorEvent, err := s.leads.FindSourceEvent(ctx, actor.UserID, channel, externalID)
		if err != nil {
			return nil, err
		}
		if priorEvent != nil {
			priorLead, err := s.leads.GetByID(ctx, priorEvent.LeadID)
			if err != nil {
				return nil, err
			}
			return &dto.LeadCreateResponse{
				Lead:        leadToResponse(priorLead),
				SourceEvent: leadSourceEventResponse(priorEvent),
				Duplicate:   true,
			}, nil
		}
	}
	now := time.Now().UTC()
	unique := newLeadUniquePart()
	lead := &model.Lead{
		ID:      "lead_" + unique,
		Company: req.Company,
		Contact: req.Contact,
		Country: req.Country,
		Email:   req.Email,
		Phone:   req.Phone,
		Wechat:  req.Wechat,
		Source:  firstNonEmpty(req.Source, leadDefaultSource),

		SourceType:     sourceType,
		SourceChannel:  channel,
		SourceCampaign: req.SourceCampaign,
		ExternalID:     externalID,
		SourceURL:      req.SourceURL,

		Intent: firstNonEmpty(req.Intent, leadDefaultIntent),
		Stage:  firstNonEmpty(req.Stage, leadDefaultStage),
		Status: "new",

		OwnerID: actor.UserID,
		TeamID:  team,

		EstimatedAmount: req.EstimatedAmount,
		NextFollowAt:    req.NextFollowAt,
		LastActivityAt:  leadLastActivityNow,
		Remark:          req.Remark,
		InquiryContent:  req.InquiryContent,

		ConvertedCustomerID: "",
		ConvertedDealID:     "",

		CreatedAt: now,
	}
	event := &model.LeadSourceEvent{
		ID:         "lse_" + unique,
		LeadID:     lead.ID,
		SourceType: sourceType,
		Channel:    channel,
		Campaign:   req.SourceCampaign,
		// 外部 ID 留空时用线索 ID 兜底，与 Node 一致（server-core.ts:1710）。
		ExternalID: firstNonEmpty(externalID, lead.ID),
		SourceURL:  req.SourceURL,
		OccurredAt: now,
		ReceivedAt: now,
		RawPayload: "{}",
		OwnerID:    actor.UserID,
		TeamID:     team,
	}
	activity := &model.LeadActivity{
		ID:           "la_" + unique,
		LeadID:       lead.ID,
		Type:         "system",
		Content:      fmt.Sprintf("线索创建（来源：%s / %s）", lead.Source, channel),
		OperatorID:   actor.UserID,
		NextFollowAt: lead.NextFollowAt,
		CreatedAt:    now,
	}

	var out *dto.LeadCreateResponse
	err = s.txs.Transaction(ctx, func(ctx context.Context) error {
		if err := s.leads.Create(ctx, lead); err != nil {
			return err
		}
		if err := s.leads.CreateSourceEvent(ctx, event); err != nil {
			return err
		}
		if err := s.leads.CreateActivity(ctx, activity); err != nil {
			return err
		}
		out = &dto.LeadCreateResponse{
			Lead:        leadToResponse(lead),
			SourceEvent: leadSourceEventResponse(event),
			Duplicate:   false,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Update 更新线索（契约 6a.2，Node routes/leads.ts:382-409）。
//
// PATCH 部分更新：未提交的字段保留原值。阶段变更时写一条 stage 活动留痕；
// lastActivityAt 固定改成「刚刚」（Node 的中文相对时间）。
func (s *leadService) Update(ctx context.Context, actor *ctxs.Principal, id string, req dto.LeadUpdateRequest) (*dto.LeadUpdateResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}

	var out *dto.LeadUpdateResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		// PATCH 的枚举校验（Node 的 schema.extend 覆盖）：提交了非法值就 400，
		// 不静默忽略——静默忽略会让前端以为改成功了。
		if req.Status != nil && !leadStatuses[*req.Status] {
			return errs.BadRequest("status 取值无效")
		}
		if req.Intent != nil && !leadIntents[*req.Intent] {
			return errs.BadRequest("intent 取值无效")
		}
		if req.SourceType != nil && !leadSourceTypes[*req.SourceType] {
			return errs.BadRequest("sourceType 取值无效")
		}
		lead, err := s.findVisibleLead(ctx, actor, id, leadNotFoundMsg)
		if err != nil {
			return err
		}
		previousStage := lead.Stage
		applyLeadUpdate(lead, req)
		lead.LastActivityAt = leadLastActivityNow

		if err := s.leads.Update(ctx, lead); err != nil {
			return err
		}
		if req.Stage != nil && *req.Stage != previousStage {
			if err := s.leads.CreateActivity(ctx, &model.LeadActivity{
				ID:         "la_" + newLeadUniquePart(),
				LeadID:     lead.ID,
				Type:       "stage",
				Content:    fmt.Sprintf("阶段变更：%s → %s", previousStage, *req.Stage),
				OperatorID: actor.UserID,
				CreatedAt:  time.Now().UTC(),
			}); err != nil {
				return err
			}
		}
		out = &dto.LeadUpdateResponse{Lead: leadToResponse(lead)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Delete 移入回收站（契约 6a.3，Node routes/leads.ts:411-444）。
//
// 已在回收站 → 400。打回收站标记：status 暂存进 status_before_delete，status 改 invalid，
// purge_at = now + 30 天，并留一条 system 活动。
func (s *leadService) Delete(ctx context.Context, actor *ctxs.Principal, id string, req dto.LeadDeleteRequest) (*dto.LeadDeleteResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}

	var out *dto.LeadDeleteResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		lead, err := s.findVisibleLead(ctx, actor, id, leadNotFoundMsg)
		if err != nil {
			return err
		}
		if lead.IsDeleted() {
			return errs.BadRequest("线索已在垃圾箱中")
		}
		now := time.Now().UTC()
		purgeAt := now.Add(leadPurgeAfter)
		reason := strings.TrimSpace(req.Reason)
		if reason == "" {
			reason = leadDefaultDeleteReason
		}
		statusBefore := lead.Status
		lead.StatusBeforeDelete = &statusBefore
		lead.DeletedAt = &now
		lead.DeletedReason = reason
		lead.DeletedBy = actor.UserID
		lead.PurgeAt = &purgeAt
		lead.Status = "invalid"
		lead.LastActivityAt = leadLastActivityNow

		suffix := ""
		if lead.ConvertedCustomerID != "" {
			suffix = "（已生成的客户和商机继续保留）"
		}
		if err := s.leads.Update(ctx, lead); err != nil {
			return err
		}
		if err := s.leads.CreateActivity(ctx, &model.LeadActivity{
			ID:         "la_" + newLeadUniquePart(),
			LeadID:     lead.ID,
			Type:       "system",
			Content:    fmt.Sprintf("移入垃圾箱：%s%s", reason, suffix),
			OperatorID: actor.UserID,
			CreatedAt:  now,
		}); err != nil {
			return err
		}
		out = &dto.LeadDeleteResponse{Lead: leadToResponse(lead)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Restore 从回收站恢复（契约 6a.4，Node routes/leads.ts:446-476）。
//
// 不在回收站 → 400。清空回收站标记，status 恢复到删除前（没有暂存值时回 following）。
func (s *leadService) Restore(ctx context.Context, actor *ctxs.Principal, id string) (*dto.LeadRestoreResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}

	var out *dto.LeadRestoreResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		lead, err := s.findVisibleLead(ctx, actor, id, leadNotFoundMsg)
		if err != nil {
			return err
		}
		if !lead.IsDeleted() {
			return errs.BadRequest("线索不在垃圾箱中")
		}
		now := time.Now().UTC()
		lead.DeletedAt = nil
		lead.DeletedReason = ""
		lead.DeletedBy = ""
		lead.PurgeAt = nil
		lead.Status = firstNonEmpty(derefOrEmpty(lead.StatusBeforeDelete), "following")
		lead.StatusBeforeDelete = nil
		lead.LastActivityAt = leadLastActivityNow

		if err := s.leads.Update(ctx, lead); err != nil {
			return err
		}
		if err := s.leads.CreateActivity(ctx, &model.LeadActivity{
			ID:         "la_" + newLeadUniquePart(),
			LeadID:     lead.ID,
			Type:       "system",
			Content:    "从垃圾箱恢复线索",
			OperatorID: actor.UserID,
			CreatedAt:  now,
		}); err != nil {
			return err
		}
		out = &dto.LeadRestoreResponse{Lead: leadToResponse(lead)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// PermanentDelete 彻底删除（契约 6a.5，Node routes/leads.ts:478-499）。
//
// 只有回收站里的线索可以永久删除；已转客户的线索必须保留来源追溯 → 400。
// 级联删除来源事件与跟进记录，回执带删除的来源事件条数。
func (s *leadService) PermanentDelete(ctx context.Context, actor *ctxs.Principal, id string) (*dto.LeadPermanentDeleteResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}

	var out *dto.LeadPermanentDeleteResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		lead, err := s.findVisibleLead(ctx, actor, id, leadNotFoundMsg)
		if err != nil {
			return err
		}
		if !lead.IsDeleted() {
			return errs.BadRequest("只有垃圾箱中的线索可以永久删除")
		}
		if lead.ConvertedCustomerID != "" {
			return errs.BadRequest("已转客户的线索必须保留来源追溯，不能永久删除")
		}
		sourceEventsDeleted, err := s.leads.CountSourceEventsByLead(ctx, lead.ID)
		if err != nil {
			return err
		}
		if _, err := s.leads.DeleteSourceEventsByLead(ctx, lead.ID); err != nil {
			return err
		}
		if _, err := s.leads.DeleteActivitiesByLead(ctx, lead.ID); err != nil {
			return err
		}
		if _, err := s.leads.Delete(ctx, lead.ID); err != nil {
			return err
		}
		out = &dto.LeadPermanentDeleteResponse{
			OK:                  true,
			ID:                  lead.ID,
			SourceEventsDeleted: int(sourceEventsDeleted),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// CreateActivity 新增跟进记录（契约 6a.6，Node routes/leads.ts:501-530）。
//
// type 缺省 note；nextFollowAt 有值时同步线索的下次跟进时间；
// 线索还在 new 状态时推进到 following。
func (s *leadService) CreateActivity(ctx context.Context, actor *ctxs.Principal, id string, req dto.LeadActivityCreateRequest) (*dto.LeadActivityCreateResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	activityType := req.Type
	if !leadActivityTypes[activityType] {
		activityType = "note"
	}

	var out *dto.LeadActivityCreateResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		lead, err := s.findVisibleLead(ctx, actor, id, leadNotFoundMsg)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		activity := &model.LeadActivity{
			ID:           "la_" + newLeadUniquePart(),
			LeadID:       lead.ID,
			Type:         activityType,
			Content:      req.Content,
			OperatorID:   actor.UserID,
			NextFollowAt: req.NextFollowAt,
			CreatedAt:    now,
		}
		if err := s.leads.CreateActivity(ctx, activity); err != nil {
			return err
		}
		lead.LastActivityAt = leadLastActivityNow
		if req.NextFollowAt != "" {
			lead.NextFollowAt = req.NextFollowAt
		}
		if lead.Status == "new" {
			lead.Status = "following"
		}
		if err := s.leads.Update(ctx, lead); err != nil {
			return err
		}
		out = &dto.LeadActivityCreateResponse{
			Activity: leadActivityResponse(activity),
			Lead:     leadToResponse(lead),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ---- 写端点内部工具 ----

// findVisibleLead 按 canSeeOwner 取一条可操作线索：不存在或不可见 → 404（文案由调用方给，
// 删除态敏感的端点用「线索不存在、已删除或无权访问」）。
func (s *leadService) findVisibleLead(ctx context.Context, actor *ctxs.Principal, id, notFoundMsg string) (*model.Lead, error) {
	lead, err := s.leads.GetByID(ctx, id)
	if err != nil {
		return nil, errs.ErrNotFound.WithMsg(notFoundMsg)
	}
	if !canSeeOwner(actor, lead.OwnerID, lead.TeamID) {
		return nil, errs.ErrNotFound.WithMsg(notFoundMsg)
	}
	return lead, nil
}

// applyLeadUpdate 把 PATCH 的可选字段合进已有记录，与 Node 的 Object.assign(lead, body) 一致：
// 提交了就覆盖，未提交的保留原值。枚举字段（intent/status/sourceType）已在入口按
// 「提交了非法值就 400」的语义拒绝（applyLeadUpdate 只做赋值，不回退）。
func applyLeadUpdate(lead *model.Lead, req dto.LeadUpdateRequest) {
	if req.Company != nil {
		lead.Company = *req.Company
	}
	if req.Contact != nil {
		lead.Contact = *req.Contact
	}
	if req.Country != nil {
		lead.Country = *req.Country
	}
	if req.Email != nil {
		lead.Email = *req.Email
	}
	if req.Phone != nil {
		lead.Phone = *req.Phone
	}
	if req.Wechat != nil {
		lead.Wechat = *req.Wechat
	}
	if req.Source != nil {
		lead.Source = *req.Source
	}
	if req.Intent != nil {
		lead.Intent = *req.Intent
	}
	if req.Stage != nil {
		lead.Stage = *req.Stage
	}
	if req.Status != nil {
		lead.Status = *req.Status
	}
	if req.EstimatedAmount != nil {
		lead.EstimatedAmount = *req.EstimatedAmount
	}
	if req.NextFollowAt != nil {
		lead.NextFollowAt = *req.NextFollowAt
	}
	if req.Remark != nil {
		lead.Remark = *req.Remark
	}
	if req.InquiryContent != nil {
		lead.InquiryContent = *req.InquiryContent
	}
	if req.SourceType != nil {
		lead.SourceType = *req.SourceType
	}
	if req.SourceChannel != nil {
		lead.SourceChannel = strings.TrimSpace(*req.SourceChannel)
		if lead.SourceChannel == "" {
			lead.SourceChannel = leadDefaultSourceChannel
		}
	}
	if req.SourceCampaign != nil {
		lead.SourceCampaign = *req.SourceCampaign
	}
	if req.ExternalID != nil {
		lead.ExternalID = strings.TrimSpace(*req.ExternalID)
	}
	if req.SourceURL != nil {
		lead.SourceURL = *req.SourceURL
	}
}

// newLeadUniquePart 生成 id 后缀，形如 <毫秒时间戳>_<6 位随机>（Node 的
// `${Date.now()}_${Math.random().toString(36).slice(2, 8)}`）。
func newLeadUniquePart() string {
	return fmt.Sprintf("%d_%s", time.Now().UnixMilli(), uuid.NewString()[:6])
}

// derefOrEmpty 解引用字符串指针；nil 时回空串。
func derefOrEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func leadSourceEventResponse(e *model.LeadSourceEvent) dto.LeadSourceEventResponse {
	return dto.LeadSourceEventResponse{
		ID:         e.ID,
		LeadID:     e.LeadID,
		SourceType: e.SourceType,
		Channel:    e.Channel,
		Campaign:   e.Campaign,
		ExternalID: e.ExternalID,
		SourceURL:  e.SourceURL,
		OccurredAt: formatJSONTime(e.OccurredAt),
		ReceivedAt: formatJSONTime(e.ReceivedAt),
		RawPayload: e.RawPayload,
		OwnerID:    e.OwnerID,
		TeamID:     e.TeamID,
	}
}

func leadActivityResponse(a *model.LeadActivity) dto.LeadActivityResponse {
	return dto.LeadActivityResponse{
		ID:           a.ID,
		LeadID:       a.LeadID,
		Type:         a.Type,
		Content:      a.Content,
		OperatorID:   a.OperatorID,
		NextFollowAt: a.NextFollowAt,
		CreatedAt:    formatJSONTime(a.CreatedAt),
	}
}
