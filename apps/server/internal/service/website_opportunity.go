package service

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/authz"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// 本文件移植 Node routes/organizations.ts 的 GET /api/tools/website-opportunities。
// 契约见 docs/contracts/api.md 6r 节。
//
// 已知降级（四条，全部写进契约 6r，勿在别处「顺手补齐」）：
//  1. researchRunning 恒 false：Go 侧没有 engine_jobs 的 research 运行态查询。
//  2. 不执行 expireContactEnrichmentAttempt 的写库副作用（列表纯只读）。
//  3. 不执行 reloadProspectCandidates（Go 直接读库，没有内存 store 需要回填）。
//  4. scorecard / verificationReport 不重算：库里有的原样透传，没有就缺键（Node 每次
//     求值都会重建这两块，Go 不在列表路径上复刻 800 行评分/核验算法）；organizationId
//     不做 canonicalOrganizationId 归一，原值透传。
//
// searchReport 是唯一例外：它无副作用且口径短，这里按 Node 的 prospectSearchReport
// 复刻（含 normalizeWebsite），证据块缺失时前端也能拿到摘要。

// WebsiteOpportunityService 是网站商机的业务入口。
type WebsiteOpportunityService interface {
	List(ctx context.Context, actor *ctxs.Principal) (dto.WebsiteOpportunityList, error)
}

type websiteOpportunityService struct {
	opportunities repository.WebsiteOpportunityRepository
}

// NewWebsiteOpportunityService 构造网站商机服务。
func NewWebsiteOpportunityService(opportunities repository.WebsiteOpportunityRepository) WebsiteOpportunityService {
	return &websiteOpportunityService{opportunities: opportunities}
}

func (s *websiteOpportunityService) List(ctx context.Context, actor *ctxs.Principal) (dto.WebsiteOpportunityList, error) {
	if actor == nil || actor.UserID == "" {
		return dto.WebsiteOpportunityList{}, errs.ErrUnauthorized
	}

	all, err := s.opportunities.ListAll(ctx)
	if err != nil {
		return dto.WebsiteOpportunityList{}, fmt.Errorf("读取网站商机: %w", err)
	}

	list := make([]dto.WebsiteOpportunity, 0, len(all))
	for i := range all {
		item := all[i]
		if !authz.CanSeeOwner(actor, item.OwnerID, item.TeamID) {
			continue
		}
		list = append(list, websiteOpportunityFromModel(&item))
	}
	return dto.WebsiteOpportunityList{Opportunities: list}, nil
}

func websiteOpportunityFromModel(m *model.WebsiteOpportunity) dto.WebsiteOpportunity {
	out := dto.WebsiteOpportunity{
		ID:          m.ID,
		Company:     m.Company,
		Business:    m.Business,
		Country:     m.Country,
		Website:     m.Website,
		Contact:     m.Contact,
		ContactInfo: m.ContactInfo,
		Description: m.Description,
		Status:      m.Status,

		OwnerID: m.OwnerID,
		TeamID:  m.TeamID,

		// researchRunning 恒 false：见文件头降级 1。
		ResearchRunning: false,

		CustomerID:  m.CustomerID,
		DealID:      m.DealID,
		LeadID:      m.LeadID,
		ParseMode:   withDefaultString(m.ParseMode, "rule"),
		Source:      m.Source,
		SourceLabel: m.SourceLabel,

		SourceEvidence:            rawJSONOrEmptyArray(m.SourceEvidenceJSON),
		ExtractedContacts:         rawJSONOrEmptyArray(m.ExtractedContactsJSON),
		ContactEnrichmentAttempts: rawJSONOrEmptyArray(m.ContactEnrichmentAttemptsJSON),
		VerificationReport:        rawJSONOrNil(m.VerificationReportJSON),
		SearchReport:              rawJSONOrNil(m.SearchReportJSON),
		Scorecard:                 rawJSONOrNil(m.ScorecardJSON),
		InvalidContactChannels:    rawJSONOrEmptyArray(m.InvalidContactChannelsJSON),
		WebsiteProbeAttempts:      rawJSONOrEmptyArray(m.WebsiteProbeAttemptsJSON),
		WebsiteDiscoveryAttempts:  rawJSONOrEmptyArray(m.WebsiteDiscoveryAttemptsJSON),
		IdentityBootstrapAttempts: rawJSONOrEmptyArray(m.IdentityBootstrapAttemptsJSON),

		Confidence: m.Confidence,

		LastDevelopmentEmailAt:      formatModelTime(m.LastDevelopmentEmailAt),
		LastDevelopmentEmailSubject: derefString(m.LastDevelopmentEmailSubject),
		LastDevelopmentEmailTo:      derefString(m.LastDevelopmentEmailTo),

		VerifiedAt:             formatModelTime(m.VerifiedAt),
		StatusChangedAt:        formatModelTime(m.StatusChangedAt),
		ExcludedReason:         derefString(m.ExcludedReason),
		ShortlistedAt:          formatOptionalJSONTime(m.ShortlistedAt),
		ShortlistedBy:          m.ShortlistedBy,
		ShortlistSourceRunID:   m.ShortlistSourceRunID,
		TenantProspectID:       m.TenantProspectID,
		OrganizationID:         m.OrganizationID,
		CoverageClassification: m.CoverageClassification,
		CoverageQueueState:     m.CoverageQueueState,
		CoverageReasonCode:     derefString(m.CoverageReasonCode),

		LastTouchpointAt:        formatModelTime(m.LastTouchpointAt),
		LastTouchpointChannel:   m.LastTouchpointChannel,
		LastReplyClassification: m.LastReplyClassification,
		NextFollowAt:            derefString(m.NextFollowAt),
		OutreachState:           withDefaultString(m.OutreachState, "uncontacted"),

		LastOpenedAt:  formatModelTime(m.LastOpenedAt),
		LastClickedAt: formatModelTime(m.LastClickedAt),
		OpenCount:     withDefaultInt(m.OpenCount, 0),
		ClickCount:    withDefaultInt(m.ClickCount, 0),

		CreatedAt: formatModelTime(&m.CreatedAt),
	}

	// 搜索报告：库里没有就按 Node prospectSearchReport 从证据块派生。
	if len(out.SearchReport) == 0 {
		out.SearchReport = prospectSearchReport(out)
	}
	out.EmailEligibility = evaluateProspectEmailEligibility(out)
	return out
}

// rawJSONOrEmptyArray 把 JSON 文本原样透传；空值回 `[]`（对齐 Node 的 `: []`）。
func rawJSONOrEmptyArray(raw *string) json.RawMessage {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return json.RawMessage("[]")
	}
	return json.RawMessage(*raw)
}

// rawJSONOrNil 把 JSON 文本原样透传；空值返回 nil，序列化时按 `omitempty` 缺键
// （对齐 Node 的 `|| undefined`）。
func rawJSONOrNil(raw *string) json.RawMessage {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil
	}
	return json.RawMessage(*raw)
}

// formatModelTime 对齐 Node 的 `row.x instanceof Date ? toISOString() : row.x || ""`。
func formatModelTime(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return formatJSONTime(*t)
}

// prospectSearchReport 复刻 Node prospectSearchReport（server-core.ts）：
// 证据块为空时给「来源待补全」摘要，联系方式的来源只看 contactInfo + 佐证来源。
func prospectSearchReport(o dto.WebsiteOpportunity) json.RawMessage {
	type checkedSource struct {
		URL            string   `json:"url"`
		Title          string   `json:"title"`
		Authenticity   string   `json:"authenticity"`
		VerifiedFields []string `json:"verifiedFields"`
		Finding        string   `json:"finding"`
	}
	type contactFinding struct {
		Status    string `json:"status"`
		Value     string `json:"value"`
		SourceURL string `json:"sourceUrl"`
	}
	type report struct {
		Summary            string          `json:"summary"`
		SourceAuthenticity string          `json:"sourceAuthenticity"`
		VerifiedFields     []string        `json:"verifiedFields"`
		CheckedSources     []checkedSource `json:"checkedSources"`
		ContactFinding     contactFinding  `json:"contactFinding"`
		NextAction         string          `json:"nextAction"`
	}

	var evidence []struct {
		ProviderID      string   `json:"providerId"`
		OfficialWebsite string   `json:"officialWebsite"`
		SourceURL       string   `json:"sourceUrl"`
		FetchedAt       string   `json:"fetchedAt"`
		EvidenceSummary string   `json:"evidenceSummary"`
		MatchedFields   []string `json:"matchedFields"`
		SourceLevel     string   `json:"sourceLevel"`
	}
	_ = json.Unmarshal(o.SourceEvidence, &evidence)

	verifiedSeen := map[string]bool{}
	verifiedFields := make([]string, 0)
	for i := range evidence {
		for _, f := range evidence[i].MatchedFields {
			if !verifiedSeen[f] {
				verifiedSeen[f] = true
				verifiedFields = append(verifiedFields, f)
			}
		}
	}

	// 佐证来源：extractedContacts[].corroboratedSources[].evidenceUrl。
	var contacts []struct {
		Emails              []string `json:"emails"`
		CorroboratedSources []struct {
			EvidenceURL string `json:"evidenceUrl"`
		} `json:"corroboratedSources"`
	}
	_ = json.Unmarshal(o.ExtractedContacts, &contacts)
	contactSources := make([]string, 0)
	for i := range contacts {
		for _, s := range contacts[i].CorroboratedSources {
			if s.EvidenceURL != "" {
				contactSources = append(contactSources, s.EvidenceURL)
			}
		}
	}

	limit := len(evidence)
	if limit > 20 {
		limit = 20
	}
	checked := make([]checkedSource, 0, limit)
	for i := 0; i < limit; i++ {
		e := evidence[i]
		title := e.ProviderID
		if title == "" {
			title = derefString(o.SourceLabel)
		}
		if title == "" {
			title = "公开来源"
		}
		finding := e.EvidenceSummary
		if finding == "" {
			finding = "公开来源记录"
		}
		authenticity := "search_result"
		if e.SourceLevel == "official" {
			authenticity = "official"
		} else if e.SourceLevel == "corroborated" {
			authenticity = "reputable_directory"
		}
		fields := e.MatchedFields
		if fields == nil {
			fields = []string{}
		}
		checked = append(checked, checkedSource{
			// 对齐 Node normalizeWebsite：空串保持空串，没有协议就补 https://。
			URL:            normalizeWebsite(firstNonBlank(e.SourceURL, e.OfficialWebsite)),
			Title:          title,
			Authenticity:   authenticity,
			VerifiedFields: fields,
			Finding:        finding,
		})
	}

	sourceAuthenticity := "unknown"
	hasOfficial := false
	for i := range checked {
		if checked[i].Authenticity == "official" {
			hasOfficial = true
			break
		}
	}
	switch {
	case hasOfficial:
		sourceAuthenticity = "official_confirmed"
	case len(checked) >= 2:
		sourceAuthenticity = "multi_source_supported"
	case len(checked) == 1:
		sourceAuthenticity = "single_source_supported"
	}

	contactInfo := strings.TrimSpace(derefString(o.ContactInfo))
	hasContact := contactInfo != "" && len(contactSources) > 0

	parts := make([]string, 0, 3)
	if len(checked) > 0 {
		parts = append(parts, fmt.Sprintf("已核验 %d 个来源", len(checked)))
	} else {
		parts = append(parts, "来源待补全")
	}
	if len(verifiedFields) > 0 {
		parts = append(parts, "字段："+strings.Join(verifiedFields, "、"))
	}
	if hasContact {
		parts = append(parts, "联系方式有来源")
	} else {
		parts = append(parts, "联系方式待补")
	}

	value := ""
	firstContactSource := ""
	if hasContact {
		value = contactInfo
		firstContactSource = contactSources[0]
	}
	findingStatus := "missing"
	nextAction := "优先补充公开联系方式"
	if hasContact {
		findingStatus = "source_confirmed"
		nextAction = "复核来源后可加入搜客清单"
	}

	payload := report{
		Summary:            strings.Join(parts, "；"),
		SourceAuthenticity: sourceAuthenticity,
		VerifiedFields:     verifiedFields,
		CheckedSources:     checked,
		ContactFinding: contactFinding{
			Status:    findingStatus,
			Value:     value,
			SourceURL: firstContactSource,
		},
		NextAction: nextAction,
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return json.RawMessage("{}")
	}
	return encoded
}

// evaluateProspectEmailEligibility 复刻 Node 的发信资格灯三态（无副作用、不抛错）。
//
// Go 侧没有 tenantProspects 与人工批准记录，因此只保留 Node 分支里**不依赖那些数据**的部分：
// 缺邮箱 → missing_email；已同步/已排除/已抑制 → blocked；其余 → ready。
// 与 Node 的差异写进契约 6r 节。
func evaluateProspectEmailEligibility(o dto.WebsiteOpportunity) *dto.ProspectEmailEligibility {
	recipient := firstEmail(
		o.LastDevelopmentEmailTo,
		derefString(o.ContactInfo),
		derefString(o.Contact),
		extractedEmails(o.ExtractedContacts),
	)
	if recipient == "" {
		return &dto.ProspectEmailEligibility{
			Ready:     false,
			State:     "missing_email",
			Label:     "缺邮箱",
			Code:      "PROSPECT_OUTREACH_RECIPIENT_MISSING",
			Message:   "该候选还没有可用邮箱，先补全联系方式",
			Recipient: "",
		}
	}
	status := derefString(o.Status)
	outreachState := o.OutreachState
	if status == "synced" {
		return blockedEligibility("PROSPECT_OUTREACH_NOT_ACTIVE", "候选已转为线索，请通过线索或客户发起外联")
	}
	if status == "excluded" || outreachState == "suppressed" {
		return blockedEligibility("PROSPECT_OUTREACH_NOT_ACTIVE", "搜客对象当前处于排除、抑制或不可联系状态")
	}
	return &dto.ProspectEmailEligibility{
		Ready:     true,
		State:     "ready",
		Label:     "可发信",
		Code:      "READY",
		Message:   "可直接发信",
		Recipient: recipient,
	}
}

func blockedEligibility(code, message string) *dto.ProspectEmailEligibility {
	return &dto.ProspectEmailEligibility{
		Ready:     false,
		State:     "blocked",
		Label:     "已抑制",
		Code:      code,
		Message:   message,
		Recipient: "",
	}
}

func extractedEmails(raw json.RawMessage) string {
	var contacts []struct {
		Emails []string `json:"emails"`
	}
	if len(raw) == 0 {
		return ""
	}
	if err := json.Unmarshal(raw, &contacts); err != nil {
		return ""
	}
	parts := make([]string, 0, len(contacts))
	for i := range contacts {
		if len(contacts[i].Emails) > 0 {
			parts = append(parts, strings.Join(contacts[i].Emails, " "))
		}
	}
	return strings.Join(parts, " ")
}

func firstNonBlank(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// normalizeWebsite 对齐 Node normalizeWebsite：空串原样返回，缺协议补 https://。
func normalizeWebsite(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(trimmed), "http://") ||
		strings.HasPrefix(strings.ToLower(trimmed), "https://") {
		return trimmed
	}
	return "https://" + trimmed
}

// emailPattern 对齐 Node 的 /[A-Z0-9._%+-]+@[A-Z0-9.-]+\.[A-Z]{2,}/iu。
var emailPattern = regexp.MustCompile(`(?i)[A-Z0-9._%+\-]+@[A-Z0-9.\-]+\.[A-Z]{2,}`)

// firstEmail 按 Node firstEmail 的次序取第一个匹配的邮箱；空串表示没有。
func firstEmail(values ...string) string {
	for _, value := range values {
		if match := emailPattern.FindString(value); match != "" {
			return strings.TrimSpace(match)
		}
	}
	return ""
}
