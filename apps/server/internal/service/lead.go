package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/authz"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/pkg/role"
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

	// 批次 2 文案（Node routes/leads.ts:156-301、532-562、663-796 逐字）。
	leadAssignForbiddenMsg     = "没有指派线索的权限"
	leadAssignViewForbidden    = "没有查看线索指派的权限"
	leadTrashAssignMsg         = "垃圾箱中的线索不能指派"
	leadAssignScopeMsg         = "只能指派进入自己账号的线索，或改派自己指派出去的线索"
	leadTargetInvalidMsg       = "接收人不存在、已停用或不在本团队"
	leadAssignPickMsg          = "请至少选择一条线索"
	leadAssignTooManyMsg       = "一次最多指派 200 条线索"
	leadPrevUnassigned         = "未分配"
	leadDeletedAccountName     = "已删除账号"
	leadProspectChannel        = "prospect_conversion"
	leadProspectConvertMsg     = "智能获客线索必须通过候选客户转客户接口确认入库"
	leadSocialTouchNotFound    = "线索不存在、已删除或无权访问"
	leadConvertNextAction      = "确认产品、数量与报价要求"
	leadConvertDealTitleSuffix = " 采购需求"

	// 批次 F4 文案（Node routes/leads.ts:564-661 与 prospect-outreach-eligibility.ts
	// 逐字；机器码是 Node 的 errorCode 值，落到本项目错误体的 code 字段。资格类
	// 错误码带 PROSPECT_OUTREACH_ 前缀，派发类带 OUTBOUND_EMAIL_ 前缀）。
	leadSendAccountMissing    = "账号不存在"
	leadSendNoRecipient       = "外联目标不能为空"
	leadSendRecipientMissCode = "PROSPECT_OUTREACH_RECIPIENT_MISSING"
	leadSendReqIDRequired     = "缺少发信请求编号"
	leadSendReqIDRequiredCode = "OUTBOUND_EMAIL_REQUEST_ID_REQUIRED"
	leadSendIdempotencyMsg    = "该 requestId 已用于不同邮件内容"
	leadSendIdempotencyCode   = "OUTBOUND_EMAIL_IDEMPOTENCY_CONFLICT"
	leadSendUncertainMsg      = "上一请求的 SMTP 结果尚不能安全确认，系统已阻止重复发送；请先到已发送邮箱核对"
	leadSendUncertainCode     = "OUTBOUND_EMAIL_DISPATCH_UNCERTAIN"
	leadSendNotOwned          = "只有对象归属业务员可以发起真实外联"
	leadSendNotOwnedCode      = "PROSPECT_OUTREACH_NOT_OWNED"
	leadSendDoNotContact      = "线索已删除或标记为无效，不能发起外联"
	leadSendDoNotContactCode  = "PROSPECT_OUTREACH_DO_NOT_CONTACT"
	leadSendNotResolved       = "CRM 对象带有搜客血缘，但对应候选资格记录不存在"
	leadSendLineageMismatch   = "搜客血缘与当前 CRM 对象归属不一致"
	leadSendNotResolvedCode   = "PROSPECT_OUTREACH_NOT_RESOLVED"
	leadSendNotActive         = "搜客对象当前处于排除、抑制或不可联系状态"
	leadSendNotActiveCode     = "PROSPECT_OUTREACH_NOT_ACTIVE"
	leadSendNoSavedContact    = "历史 CRM 对象没有可用的已保存联系方式"
	leadSendNoSavedCode       = "PROSPECT_OUTREACH_RECIPIENT_MISSING"
	leadSendChannelMismatch   = "实际收件目标必须与 CRM 中已保存的联系方式一致"
	leadSendChannelCode       = "PROSPECT_OUTREACH_CHANNEL_MISMATCH"
	leadSendRiskPrefix        = "发信保护："
	// 风控三条文案（Node assertOutboundEmailRiskPolicy，plan §1.6）。
	leadSendGuardDaily  = "发信保护：今天已达到每邮箱 %d 封上限"
	leadSendGuardDomain = "发信保护：同一收件域名 %d 分钟内最多发送 %d 封"
	leadSendGuardBounce = "发信保护：近 %d 天退信率 %d%%，已暂停外发"
)

// leadDateRE 匹配 YYYY-MM-DD（转化时判断 nextFollowAt 是否直接可用）。
var leadDateRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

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
//	leads.filter(authz.CanSeeOwner(user, lead.ownerId, lead.teamId) &&
//	             (trash ? !!deletedAt : !deletedAt))
//
// 与客户端不同的是它没有派生字段，dto 直接映射库行。
type LeadService interface {
	// List 返回当前身份可见的线索；trash 为 true 时返回回收站（deleted_at 非空）。
	List(ctx context.Context, actor *ctxs.Principal, trash bool) ([]dto.LeadResponse, error)
	// Create 新建线索，返回 {lead, sourceEvent, duplicate}（契约 6a.1）。
	Create(ctx context.Context, actor *ctxs.Principal, req dto.LeadCreateRequest) (*dto.LeadCreateResponse, error)
	// CreateFromSource 按来源事件语义创建线索（幂等回放在前、无公司查重），
	// 供插件自动同步动作调用（对拍 Node createLeadFromSource）。
	CreateFromSource(ctx context.Context, actor *ctxs.Principal, req dto.LeadCreateRequest) (*dto.LeadCreateResponse, error)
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

	// ---- 批次 2：指派 / 社交触达 / 转化（契约 6a.7-6a.9）----

	// AssignableMembers 返回可指派员工下拉（契约 6a.7）。
	AssignableMembers(ctx context.Context, actor *ctxs.Principal) ([]dto.AssignableMember, error)
	// Assignments 返回指派一览（契约 6a.7）。
	Assignments(ctx context.Context, actor *ctxs.Principal) ([]dto.LeadAssignmentRow, error)
	// Assign 指派单条线索（契约 6a.7）。
	Assign(ctx context.Context, actor *ctxs.Principal, id string, req dto.LeadAssignRequest) (*dto.LeadAssignResponse, error)
	// BulkAssign 批量指派（契约 6a.7）。
	BulkAssign(ctx context.Context, actor *ctxs.Principal, req dto.LeadBulkAssignRequest) (*dto.LeadBulkAssignResponse, error)
	// SocialTouch 记录一次社交触达（契约 6a.8）。
	SocialTouch(ctx context.Context, actor *ctxs.Principal, id string, req dto.LeadSocialTouchRequest) (*dto.LeadSocialTouchResponse, error)
	// ConversionPreview 转化预检：返回线索与候选客户匹配列表（契约 6a.9）。
	ConversionPreview(ctx context.Context, actor *ctxs.Principal, id string) (*dto.LeadConversionPreviewResponse, error)
	// Convert 线索转客户（契约 6a.9）。
	Convert(ctx context.Context, actor *ctxs.Principal, id string, req dto.LeadConvertRequest) (*dto.LeadConvertResponse, error)
	// SendEmail 线索发信（契约 6x 节）：资格校验 → 幂等 → 风控 → SMTP 派发 → 留痕。
	SendEmail(ctx context.Context, actor *ctxs.Principal, id string, req dto.LeadSendEmailRequest) (*dto.LeadSendEmailResponse, error)
}

type leadService struct {
	leads     repository.LeadRepository
	customers repository.CustomerRepository
	deals     repository.DealRepository
	users     repository.UserRepository
	txs       repository.TxManager
	// 发信（契约 6x 节）：mail 读邮件账号（发件人显示），mail 走 D5 邮件中心派发 SMTP，
	// outbound 维护发信台账与触点，opps 供搜客血缘候选定位。分层约定：lead service
	// 不直接持有 SMTP 细节，派发一律通过 MailService 接口。
	mailRepo repository.MailRepository
	outbound repository.OutboundEmailRepository
	opps     repository.WebsiteOpportunityRepository
	mail     MailService
}

// NewLeadService 构造线索服务。txs 供写端点包事务（单表也包，见规范第 3 节）；
// customers/deals/users 供转化与指派端点跨表读写；mailRepo/outbound/opps/mail 供
// 发信端点读取账号、维护台账、定位血缘候选与派发 SMTP（契约 6x 节）。
func NewLeadService(leads repository.LeadRepository, customers repository.CustomerRepository,
	deals repository.DealRepository, users repository.UserRepository,
	txs repository.TxManager, mailRepo repository.MailRepository,
	outbound repository.OutboundEmailRepository, opps repository.WebsiteOpportunityRepository,
	mail MailService) LeadService {
	return &leadService{leads: leads, customers: customers, deals: deals, users: users,
		txs: txs, mailRepo: mailRepo, outbound: outbound, opps: opps, mail: mail}
}

// List 返回当前身份可见的线索；trash 为 true 时返回回收站（deleted_at 非空）。
//
// 非平台身份但 TeamID 为空（用户没挂团队）时返回空列表：团队查询本身会按空团队串取，
// 这里显式短路，避免误把 team_id=” 的脏数据当成可见。
func (s *leadService) List(ctx context.Context, actor *ctxs.Principal, trash bool) ([]dto.LeadResponse, error) {
	if actor == nil || authz.IsPlatformIdentity(actor) {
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
		if !authz.CanSeeOwner(actor, lead.OwnerID, lead.TeamID) {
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

	return s.createLeadRow(ctx, actor, team, req, channel, externalID, sourceType)
}

// createLeadRow 组装线索 + 来源事件 + 系统活动并落库（Create 与 CreateFromSource
// 共用的事务段）。
func (s *leadService) createLeadRow(ctx context.Context, actor *ctxs.Principal, team string, req dto.LeadCreateRequest, channel, externalID, sourceType string) (*dto.LeadCreateResponse, error) {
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
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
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

// CreateFromSource 按「来源事件」语义创建线索（对拍 Node createLeadFromSource，
// server-core.ts:1662-1731）：幂等回放在最前，无团队公司查重——自动同步场景
// （whatsapp followup-sync 等）重跑同一来源时回放原线索而不是撞「线索已存在」409。
// 人工入口 POST /api/leads 仍走 Create（公司查重在前，Node routes/leads.ts:354-369）。
//
// 落库组装与 Create 完全一致，仅查重顺序不同；抽出公共段避免两处漂移。
func (s *leadService) CreateFromSource(ctx context.Context, actor *ctxs.Principal, req dto.LeadCreateRequest) (*dto.LeadCreateResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	team := actor.TeamID()

	// 来源清洗：sourceType 枚举校验、channel/externalId trim 后补缺省（与 Create 一致）。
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

	return s.createLeadRow(ctx, actor, team, req, channel, externalID, sourceType)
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
	if !authz.CanSeeOwner(actor, lead.OwnerID, lead.TeamID) {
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

// ---- 批次 2：指派（契约 6a.7，移植 Node routes/leads.ts:156-301 与 lead-assignment.ts）----

// AssignableMembers 返回可指派员工下拉（Node assignableMembersFor）：
// 同团队、在职、不是自己、不是 super_admin。
func (s *leadService) AssignableMembers(ctx context.Context, actor *ctxs.Principal) ([]dto.AssignableMember, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	if !canAssignLeads(actor) {
		return nil, errs.ErrForbidden.WithMsg(leadAssignForbiddenMsg)
	}
	teamID := actor.TeamID()
	users, err := s.users.ListActiveByTeam(ctx, teamID)
	if err != nil {
		return nil, fmt.Errorf("读取可指派员工: %w", err)
	}
	out := make([]dto.AssignableMember, 0, len(users))
	for i := range users {
		u := &users[i]
		if u.ID == actor.UserID || u.Role == role.SuperAdmin {
			continue
		}
		avatar := ""
		if u.Avatar != nil {
			avatar = *u.Avatar
		}
		out = append(out, dto.AssignableMember{ID: u.ID, Name: u.Name, Role: u.Role, Avatar: avatar})
	}
	return out, nil
}

// Assignments 返回指派一览（Node leadAssignmentRows）：assignedBy 倒序。
//
// 可见性（Node）：tenantWide（canAssignLeads 同口径）或 assignedBy===me 或 ownerId===me；
// 姓名（原负责人/指派人）查不到回「已删除账号」；assignmentFrom 为空时 fromOwnerName 空串。
func (s *leadService) Assignments(ctx context.Context, actor *ctxs.Principal) ([]dto.LeadAssignmentRow, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	if !canAssignLeads(actor) {
		return nil, errs.ErrForbidden.WithMsg(leadAssignViewForbidden)
	}
	teamID := actor.TeamID()
	rows, err := s.leads.ListAssignments(ctx, teamID)
	if err != nil {
		return nil, err
	}
	tenantWide := canAssignLeads(actor)

	// 过滤 + 收集要查姓名的账号。
	visible := make([]*model.Lead, 0, len(rows))
	userIDs := make([]string, 0, len(rows)*3)
	seen := map[string]struct{}{}
	collect := func(id string) {
		if id == "" {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		userIDs = append(userIDs, id)
	}
	for i := range rows {
		lead := &rows[i]
		if !tenantWide && lead.AssignedBy != actor.UserID && lead.OwnerID != actor.UserID {
			continue
		}
		visible = append(visible, lead)
		collect(lead.OwnerID)
		collect(lead.AssignmentFrom)
		collect(lead.AssignedBy)
	}
	names := map[string]string{}
	if list, err := s.users.ListByIDs(ctx, userIDs); err == nil {
		for _, u := range list {
			names[u.ID] = u.Name
		}
	}

	// assignedBy 倒序（Node 排序键相同则保持原序：sort 稳定即可）。
	sort.SliceStable(visible, func(i, j int) bool {
		return leadAssignedAtKey(visible[i]).After(leadAssignedAtKey(visible[j]))
	})

	out := make([]dto.LeadAssignmentRow, 0, len(visible))
	for _, lead := range visible {
		out = append(out, dto.LeadAssignmentRow{
			LeadID:         lead.ID,
			Company:        lead.Company,
			Country:        lead.Country,
			Stage:          firstNonEmpty(lead.Stage, leadDefaultStage),
			Status:         firstNonEmpty(lead.Status, "new"),
			OwnerID:        lead.OwnerID,
			OwnerName:      leadUserName(names, lead.OwnerID),
			FromOwnerID:    lead.AssignmentFrom,
			FromOwnerName:  leadAssignmentFromName(names, lead.AssignmentFrom),
			AssignedBy:     lead.AssignedBy,
			AssignedByName: leadUserName(names, lead.AssignedBy),
			AssignedAt:     formatJSONTime(leadAssignedAtKey(lead)),
			Note:           lead.AssignmentNote,
		})
	}
	return out, nil
}

// leadAssignedAtKey 取指派时间；历史数据可能没有 assigned_at，回退创建时间（Node 的
// `new Date(a.assignedAt || a.createdAt).getTime()`）。
func leadAssignedAtKey(l *model.Lead) time.Time {
	if l.AssignedAt != nil {
		return *l.AssignedAt
	}
	return l.CreatedAt
}

// leadUserName 查姓名，查不到回「已删除账号」（Node）。
func leadUserName(names map[string]string, id string) string {
	if n := names[id]; n != "" {
		return n
	}
	return leadDeletedAccountName
}

// leadAssignmentFromName：assignmentFrom 为空 → fromOwnerName 空串（不是「已删除账号」）。
func leadAssignmentFromName(names map[string]string, id string) string {
	if id == "" {
		return ""
	}
	if n := names[id]; n != "" {
		return n
	}
	return leadDeletedAccountName
}

// Assign 指派单条线索（Node POST /api/leads/:id/assign）。
//
// 权限：canAssignLeads（全局）或 本人名下 / 本人指派出去；目标接收人必须同团队在职
// 且不是 super_admin；垃圾箱线索拒绝。目标与当前负责人相同时 changed=false、
// message「线索已在 X 名下」，不写库。
func (s *leadService) Assign(ctx context.Context, actor *ctxs.Principal, id string, req dto.LeadAssignRequest) (*dto.LeadAssignResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	note := strings.TrimSpace(req.Note)

	var out *dto.LeadAssignResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		lead, err := s.findVisibleLead(ctx, actor, id, leadNotFoundMsg)
		if err != nil {
			return err
		}
		if !canAssignLead(actor, lead) {
			return errs.ErrForbidden.WithMsg(leadAssignForbiddenMsg)
		}
		if lead.IsDeleted() {
			return errs.BadRequest(leadTrashAssignMsg)
		}
		target, err := s.assignTarget(ctx, actor, req.ToOwnerID)
		if err != nil {
			return err
		}
		changed, err := s.applyLeadAssignmentTx(ctx, actor, lead, target, note)
		if err != nil {
			return err
		}
		message := fmt.Sprintf("已指派给 %s", target.Name)
		if !changed {
			message = fmt.Sprintf("线索已在 %s 名下", target.Name)
		}
		out = &dto.LeadAssignResponse{Lead: leadToResponse(lead), Changed: changed, Message: message}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// BulkAssign 批量指派（Node POST /api/leads/bulk-assign）。
//
// ids 去重（Node 用 Set）；逐条按单条 assign 同口径处理，失败进 skipped
// 「线索不存在或无权访问」。target 查询不过滤团队/在职（Node 的 bulk 分支直接
// getStore().users.find(u => u.id === toOwnerId)，只判存在）。
func (s *leadService) BulkAssign(ctx context.Context, actor *ctxs.Principal, req dto.LeadBulkAssignRequest) (*dto.LeadBulkAssignResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	if len(req.IDs) == 0 {
		return nil, errs.BadRequest(leadAssignPickMsg)
	}
	if len(req.IDs) > 200 {
		return nil, errs.BadRequest(leadAssignTooManyMsg)
	}
	note := strings.TrimSpace(req.Note)

	// 去重（Node：Array.from(new Set(body.ids))）。
	seen := map[string]struct{}{}
	ids := make([]string, 0, len(req.IDs))
	for _, id := range req.IDs {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}

	var out *dto.LeadBulkAssignResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		// Node 的 bulk target 查询不过滤团队/在职；查不到仍然 404 语义（该分支的
		// 404 由下方 skipped 承接）。
		target, err := s.users.FindByID(ctx, req.ToOwnerID)
		if err != nil {
			if _, ok := errs.From(err); ok && err == errs.ErrNotFound {
				target = nil
			} else {
				return err
			}
		}
		assigned := make([]string, 0, len(ids))
		skipped := make([]dto.LeadBulkAssignSkipped, 0)
		for _, id := range ids {
			lead, err := s.leads.GetByID(ctx, id)
			if err != nil || !authz.CanSeeOwner(actor, leadOwnerID(lead), leadTeamID(lead)) {
				skipped = append(skipped, dto.LeadBulkAssignSkipped{LeadID: id, Reason: "线索不存在或无权访问"})
				continue
			}
			if !canAssignLead(actor, lead) {
				skipped = append(skipped, dto.LeadBulkAssignSkipped{LeadID: id, Reason: "线索不存在或无权访问"})
				continue
			}
			if target == nil {
				skipped = append(skipped, dto.LeadBulkAssignSkipped{LeadID: id, Reason: "线索不存在或无权访问"})
				continue
			}
			if _, err := s.applyLeadAssignmentTx(ctx, actor, lead, target, note); err != nil {
				return err
			}
			assigned = append(assigned, id)
		}
		message := fmt.Sprintf("已指派 %d 条", len(assigned))
		if len(skipped) > 0 {
			message += fmt.Sprintf("，%d 条未处理", len(skipped))
		}
		if target != nil && len(assigned) > 0 {
			message += fmt.Sprintf("给 %s", target.Name)
		}
		out = &dto.LeadBulkAssignResponse{Assigned: assigned, Skipped: skipped, Message: message}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// leadOwnerID / leadTeamID：nil 安全取列（GetByID 未命中时 lead 为 nil）。
func leadOwnerID(l *model.Lead) string {
	if l == nil {
		return ""
	}
	return l.OwnerID
}

func leadTeamID(l *model.Lead) string {
	if l == nil {
		return ""
	}
	return l.TeamID
}

// assignTarget 校验单条 assign 的接收人：同团队、在职、不是 super_admin
// （Node lead-assignment.ts 的 targetUser 校验）。
func (s *leadService) assignTarget(ctx context.Context, actor *ctxs.Principal, toOwnerID string) (*model.User, error) {
	target, err := s.users.FindByID(ctx, toOwnerID)
	if err != nil {
		return nil, errs.BadRequest(leadTargetInvalidMsg)
	}
	if target.TeamID != actor.TeamID() || !target.IsActive() || target.Role == role.SuperAdmin {
		return nil, errs.BadRequest(leadTargetInvalidMsg)
	}
	return target, nil
}

// applyLeadAssignmentTx 落一次指派：fromOwnerId===toOwnerId 时 changed=false 不写库；
// 否则按 Node applyLeadAssignment 覆盖字段、写活动、更新线索，返回 changed=true。
// target.Name 用于活动文案。调用方已保证 lead 非 nil。
func (s *leadService) applyLeadAssignmentTx(ctx context.Context, actor *ctxs.Principal,
	lead *model.Lead, target *model.User, note string) (bool, error) {
	if lead.OwnerID == target.ID {
		return false, nil
	}
	previousName := leadPrevUnassigned
	if from, err := s.users.FindByID(ctx, lead.OwnerID); err == nil && from.Name != "" {
		previousName = from.Name
	}
	now := time.Now().UTC()
	lead.AssignmentFrom = lead.OwnerID
	lead.AssignedBy = actor.UserID
	lead.AssignedAt = &now
	lead.AssignmentNote = note
	lead.OwnerID = target.ID
	lead.LastActivityAt = leadLastActivityNow

	if err := s.leads.Update(ctx, lead); err != nil {
		return false, err
	}
	content := fmt.Sprintf("线索负责人由 %s 指派给 %s", previousName, target.Name)
	if note != "" {
		content += fmt.Sprintf("；备注：%s", note)
	}
	if err := s.leads.CreateActivity(ctx, &model.LeadActivity{
		ID:         "la_" + newLeadUniquePart(),
		LeadID:     lead.ID,
		Type:       "system",
		Content:    content,
		OperatorID: actor.UserID,
		CreatedAt:  now,
	}); err != nil {
		return false, err
	}
	return true, nil
}

// canAssignLeads 复刻 Node canAssignLeads = hasIamPermission(user, "lead.assign")，
// 与 canManageProspectAssignments 同口径（admin / manager，IAM 快照优先）。
func canAssignLeads(actor *ctxs.Principal) bool {
	return canManageProspectAssignments(actor)
}

// canAssignLead 单条指派权限（Node canAssignLead）：全局权限，或线索在本人名下，
// 或是本人指派出去的。
func canAssignLead(actor *ctxs.Principal, lead *model.Lead) bool {
	if canAssignLeads(actor) {
		return true
	}
	if actor == nil {
		return false
	}
	return lead.OwnerID == actor.UserID || lead.AssignedBy == actor.UserID
}

// ---- 批次 2：社交触达（契约 6a.8，Node routes/leads.ts:532-562）----

// leadSocialChannelText 渠道中文文案（活动 content 前缀）。
func leadSocialChannelText(channel string) string {
	switch channel {
	case "call":
		return "电话"
	case "wechat":
		return "微信"
	case "whatsapp":
		return "WhatsApp"
	case "linkedin":
		return "LinkedIn"
	default:
		return channel
	}
}

// SocialTouch 记录一次社交触达：活动 type 存渠道英文值，content 为
// 「<渠道中文>触达：<message>」；status new→following；nextFollowAt 有值才同步
// lead.next_follow_at；lastActivityAt 置「刚刚」。
func (s *leadService) SocialTouch(ctx context.Context, actor *ctxs.Principal, id string, req dto.LeadSocialTouchRequest) (*dto.LeadSocialTouchResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	// 渠道枚举（Node z.enum(["call","wechat","whatsapp","linkedin"])）。
	switch req.Channel {
	case "call", "wechat", "whatsapp", "linkedin":
	default:
		return nil, errs.BadRequest("渠道必须是 call、wechat、whatsapp 或 linkedin")
	}
	var out *dto.LeadSocialTouchResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		lead, err := s.findVisibleLead(ctx, actor, id, leadSocialTouchNotFound)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		activity := model.LeadActivity{
			ID:         "la_" + newLeadUniquePart(),
			LeadID:     lead.ID,
			Type:       req.Channel,
			Content:    fmt.Sprintf("%s触达：%s", leadSocialChannelText(req.Channel), req.Message),
			OperatorID: actor.UserID,
			CreatedAt:  now,
		}
		if req.NextFollowAt != "" {
			activity.NextFollowAt = req.NextFollowAt
		}
		if lead.Status == "new" {
			lead.Status = "following"
		}
		lead.LastActivityAt = leadLastActivityNow
		if req.NextFollowAt != "" {
			lead.NextFollowAt = req.NextFollowAt
		}
		if err := s.leads.CreateActivity(ctx, &activity); err != nil {
			return err
		}
		if err := s.leads.Update(ctx, lead); err != nil {
			return err
		}
		out = &dto.LeadSocialTouchResponse{Activity: leadActivityResponse(&activity), Lead: leadToResponse(lead)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ---- 批次 F4：线索发信（契约 6x 节，移植 Node routes/leads.ts:564-661）----
//
// 顺序固定为：资格校验 → 幂等查重 → 风控限额 → SMTP 派发 → 留痕（台账 / 触点 /
// 跟进 / 线索回写），与 Node dispatchOutboundEmail（server-core.ts:1225-1312）一致。

// SendEmail 从线索发一封真实邮件。
//
// 与 Node 正本的差异（plan 已登记）：mailboxId 由请求传入，指定 D5 邮件中心的账号，
// 发件地址 / 显示名 / SMTP 连接都取账号值（Node 读 users 表的 per-user SMTP 配置）；
// SMTP 错误不再逐码翻译（MailService.Send 已返回中文业务错误）；追踪像素与
// SPF/DKIM 预检不移植。
func (s *leadService) SendEmail(ctx context.Context, actor *ctxs.Principal, id string, req dto.LeadSendEmailRequest) (*dto.LeadSendEmailResponse, error) {
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return nil, err
	}

	// 收件人归一（Node sendEmailSchema 精化后的 recipient 口径）。
	recipient := strings.ToLower(strings.TrimSpace(req.To))

	// ---- 资格校验（prospect-outreach-eligibility.ts 顺序逐字）----
	// 步骤 1：线索存在性 + 可见性 + 删除态（Node 同一分支：404，plan §1.18）。
	lead, err := s.findVisibleLead(ctx, actor, id, leadSocialTouchNotFound)
	if err != nil {
		return nil, err
	}
	if lead.DeletedAt != nil {
		return nil, errs.ErrNotFound.WithMsg(leadSocialTouchNotFound)
	}
	// 步骤 2：归属。只有线索归属业务员本人可以发起真实外联。
	if lead.OwnerID != actor.UserID {
		return nil, errs.ErrForbidden.WithMsg(leadSendNotOwned).WithCode(leadSendNotOwnedCode)
	}
	// 步骤 3：无效态不能发（409 PROSPECT_OUTREACH_DO_NOT_CONTACT）。
	if lead.Status == "invalid" {
		return nil, errs.ErrConflict.WithMsg(leadSendDoNotContact).WithCode(leadSendDoNotContactCode)
	}
	// 步骤 4：收件人必填。
	if recipient == "" {
		return nil, errs.BadRequest(leadSendNoRecipient).WithCode(leadSendRecipientMissCode)
	}
	// 步骤 5：搜客血缘分支。managed = 有 prospect_conversion 来源事件。
	events, err := s.leads.ListConversionSourceEvents(ctx, lead.ID, lead.TeamID, lead.OwnerID)
	if err != nil {
		return nil, err
	}
	var candidate *model.WebsiteOpportunity
	if len(events) > 0 {
		// managed：定位血缘候选并核对资格状态（Go 无 TenantProspect / ProspectCandidate
		// 模型，lifecycle_status / exclusion_mode / queue_state 检查不移植，plan 已登记）。
		candidate, err = s.findLineageCandidate(ctx, lead, events)
		if err != nil {
			return nil, err
		}
		if candidate == nil {
			return nil, errs.ErrConflict.WithMsg(leadSendNotResolved).WithCode(leadSendNotResolvedCode)
		}
		if candidate.OwnerID != lead.OwnerID {
			return nil, errs.ErrConflict.WithMsg(leadSendLineageMismatch).WithCode(leadSendNotResolvedCode)
		}
		if candidate.OutreachState != nil && *candidate.OutreachState == "suppressed" {
			return nil, errs.ErrConflict.WithMsg(leadSendNotActive).WithCode(leadSendNotActiveCode)
		}
	} else {
		// historical：收件目标必须与已保存邮箱一致；发信与响应统一用归一后的已存邮箱。
		saved := strings.ToLower(strings.TrimSpace(lead.Email))
		if saved == "" {
			return nil, errs.BadRequest(leadSendNoSavedContact).WithCode(leadSendNoSavedCode)
		}
		if recipient != saved {
			return nil, errs.BadRequest(leadSendChannelMismatch).WithCode(leadSendChannelCode)
		}
		recipient = saved
	}

	// ---- 幂等查重（dispatchOutboundEmail 前半）----
	ownerID := actor.UserID
	requestID := strings.TrimSpace(req.RequestID)
	if requestID == "" {
		return nil, errs.BadRequest(leadSendReqIDRequired).WithCode(leadSendReqIDRequiredCode)
	}
	payload, err := json.Marshal(map[string]string{
		"entityType": "lead", "entityId": lead.ID,
		"to": recipient, "subject": req.Subject, "body": req.Body,
	})
	if err != nil {
		return nil, errs.ErrInternal
	}
	sum := sha256.Sum256(payload)
	payloadHash := hex.EncodeToString(sum[:])

	prior, err := s.outbound.FindLogByRequest(ctx, ownerID, requestID)
	if err != nil {
		return nil, err
	}
	if prior != nil {
		if prior.PayloadHash != payloadHash {
			return nil, errs.ErrConflict.WithMsg(leadSendIdempotencyMsg).WithCode(leadSendIdempotencyCode)
		}
		if prior.DispatchStatus == "uncertain" || prior.DispatchStatus == "pending" {
			return nil, errs.ErrConflict.WithMsg(leadSendUncertainMsg).WithCode(leadSendUncertainCode)
		}
		// dispatch_status=sent → 幂等重放：不发信、不写新留痕，直接回放上一封。
		return s.replaySendEmail(ctx, actor, lead, prior, recipient, req)
	}

	// ---- 风控限额（三条，文案以「发信保护：」开头；普通 Error → 400）----
	if err := s.checkSendGuards(ctx, ownerID, recipient, time.Now().UTC()); err != nil {
		return nil, err
	}

	// ---- 发件账号与身份 ----
	acc, err := s.mailRepo.GetAccount(ctx, req.MailboxID)
	if err != nil {
		return nil, err
	}
	user, err := s.users.FindByID(ctx, ownerID)
	if err != nil {
		return nil, errs.ErrNotFound.WithMsg(leadSendAccountMissing)
	}
	// 台账编号与 message_id：Node `oel_${uuid}` / `<gj-{uuid}@{域}>`，落库存归一值。
	logID := "oel_" + uuid.NewString()
	rawMessageID := fmt.Sprintf("<gj-%s@%s>", uuid.NewString(), "goodjob-crm.local")
	normalizedMessageID := normalizeMessageIDValue(rawMessageID)
	now := time.Now().UTC()

	// ---- 第一步：先落 pending 台账（独立提交，不进事务）----
	//
	// 这是幂等机制的承重墙：SMTP 结果不能安全确认时，下一次请求必须能靠这行账
	// 判定 uncertain 并阻止重复发送。pending 账若随业务事务回滚，失败现场就丢了，
	// 重试会变成二次真实发信——所以台账先单独落库，业务留痕再进事务。
	log := &model.OutboundEmailLog{
		ID: logID, TeamID: lead.TeamID, OwnerID: ownerID,
		MessageID: normalizedMessageID, EntityType: "lead", EntityID: lead.ID,
		Recipient: recipient, Subject: req.Subject, Source: "manual",
		SentAt: now, CreatedAt: now,
		RequestID: requestID, PayloadHash: payloadHash,
		DispatchStatus: "pending", SenderEmail: acc.Email,
	}
	if err := s.outbound.CreateLog(ctx, log); err != nil {
		return nil, err
	}

	// ---- 第二步：SMTP 派发（走 D5 邮件中心；分层约定：lead service 不碰 SMTP 细节）----
	msg, err := s.mail.Send(ctx, actor, &dto.MailSendReq{
		MailboxID: req.MailboxID,
		To:        recipient,
		Subject:   req.Subject,
		Body:      req.Body,
		EntityID:  lead.ID,
	})
	if err != nil {
		// 派发失败：结果不能安全确认（SMTP 可能已投递），推 uncertain 后原样抛错。
		log.DispatchStatus = "uncertain"
		log.DispatchError = truncateErrText(err.Error())
		if uerr := s.outbound.UpdateLog(ctx, log); uerr != nil {
			return nil, uerr
		}
		return nil, err
	}

	// ---- 第三步：业务留痕（一个事务：台账推 sent + 触点 + 跟进 + 线索回写）----
	log.DispatchStatus = "sent"
	if msg != nil {
		log.MessageID = normalizeMessageIDValue(msg.ID)
	}

	var out *dto.LeadSendEmailResponse
	txErr := s.txs.Transaction(ctx, func(ctx context.Context) error {
		if err := s.outbound.UpdateLog(ctx, log); err != nil {
			return err
		}

		// ---- 留痕 ----
		// 触点先查重放（ownerId + `send:${requestId}`），已存在不再写新触点。
		touchRequestID := "send:" + requestID
		touch, err := s.outbound.FindTouchpoint(ctx, ownerID, touchRequestID)
		if err != nil {
			return err
		}
		replayed := touch != nil
		if touch == nil {
			touch = &model.ProspectTouchpoint{
				ID: "ptp_" + uuid.NewString(), TeamID: lead.TeamID, OwnerID: ownerID,
				// prospectCandidateId 恒空串：Node 在 lead 场景同样不传候选 ID（plan §1.72）。
				ProspectCandidateID: "",
				TenantProspectID:    candidateTenantProspectID(candidate),
				OrganizationID:      candidateOrganizationID(candidate), LeadID: lead.ID,
				Channel: "email", Direction: "outbound", ContactValue: recipient,
				Subject: req.Subject, Content: req.Body, ReplyClassification: "none",
				RequestID: touchRequestID, OccurredAt: now, CreatedAt: now,
				MessageID: log.MessageID, EventType: "send",
			}
			if err := s.outbound.CreateTouchpoint(ctx, touch); err != nil {
				return err
			}
		}

		// 跟进记录只在非重放时落库（Node：仅 !replayedTouchpoint 时 unshift activity）。
		activity := model.LeadActivity{
			ID: "la_" + newLeadUniquePart(), LeadID: lead.ID, Type: "email",
			Content: "邮件发送：" + req.Subject, OperatorID: ownerID,
			NextFollowAt: req.NextFollowAt,
			CreatedAt:    now,
		}
		if !replayed {
			if err := s.leads.CreateActivity(ctx, &activity); err != nil {
				return err
			}
		}

		// 线索回写：lastActivityAt=「刚刚」、status new→following、nextFollowAt 有值才覆盖。
		lead.LastActivityAt = leadLastActivityNow
		if lead.Status == "new" {
			lead.Status = "following"
		}
		if req.NextFollowAt != "" {
			lead.NextFollowAt = req.NextFollowAt
		}
		if err := s.leads.Update(ctx, lead); err != nil {
			return err
		}

		// ---- 响应组装（Node sendOutboundEmail 返回值形状）----
		senderName := acc.Name
		if user.EmailSenderName != "" {
			senderName = user.EmailSenderName
		}
		out = &dto.LeadSendEmailResponse{
			Sent: dto.LeadSentEmail{
				ID: log.ID, Status: log.DispatchStatus, Simulated: false,
				MessageID: log.MessageID, Replayed: replayed,
				From: acc.Email, SenderName: senderName, To: recipient,
				Company: lead.Company, Subject: req.Subject, SentAt: formatJSONTime(now),
			},
			Activity: leadActivityResponse(&activity),
			Lead:     leadToResponse(lead),
			User:     *toUserResponse(user),
		}
		return nil
	})
	if txErr != nil {
		return nil, txErr
	}
	return out, nil
}

// replaySendEmail 组装幂等重放响应：sent 带 replayed=true，回放台账行的字段，
// 不发信、不写任何新数据（Node 重放路径直接返回既有台账 + 线索现状）。
func (s *leadService) replaySendEmail(ctx context.Context, actor *ctxs.Principal, lead *model.Lead,
	prior *model.OutboundEmailLog, recipient string, req dto.LeadSendEmailRequest,
) (*dto.LeadSendEmailResponse, error) {
	user, err := s.users.FindByID(ctx, actor.UserID)
	if err != nil {
		return nil, errs.ErrNotFound.WithMsg(leadSendAccountMissing)
	}
	senderName := user.Name
	if user.EmailSenderName != "" {
		senderName = user.EmailSenderName
	}
	now := time.Now().UTC()
	activity := model.LeadActivity{
		ID: "la_" + newLeadUniquePart(), LeadID: lead.ID, Type: "email",
		Content: "邮件发送：" + req.Subject, OperatorID: actor.UserID,
		CreatedAt: now,
	}
	return &dto.LeadSendEmailResponse{
		Sent: dto.LeadSentEmail{
			ID: prior.ID, Status: prior.DispatchStatus, Simulated: false,
			MessageID: prior.MessageID, Replayed: true,
			From: prior.SenderEmail, SenderName: senderName, To: recipient,
			Company: lead.Company, Subject: prior.Subject, SentAt: formatJSONTime(prior.SentAt),
		},
		Activity: leadActivityResponse(&activity),
		Lead:     leadToResponse(lead),
		User:     *toUserResponse(user),
	}, nil
}

// findLineageCandidate 在 website_opportunities 里定位搜客血缘候选
// （Node prospect-outreach-eligibility.ts 的 website_opportunities 查询）：
// 同团队 + 同归属 +（leadId 命中 或 tenantProspectId 命中来源事件的 externalId /
// rawPayload JSON 的 prospectId）。命中多条取最新一条；都不命中返回 (nil, nil)。
func (s *leadService) findLineageCandidate(ctx context.Context, lead *model.Lead, events []model.LeadSourceEvent) (*model.WebsiteOpportunity, error) {
	// 收集来源事件里的候选定位值：externalId 与 rawPayload JSON 的 prospectId 字段。
	ids := make([]string, 0, len(events)*2)
	for i := range events {
		e := &events[i]
		if e.ExternalID != "" {
			ids = append(ids, e.ExternalID)
		}
		if e.RawPayload != "" {
			var payload struct {
				ProspectID string `json:"prospectId"`
			}
			if json.Unmarshal([]byte(e.RawPayload), &payload) == nil && payload.ProspectID != "" {
				ids = append(ids, payload.ProspectID)
			}
		}
	}

	ops, err := s.opps.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	var best *model.WebsiteOpportunity
	for i := range ops {
		op := &ops[i]
		if op.TeamID != lead.TeamID || op.OwnerID != lead.OwnerID {
			continue
		}
		hit := false
		if op.LeadID != nil && *op.LeadID == lead.ID {
			hit = true
		}
		if !hit && op.TenantProspectID != nil {
			tp := *op.TenantProspectID
			for _, v := range ids {
				if v == tp {
					hit = true
					break
				}
			}
		}
		if !hit {
			continue
		}
		// ListAll 按 created_at DESC 排序，首条命中即最新。
		if best == nil {
			best = op
		}
	}
	return best, nil
}

// checkSendGuards 是发信风控的三条限额（Node sendOutboundEmail 的发信保护），全部
// 在 ListSentLogsSince 一次查询的结果上内存过滤，文案以「发信保护：」开头、按
// 普通 Error 折 400：
//  1. 单业务员单日上限 50 封；
//  2. 同一收件域名 10 分钟窗口上限 5 封；
//  3. 近 7 天样本 ≥20 且退信率 ≥10% 时拦截。
func (s *leadService) checkSendGuards(ctx context.Context, ownerID, recipient string, now time.Time) error {
	logs, err := s.outbound.ListSentLogsSince(ctx, ownerID, now.Add(-7*24*time.Hour))
	if err != nil {
		return err
	}

	// 限额 1：当天（UTC 自然日）派发成功数。
	sentToday := 0
	// 限额 2：同域 10 分钟窗口。
	domain := domainOf(recipient)
	windowStart := now.Add(-10 * time.Minute)
	sameDomainRecent := 0
	// 限额 3：7 天退信率。
	sentWeek := 0
	bouncedWeek := 0
	for i := range logs {
		l := &logs[i]
		sentWeek++
		if l.BouncedAt != nil {
			bouncedWeek++
		}
		if sameDay(l.SentAt, now) {
			sentToday++
		}
		if domain != "" && domainOf(l.Recipient) == domain && l.SentAt.After(windowStart) {
			sameDomainRecent++
		}
	}
	if sentToday >= 50 {
		return errs.BadRequest(fmt.Sprintf(leadSendGuardDaily, sentToday))
	}
	if domain != "" && sameDomainRecent >= 5 {
		return errs.BadRequest(fmt.Sprintf(leadSendGuardDomain, 10, sameDomainRecent))
	}
	if sentWeek >= 20 && bouncedWeek*10 >= sentWeek {
		return errs.BadRequest(fmt.Sprintf(leadSendGuardBounce, 7, bouncedWeek*100/sentWeek))
	}
	return nil
}

// domainOf 抽邮箱的 @ 后缀并小写；非邮箱返回空串。
func domainOf(addr string) string {
	at := strings.LastIndex(addr, "@")
	if at < 0 || at == len(addr)-1 {
		return ""
	}
	return strings.ToLower(addr[at+1:])
}

// sameDay 判断两个时间是否同一 UTC 自然日。
func sameDay(a, b time.Time) bool {
	ay, am, ad := a.UTC().Date()
	by, bm, bd := b.UTC().Date()
	return ay == by && am == bm && ad == bd
}

// normalizeMessageIDValue 复刻 Node normalizeMessageIdValue：去尖括号、转小写。
func normalizeMessageIDValue(v string) string {
	v = strings.TrimPrefix(v, "<")
	v = strings.TrimSuffix(v, ">")
	return strings.ToLower(strings.TrimSpace(v))
}

// truncateErrText 把台账 dispatch_error 截到 1000 字符（Node 的 .slice(0, 1000)）。
func truncateErrText(s string) string {
	r := []rune(s)
	if len(r) > 1000 {
		return string(r[:1000])
	}
	return s
}

// candidateTenantProspectID / candidateOrganizationID 从血缘候选取触点两列；
// 无候选时恒空串。Go 无 TenantProspect 模型，触点的 tenant_prospect_id 只在
// 候选命中时取其列值（plan 已登记的简化）；prospect_candidate_id 恒空串对齐 Node
// lead 场景（Node 同样不传候选 ID）。
func candidateTenantProspectID(op *model.WebsiteOpportunity) string {
	if op == nil || op.TenantProspectID == nil {
		return ""
	}
	return *op.TenantProspectID
}

func candidateOrganizationID(op *model.WebsiteOpportunity) string {
	if op == nil || op.OrganizationID == nil {
		return ""
	}
	return *op.OrganizationID
}

// ---- 批次 2：转化（契约 6a.9，Node routes/leads.ts:108-146 与 663-796）----

// leadNormalizeMatchText 与查重的 entityDuplicateKey 不同口径：仅小写化并去掉
// 全部空白与标点/符号（Node findCustomerMatches 的 normalizedMatchText）。
func leadNormalizeMatchText(s string) string {
	lower := strings.ToLower(s)
	var b strings.Builder
	for _, r := range lower {
		if unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// leadEmailOf 取线索的 email 列值；phone/website 不参与匹配。
func leadEmailOf(l *model.Lead) string {
	return l.Email
}

// leadCustomerMatches 复刻 Node findCustomerMatches：
//
//	候选 = 非 isPublicCustomer && authz.CanSeeOwner(user, customer.ownerId, customer.teamId)；
//	documentContact 小写比对（company 相等 +80「公司名称一致」；含 leadEmail +100
//	「联系邮箱一致」；否则含 @leadDomain +50「邮箱域名一致」）；
//	activeDealCount = 未归档且 stage 不在 {丢单,成交} 的商机数；score>0 才入选，score 降序。
func (s *leadService) leadCustomerMatches(ctx context.Context, actor *ctxs.Principal, lead *model.Lead) ([]dto.LeadCustomerMatch, error) {
	customers, err := s.customers.ListByTeam(ctx, actor.TeamID())
	if err != nil {
		return nil, err
	}
	deals, err := s.deals.ListByTeam(ctx, actor.TeamID())
	if err != nil {
		return nil, err
	}
	// 每客户的活跃商机数。
	activeByCustomer := map[string]int{}
	for i := range deals {
		d := &deals[i]
		if d.ArchivedAt != nil || d.Stage == dealStageLost || d.Stage == dealStageWon {
			continue
		}
		activeByCustomer[d.CustomerID]++
	}

	email := strings.ToLower(strings.TrimSpace(leadEmailOf(lead)))
	atIdx := strings.LastIndex(email, "@")
	leadDomain := ""
	if atIdx >= 0 {
		leadDomain = email[atIdx+1:]
	}
	companyKey := leadNormalizeMatchText(lead.Company)

	matches := make([]dto.LeadCustomerMatch, 0)
	// 负责人姓名一次取齐（Node 该端点的 customer.owner.name；查不到回「未分配」）。
	ownerIDs := make([]string, 0, len(customers))
	for i := range customers {
		if customers[i].OwnerID != "" {
			ownerIDs = append(ownerIDs, customers[i].OwnerID)
		}
	}
	matchOwnerNames := s.namesByIDs(ctx, compactIDs(ownerIDs))
	for i := range customers {
		c := &customers[i]
		if IsPublicCustomer(c) {
			continue
		}
		if !authz.CanSeeOwner(actor, c.OwnerID, c.TeamID) {
			continue
		}
		reasons := make([]string, 0, 3)
		score := 0
		docLower := strings.ToLower(c.DocumentContact)
		if companyKey != "" && leadNormalizeMatchText(c.Company) == companyKey {
			score += 80
			reasons = append(reasons, "公司名称一致")
		}
		if email != "" && strings.Contains(docLower, email) {
			score += 100
			reasons = append(reasons, "联系邮箱一致")
		} else if leadDomain != "" && strings.Contains(docLower, "@"+leadDomain) {
			score += 50
			reasons = append(reasons, "邮箱域名一致")
		}
		if score <= 0 {
			continue
		}
		// 匹配项只需要客户本体 + 负责人姓名；其余派生字段走零值（与 Node
		// 该端点只回客户本体一致）。
		view := CustomerView{Customer: *c, OwnerName: leadOwnerName(matchOwnerNames, c.OwnerID)}
		matches = append(matches, dto.LeadCustomerMatch{
			Customer:        customerResponse(&view),
			Score:           score,
			Reasons:         reasons,
			ActiveDealCount: activeByCustomer[c.ID],
		})
	}
	sort.SliceStable(matches, func(i, j int) bool { return matches[i].Score > matches[j].Score })
	return matches, nil
}

// leadOwnerName 匹配项里的负责人姓名；查不到回「未分配」（Node 的 owner兜底）。
func leadOwnerName(names map[string]string, id string) string {
	if n := names[id]; n != "" {
		return n
	}
	return leadPrevUnassigned
}

// namesByIDs 按 id 批量取姓名。查询失败时返回空映射（姓名退化为兜底文案，
// 与 Node 逐条 getStore().users.find 行为一致——那里查不到也只是 undefined）。
func (s *leadService) namesByIDs(ctx context.Context, ids []string) map[string]string {
	names := map[string]string{}
	if len(ids) == 0 {
		return names
	}
	list, err := s.users.ListByIDs(ctx, ids)
	if err != nil {
		return names
	}
	for _, u := range list {
		names[u.ID] = u.Name
	}
	return names
}

// ConversionPreview 转化预检（Node GET /api/leads/:id/conversion-preview）。
func (s *leadService) ConversionPreview(ctx context.Context, actor *ctxs.Principal, id string) (*dto.LeadConversionPreviewResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	lead, err := s.findVisibleLead(ctx, actor, id, leadSocialTouchNotFound)
	if err != nil {
		return nil, err
	}
	matches, err := s.leadCustomerMatches(ctx, actor, lead)
	if err != nil {
		return nil, err
	}
	return &dto.LeadConversionPreviewResponse{Lead: leadToResponse(lead), CustomerMatches: matches}, nil
}

// Convert 线索转客户（Node POST /api/leads/:id/convert，routes/leads.ts:663-796）。
//
// 三个分支：
//
//  1. 已转回放（lead.status==="converted"）：返回原客户/原商机 + duplicate=true；
//     customer 可能为 null（原客户被删），deal 为空时响应里省略该键。
//  2. PROSPECT 渠道拦截：来源事件 channel==="prospect_conversion" → 409
//     「智能获客线索必须通过候选客户转客户接口确认入库」。
//  3. existing：customerMode==="existing" 时按 customerId 查客户（404 同触达文案），
//     createDeal 时在客户名下建商机（不做查重）；不建商机时 deal 键省略。
//
// 注意：Node 的 convert 没有 create 分支的查重逻辑（直接建新客户），本移植保持一致。
func (s *leadService) Convert(ctx context.Context, actor *ctxs.Principal, id string, req dto.LeadConvertRequest) (*dto.LeadConvertResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	var out *dto.LeadConvertResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		lead, err := s.findVisibleLead(ctx, actor, id, leadSocialTouchNotFound)
		if err != nil {
			return err
		}

		// 分支 1：已转回放。
		if lead.Status == "converted" {
			resp := &dto.LeadConvertResponse{Duplicate: true, Customer: nil}
			if lead.ConvertedCustomerID != "" {
				if c, err := s.customers.GetByID(ctx, lead.ConvertedCustomerID); err == nil {
					view := CustomerView{Customer: *c, OwnerName: leadOwnerName(s.namesByIDs(ctx, []string{c.OwnerID}), c.OwnerID)}
					resp.Customer = ptr(customerResponse(&view))
				}
			}
			if lead.ConvertedDealID != "" {
				if d, err := s.deals.GetByID(ctx, lead.ConvertedDealID); err == nil {
					resp.Deal = ptr(dealToResponse(d))
				}
			}
			resp.Lead = leadToResponse(lead)
			out = resp
			return nil
		}

		// 分支 2：PROSPECT 渠道拦截。
		sourceChannel := firstNonEmpty(lead.SourceChannel, "")
		if sourceChannel == "" && lead.ExternalID != "" {
			if ev, err := s.leads.FindProspectSourceEvent(ctx, lead.SourceType, lead.ExternalID); err == nil && ev != nil {
				sourceChannel = ev.Channel
			}
		}
		if sourceChannel == leadProspectChannel {
			return errs.ErrConflict.WithMsg(leadProspectConvertMsg)
		}

		// 分支 3：existing。
		if req.CustomerMode != "existing" || req.CustomerID == "" {
			return errs.BadRequest("请选择要转入的客户")
		}
		customer, err := s.customers.GetByID(ctx, req.CustomerID)
		if err != nil || customer == nil || customer.TeamID != actor.TeamID() {
			return errs.ErrNotFound.WithMsg(leadSocialTouchNotFound)
		}
		if !authz.CanSeeOwner(actor, customer.OwnerID, customer.TeamID) {
			return errs.ErrNotFound.WithMsg(leadSocialTouchNotFound)
		}

		var deal *model.Deal
		if req.CreateDeal {
			deal, err = s.buildConvertDeal(ctx, actor, lead, customer, req.Deal)
			if err != nil {
				return err
			}
			if err := s.deals.Create(ctx, deal); err != nil {
				return err
			}
		}

		// 线索收尾：status/stage/转化指针/最近动态。
		now := time.Now().UTC()
		lead.Status = "converted"
		lead.Stage = "已转化"
		lead.ConvertedCustomerID = customer.ID
		if deal != nil {
			lead.ConvertedDealID = deal.ID
		} else {
			lead.ConvertedDealID = ""
		}
		lead.LastActivityAt = leadLastActivityNow
		if err := s.leads.Update(ctx, lead); err != nil {
			return err
		}

		// 线索 system 活动：确认并入库。
		content := fmt.Sprintf("确认并入库：关联客户 %s", customer.Company)
		if deal != nil {
			content += fmt.Sprintf("，创建商机 %s", deal.Title)
		}
		if err := s.leads.CreateActivity(ctx, &model.LeadActivity{
			ID:         "la_" + newLeadUniquePart(),
			LeadID:     lead.ID,
			Type:       "system",
			Content:    content,
			OperatorID: actor.UserID,
			CreatedAt:  now,
		}); err != nil {
			return err
		}
		lead.NextFollowAt = ""

		// 商机 created 事件（建了商机才写）。
		if deal != nil {
			toStage := deal.Stage
			if err := s.deals.CreateEvent(ctx, &model.DealEvent{
				ID:           "de_" + newLeadUniquePart(),
				DealID:       deal.ID,
				Type:         "created",
				Content:      fmt.Sprintf("由线索 %s 确认入客户并创建商机", lead.Company),
				OperatorID:   actor.UserID,
				ToStage:      &toStage,
				NextAction:   ptrS(deal.NextAction),
				NextActionAt: ptrS(deal.NextActionAt),
				CreatedAt:    now,
			}); err != nil {
				return err
			}
		}

		view := CustomerView{Customer: *customer, OwnerName: leadOwnerName(s.namesByIDs(ctx, []string{customer.OwnerID}), customer.OwnerID)}
		out = &dto.LeadConvertResponse{
			Lead:      leadToResponse(lead),
			Customer:  ptr(customerResponse(&view)),
			Deal:      nil,
			Duplicate: false,
		}
		if deal != nil {
			out.Deal = ptr(dealToResponse(deal))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// buildConvertDeal 组装转化要建的商机（Node 的 deal 默认值）：
//
//	title=trim||`${lead.company} 采购需求`；stage 询盘；amount=提交了?提交值:
//	(lead.estimatedAmount||quantity*unitPrice)；currency USD；amountType estimate；
//	ownerId/teamId 取客户；nextAction=trim||「确认产品、数量与报价要求」；
//	nextActionAt=lead.nextFollowAt 是 YYYY-MM-DD ? 该日期 : (now+24h 的日期)；
//	expectedCloseAt 空；stageChangedAt now。
func (s *leadService) buildConvertDeal(ctx context.Context, actor *ctxs.Principal,
	lead *model.Lead, customer *model.Customer, input *dto.LeadConvertDealInput) (*model.Deal, error) {
	in := dto.LeadConvertDealInput{}
	if input != nil {
		in = *input
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = strings.TrimSpace(lead.Company) + leadConvertDealTitleSuffix
	}
	amount := 0.0
	if in.Amount != nil {
		amount = *in.Amount
	} else if lead.EstimatedAmount != 0 {
		amount = lead.EstimatedAmount
	} else {
		amount = in.Quantity * in.UnitPrice
	}
	nextAction := strings.TrimSpace(in.NextAction)
	if nextAction == "" {
		nextAction = leadConvertNextAction
	}
	nextActionAt := leadConvertNextActionAt(lead.NextFollowAt, time.Now().UTC())
	stageChanged := time.Now().UTC()

	return &model.Deal{
		ID:              "d_lead_" + newLeadUniquePart(),
		CustomerID:      customer.ID,
		Title:           title,
		Stage:           dealStageInquiry(),
		Product:         strings.TrimSpace(in.Product),
		Quantity:        int(in.Quantity),
		UnitPrice:       in.UnitPrice,
		Amount:          amount,
		Currency:        "USD",
		AmountType:      "estimate",
		OwnerID:         customer.OwnerID,
		TeamID:          customer.TeamID,
		NextAction:      nextAction,
		NextActionAt:    nextActionAt,
		ExpectedCloseAt: "",
		StageChangedAt:  &stageChanged,
		UpdatedAt:       time.Now().UTC(),
	}, nil
}

// leadConvertNextActionAt：nextFollowAt 形如 YYYY-MM-DD 时取前 10 位，
// 否则取 now+24h 的日期部分（Node `new Date(Date.now()+864e5).toISOString().slice(0,10)`）。
func leadConvertNextActionAt(nextFollowAt string, now time.Time) string {
	if len(nextFollowAt) >= 10 && leadDateRE.MatchString(nextFollowAt[:10]) {
		return nextFollowAt[:10]
	}
	return now.Add(24 * time.Hour).Format("2006-01-02")
}

// dealStageInquiry：商机初始阶段「询盘」（customer_pipeline.go 的 dealStageWon/Lost
// 同族；为避免与该文件的常量重名，这里用函数形式）。
func dealStageInquiry() string { return "询盘" }

// ptr / ptrS：取地址小工具（转化的可选键省略需要指针）。
func ptr[T any](v T) *T { return &v }

func ptrS(s string) *string { return &s }
