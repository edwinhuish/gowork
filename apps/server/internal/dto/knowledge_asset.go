package dto

// 知识库素材列表的对外形状，对齐 Node routes/knowledge-exams.ts 的
// GET /api/knowledge/assets：每个素材带上当前身份可见的关联订单。

// KnowledgeAssetList 对应 GET /api/knowledge/assets 的响应。
type KnowledgeAssetList struct {
	Assets []KnowledgeAsset `json:"assets"`
}

// KnowledgeAsset 是知识库素材的对外形状。
//
// category / status / version 在库里可为 NULL，Node 原样透出 null；其余字符串
// 字段在 Node 侧都有兜底值（见 service/knowledgeAssetFromModel）。
type KnowledgeAsset struct {
	ID             string   `json:"id"`
	Title          string   `json:"title"`
	Category       *string  `json:"category"`
	Status         *string  `json:"status"`
	OwnerID        string   `json:"ownerId"`
	TeamID         string   `json:"teamId"`
	Version        *string  `json:"version"`
	SourceType     string   `json:"sourceType"`
	SourceURL      string   `json:"sourceUrl"`
	ShareCode      string   `json:"shareCode"`
	FileType       string   `json:"fileType"`
	Description    string   `json:"description"`
	Tags           []string `json:"tags"`
	AccessCount    int      `json:"accessCount"`
	Verified       bool     `json:"verified"`
	ArchivedReason string   `json:"archivedReason"`
	// 时间字段在 Node 侧无值时是 undefined（键不存在），所以这里带 omitempty。
	LastAccessedAt *string `json:"lastAccessedAt,omitempty"`
	CreatedAt      *string `json:"createdAt,omitempty"`
	UpdatedAt      *string `json:"updatedAt,omitempty"`

	LinkedOrders     []KnowledgeAssetLinkedOrder `json:"linkedOrders"`
	LinkedOrderCount int                         `json:"linkedOrderCount"`
}

// KnowledgeAssetLinkedOrder 是素材关联的订单摘要（已按订单可见性过滤）。
type KnowledgeAssetLinkedOrder struct {
	ID             string `json:"id"`
	OrderNo        string `json:"orderNo"`
	CompanyOrderNo string `json:"companyOrderNo"`
	Status         string `json:"status"`
	Kind           string `json:"kind"`
}
