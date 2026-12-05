package dto

// AiModelConfigResponse 是 GET /api/tools/ai-config 单条配置的形状。
//
// 字段与前端 models.ts 的 AiModelConfig 逐字段对应，**每个键恒存在**（不打 omitempty）：
// 前端按 string / number / boolean 直接读取，空值一律由 service 兜底成 ""/0/默认值。
// apiKey 已打码（**** + 后 4 位），hasApiKey 告诉前端原始值是否存在。
type AiModelConfigResponse struct {
	ID                     string  `json:"id"`
	Provider               string  `json:"provider"`
	Protocol               string  `json:"protocol"`
	Name                   string  `json:"name"`
	BaseURL                string  `json:"baseUrl"`
	Model                  string  `json:"model"`
	APIKey                 string  `json:"apiKey"`
	HasAPIKey              bool    `json:"hasApiKey"`
	Enabled                bool    `json:"enabled"`
	Temperature            float64 `json:"temperature"`
	UseLeadFinder          bool    `json:"useLeadFinder"`
	UseWebsiteParse        bool    `json:"useWebsiteParse"`
	UseScoring             bool    `json:"useScoring"`
	UseEmailDraft          bool    `json:"useEmailDraft"`
	UseExam                bool    `json:"useExam"`
	LastTestAt             string  `json:"lastTestAt"`
	LastTestStatus         string  `json:"lastTestStatus"`
	LastTestMessage        string  `json:"lastTestMessage"`
	WebSearchStatus        string  `json:"webSearchStatus"`
	WebSearchTestAt        string  `json:"webSearchTestAt"`
	WebSearchTestMessage   string  `json:"webSearchTestMessage"`
	WebSearchCitationCount int     `json:"webSearchCitationCount"`
	OwnerID                string  `json:"ownerId"`
	TeamID                 string  `json:"teamId"`
	UpdatedAt              string  `json:"updatedAt"`
}

// AiConfigResponse 是 GET /api/tools/ai-config 的响应体。
//
// config 为当前选中的配置（无可用配置时 null），configs 为本人全部配置（空表为 []）。
type AiConfigResponse struct {
	Config  *AiModelConfigResponse  `json:"config"`
	Configs []AiModelConfigResponse `json:"configs"`
}
