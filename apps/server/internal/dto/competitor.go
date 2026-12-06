package dto

// CompetitorResponse 是竞争对手列表里的一行，对齐前端 models.ts 的 Competitor。
//
// Node loadCompetitors 对可空列不做 `|| ""` 兜底，NULL 原样输出，
// 因此除 company / ownerId / teamId 外统一用指针，空值序列化为 null。
// 库列名与线上字段不同：threat_level → threatLevel、competing_products → competingProducts、
// our_strategy → ourStrategy。
type CompetitorResponse struct {
	ID      string  `json:"id"`
	Company string  `json:"company"`
	Country *string `json:"country"`
	Segment *string `json:"segment"`

	ThreatLevel *string `json:"threatLevel"`
	Website     *string `json:"website"`

	Strengths  *string `json:"strengths"`
	Weaknesses *string `json:"weaknesses"`

	CompetingProducts *string `json:"competingProducts"`
	OurStrategy       *string `json:"ourStrategy"`

	OwnerID string `json:"ownerId"`
	TeamID  string `json:"teamId"`

	UpdatedAt *string `json:"updatedAt"`
}

// CompetitorListResponse 是 GET /api/competitors 的响应体：{competitors: [...]}。
type CompetitorListResponse struct {
	Competitors []CompetitorResponse `json:"competitors"`
}

// ---- 写端点入参与响应（契约 6g.3，Node routes/workspace.ts:1227-1266）----

// CompetitorCreateRequest 是 POST /api/competitors 的入参：company 必填，
// 其余缺省 ""（threatLevel 缺省 medium）。枚举校验在 service 层。
type CompetitorCreateRequest struct {
	Company           string  `json:"company" binding:"required,min=1"`
	Country           *string `json:"country,omitempty"`
	Segment           *string `json:"segment,omitempty"`
	ThreatLevel       *string `json:"threatLevel,omitempty"`
	Website           *string `json:"website,omitempty"`
	Strengths         *string `json:"strengths,omitempty"`
	Weaknesses        *string `json:"weaknesses,omitempty"`
	CompetingProducts *string `json:"competingProducts,omitempty"`
	OurStrategy       *string `json:"ourStrategy,omitempty"`
}

// CompetitorThreatRequest 是 PATCH /api/competitors/{id}/threat 的入参。
type CompetitorThreatRequest struct {
	ThreatLevel string `json:"threatLevel" binding:"required,min=1"`
}

// ValidateCompetitorThreatLevel 校验威胁等级枚举（Node z.enum(["high","medium","low"])）。
func ValidateCompetitorThreatLevel(v string) bool {
	return v == "high" || v == "medium" || v == "low"
}

// CompetitorWriteResponse 是竞品写端点的响应体：{competitor}。
type CompetitorWriteResponse struct {
	Competitor CompetitorResponse `json:"competitor"`
}
