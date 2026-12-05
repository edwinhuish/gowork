package model

import "time"

// WebsiteOpportunity 映射 website_opportunities 表（沿用 Node 原库，本服务只读）。
//
// 列名与 Node mysql-store.ts 的建表/ensureColumn 一致；可空列统一用指针，
// 具体「空值输出 ""、null 还是缺键」由 service 复刻 loadWebsiteOpportunities 的口径决定。
// 八个 *_json 列是 JSON 文本，service 原样透传，不在 Go 里重建 TS 结构。
type WebsiteOpportunity struct {
	ID          string  `gorm:"column:id;primaryKey" json:"id"`
	Company     string  `gorm:"column:company" json:"company"`
	Business    *string `gorm:"column:business" json:"business"`
	Country     *string `gorm:"column:country" json:"country"`
	Website     *string `gorm:"column:website" json:"website"`
	Contact     *string `gorm:"column:contact" json:"contact"`
	ContactInfo *string `gorm:"column:contact_info" json:"contactInfo"`
	Description *string `gorm:"column:description" json:"description"`

	OwnerID string  `gorm:"column:owner_id" json:"ownerId"`
	TeamID  string  `gorm:"column:team_id" json:"teamId"`
	Status  *string `gorm:"column:status" json:"status"`

	CustomerID *string `gorm:"column:customer_id" json:"customerId"`
	DealID     *string `gorm:"column:deal_id" json:"dealId"`
	LeadID     *string `gorm:"column:lead_id" json:"leadId"`

	ParseMode   *string `gorm:"column:parse_mode" json:"parseMode"`
	Source      *string `gorm:"column:source" json:"source"`
	SourceLabel *string `gorm:"column:source_label" json:"sourceLabel"`

	SourceEvidenceJSON            *string `gorm:"column:source_evidence_json" json:"sourceEvidenceJson"`
	ExtractedContactsJSON         *string `gorm:"column:extracted_contacts_json" json:"extractedContactsJson"`
	ContactEnrichmentAttemptsJSON *string `gorm:"column:contact_enrichment_attempts_json" json:"contactEnrichmentAttemptsJson"`
	VerificationReportJSON        *string `gorm:"column:verification_report_json" json:"verificationReportJson"`
	SearchReportJSON              *string `gorm:"column:search_report_json" json:"searchReportJson"`
	ScorecardJSON                 *string `gorm:"column:scorecard_json" json:"scorecardJson"`

	Confidence *int `gorm:"column:confidence" json:"confidence"`

	LastDevelopmentEmailAt      *time.Time `gorm:"column:last_development_email_at" json:"lastDevelopmentEmailAt"`
	LastDevelopmentEmailSubject *string    `gorm:"column:last_development_email_subject" json:"lastDevelopmentEmailSubject"`
	LastDevelopmentEmailTo      *string    `gorm:"column:last_development_email_to" json:"lastDevelopmentEmailTo"`

	VerifiedAt      *time.Time `gorm:"column:verified_at" json:"verifiedAt"`
	StatusChangedAt *time.Time `gorm:"column:status_changed_at" json:"statusChangedAt"`
	ExcludedReason  *string    `gorm:"column:excluded_reason" json:"excludedReason"`

	ShortlistedAt          *time.Time `gorm:"column:shortlisted_at" json:"shortlistedAt"`
	ShortlistedBy          *string    `gorm:"column:shortlisted_by" json:"shortlistedBy"`
	ShortlistSourceRunID   *string    `gorm:"column:shortlist_source_run_id" json:"shortlistSourceRunId"`
	TenantProspectID       *string    `gorm:"column:tenant_prospect_id" json:"tenantProspectId"`
	OrganizationID         *string    `gorm:"column:organization_id" json:"organizationId"`
	CoverageClassification *string    `gorm:"column:coverage_classification" json:"coverageClassification"`
	CoverageQueueState     *string    `gorm:"column:coverage_queue_state" json:"coverageQueueState"`
	CoverageReasonCode     *string    `gorm:"column:coverage_reason_code" json:"coverageReasonCode"`

	LastTouchpointAt        *time.Time `gorm:"column:last_touchpoint_at" json:"lastTouchpointAt"`
	LastTouchpointChannel   *string    `gorm:"column:last_touchpoint_channel" json:"lastTouchpointChannel"`
	LastReplyClassification *string    `gorm:"column:last_reply_classification" json:"lastReplyClassification"`
	NextFollowAt            *string    `gorm:"column:next_follow_at" json:"nextFollowAt"`
	OutreachState           *string    `gorm:"column:outreach_state" json:"outreachState"`

	InvalidContactChannelsJSON    *string `gorm:"column:invalid_contact_channels_json" json:"invalidContactChannelsJson"`
	WebsiteProbeAttemptsJSON      *string `gorm:"column:website_probe_attempts_json" json:"websiteProbeAttemptsJson"`
	WebsiteDiscoveryAttemptsJSON  *string `gorm:"column:website_discovery_attempts_json" json:"websiteDiscoveryAttemptsJson"`
	IdentityBootstrapAttemptsJSON *string `gorm:"column:identity_bootstrap_attempts_json" json:"identityBootstrapAttemptsJson"`

	LastOpenedAt  *time.Time `gorm:"column:last_opened_at" json:"lastOpenedAt"`
	LastClickedAt *time.Time `gorm:"column:last_clicked_at" json:"lastClickedAt"`
	OpenCount     *int       `gorm:"column:open_count" json:"openCount"`
	ClickCount    *int       `gorm:"column:click_count" json:"clickCount"`

	CreatedAt time.Time `gorm:"column:created_at" json:"createdAt"`
}

// TableName 固定表名。
func (WebsiteOpportunity) TableName() string { return "website_opportunities" }
