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
