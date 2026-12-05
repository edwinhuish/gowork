package dto

import "encoding/json"

// WebsiteOpportunityList 是 GET /api/tools/website-opportunities 的响应体。
// 形状对齐前端 modules/models.ts 的 `{ opportunities?: WebsiteOpportunity[] }`。
type WebsiteOpportunityList struct {
	Opportunities []WebsiteOpportunity `json:"opportunities"`
}

// WebsiteOpportunity 对齐前端同名类型与 Node loadWebsiteOpportunities 的序列化口径。
//
// 多值 JSON 列（sourceEvidence 等）用 json.RawMessage 原样透传数据库文本，
// 不在 Go 里重建 TS 结构；语义与默认值见契约 6r 节。
type WebsiteOpportunity struct {
	ID          string  `json:"id"`
	Company     string  `json:"company"`
	Business    *string `json:"business"`
	Country     *string `json:"country"`
	Website     *string `json:"website"`
	Contact     *string `json:"contact"`
	ContactInfo *string `json:"contactInfo"`
	Description *string `json:"description"`
	Status      *string `json:"status"`

	ResearchRunning bool `json:"researchRunning"`

	// ownerId / teamId 前端用于判断「是否本人」（canWrite、深挖按钮），必须输出。
	OwnerID string `json:"ownerId"`
	TeamID  string `json:"teamId"`

	CustomerID *string `json:"customerId,omitempty"`
	DealID     *string `json:"dealId,omitempty"`
	LeadID     *string `json:"leadId,omitempty"`

	ParseMode   string  `json:"parseMode"`
	Source      *string `json:"source,omitempty"`
	SourceLabel *string `json:"sourceLabel,omitempty"`

	SourceEvidence            json.RawMessage `json:"sourceEvidence"`
	ExtractedContacts         json.RawMessage `json:"extractedContacts"`
	ContactEnrichmentAttempts json.RawMessage `json:"contactEnrichmentAttempts"`
	VerificationReport        json.RawMessage `json:"verificationReport,omitempty"`
	SearchReport              json.RawMessage `json:"searchReport,omitempty"`
	Scorecard                 json.RawMessage `json:"scorecard,omitempty"`
	InvalidContactChannels    json.RawMessage `json:"invalidContactChannels"`
	WebsiteProbeAttempts      json.RawMessage `json:"websiteProbeAttempts"`
	WebsiteDiscoveryAttempts  json.RawMessage `json:"websiteDiscoveryAttempts"`
	IdentityBootstrapAttempts json.RawMessage `json:"identityBootstrapAttempts"`

	Confidence *int `json:"confidence,omitempty"`

	LastDevelopmentEmailAt      string `json:"lastDevelopmentEmailAt"`
	LastDevelopmentEmailSubject string `json:"lastDevelopmentEmailSubject"`
	LastDevelopmentEmailTo      string `json:"lastDevelopmentEmailTo"`

	VerifiedAt             string  `json:"verifiedAt"`
	StatusChangedAt        string  `json:"statusChangedAt"`
	ExcludedReason         string  `json:"excludedReason"`
	ShortlistedAt          *string `json:"shortlistedAt,omitempty"`
	ShortlistedBy          *string `json:"shortlistedBy,omitempty"`
	ShortlistSourceRunID   *string `json:"shortlistSourceRunId,omitempty"`
	TenantProspectID       *string `json:"tenantProspectId,omitempty"`
	OrganizationID         *string `json:"organizationId,omitempty"`
	CoverageClassification *string `json:"coverageClassification,omitempty"`
	CoverageQueueState     *string `json:"coverageQueueState,omitempty"`
	CoverageReasonCode     string  `json:"coverageReasonCode"`

	LastTouchpointAt        string  `json:"lastTouchpointAt"`
	LastTouchpointChannel   *string `json:"lastTouchpointChannel,omitempty"`
	LastReplyClassification *string `json:"lastReplyClassification,omitempty"`
	NextFollowAt            string  `json:"nextFollowAt"`
	OutreachState           string  `json:"outreachState"`

	LastOpenedAt  string `json:"lastOpenedAt"`
	LastClickedAt string `json:"lastClickedAt"`
	OpenCount     int    `json:"openCount"`
	ClickCount    int    `json:"clickCount"`

	CreatedAt string `json:"createdAt"`

	// EmailEligibility 是发信资格灯，由服务端算好供清单行直接渲染。
	EmailEligibility *ProspectEmailEligibility `json:"emailEligibility,omitempty"`
}

// ProspectEmailEligibility 对齐前端 `WebsiteOpportunity["emailEligibility"]`：
// 三态徽标 ready / missing_email / blocked，附原始原因码与展示文案。
type ProspectEmailEligibility struct {
	Ready     bool   `json:"ready"`
	State     string `json:"state"`
	Label     string `json:"label"`
	Code      string `json:"code"`
	Message   string `json:"message"`
	Recipient string `json:"recipient"`
}
