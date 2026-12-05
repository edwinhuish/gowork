package service

import (
	"context"
	"fmt"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// AiConfigService 负责 AI 模型配置的只读查询：取本人配置 → 映射 publicAiConfig → 选出 config。
//
// 对齐 Node tools.ts 的 GET /api/tools/ai-config（packages/backend/src/routes/tools.ts:602-604）：
//
//	app.get("/api/tools/ai-config", requireAuth, (req, res) => {
//	  const configs = getAiConfigs(req.user!);
//	  const config = getAiConfig(req.user!);
//	  res.json({ config: config ? publicAiConfig(config) : null, configs: configs.map(publicAiConfig) });
//	});
//
// 归属是**本人配置**（ownerId === user.id），不是 canSeeOwner：同团队的他人配置也不可见。
type AiConfigService interface {
	// Get 返回当前身份的 {config, configs}。
	Get(ctx context.Context, actor *ctxs.Principal) (dto.AiConfigResponse, error)
}

type aiConfigService struct {
	configs repository.AiModelConfigRepository
}

// NewAiConfigService 构造 AI 配置服务。
func NewAiConfigService(configs repository.AiModelConfigRepository) AiConfigService {
	return &aiConfigService{configs: configs}
}

// Get 返回本人配置列表与选中项。未登录 / 平台身份 / 无用户 id 一律返回空结果（config=null）。
func (s *aiConfigService) Get(ctx context.Context, actor *ctxs.Principal) (dto.AiConfigResponse, error) {
	if actor == nil || actor.UserID == "" || IsPlatformIdentity(actor) {
		return dto.AiConfigResponse{Config: nil, Configs: []dto.AiModelConfigResponse{}}, nil
	}

	rows, err := s.configs.ListByOwner(ctx, actor.UserID)
	if err != nil {
		return dto.AiConfigResponse{}, fmt.Errorf("读取 AI 配置: %w", err)
	}

	out := make([]dto.AiModelConfigResponse, 0, len(rows))
	for i := range rows {
		out = append(out, aiConfigToResponse(&rows[i]))
	}
	return dto.AiConfigResponse{Config: selectAiConfig(out), Configs: out}, nil
}

// selectAiConfig 复刻 Node getAiConfig 的三段式选取（本端点不传 useCase，故跳过用途匹配）：
//  1. 第一条 enabled 且 apiKey 非空（Node 判定的是明文存在，这里用 hasApiKey，语义等价）；
//  2. 否则第一条（已按 enabled DESC, updated_at DESC 排序，即 configs[0]）；
//  3. 空列表返回 nil。
func selectAiConfig(configs []dto.AiModelConfigResponse) *dto.AiModelConfigResponse {
	for i := range configs {
		if configs[i].Enabled && configs[i].HasAPIKey {
			return &configs[i]
		}
	}
	if len(configs) == 0 {
		return nil
	}
	return &configs[0]
}

// aiConfigToResponse 把库行映射成对外形状，复刻 Node publicAiConfig 的兜底。
func aiConfigToResponse(m *model.AiModelConfig) dto.AiModelConfigResponse {
	apiKey := derefString(m.APIKey)
	return dto.AiModelConfigResponse{
		ID:                     m.ID,
		Provider:               withDefaultString(&m.Provider, "openai"),
		Protocol:               withDefaultString(m.Protocol, "openai-compatible"),
		Name:                   m.Name,
		BaseURL:                m.BaseURL,
		Model:                  m.Model,
		APIKey:                 maskApiKey(apiKey),
		HasAPIKey:              apiKey != "",
		Enabled:                m.Enabled != nil && *m.Enabled,
		Temperature:            withDefaultFloat(m.Temperature, 0.1),
		UseLeadFinder:          withDefaultBool(m.UseLeadFinder, true),
		UseWebsiteParse:        withDefaultBool(m.UseWebsiteParse, true),
		UseScoring:             withDefaultBool(m.UseScoring, true),
		UseEmailDraft:          withDefaultBool(m.UseEmailDraft, true),
		UseExam:                withDefaultBool(m.UseExam, false),
		LastTestAt:             formatOptionalTimeOrEmpty(m.LastTestAt),
		LastTestStatus:         withDefaultString(m.LastTestStatus, "untested"),
		LastTestMessage:        derefString(m.LastTestMessage),
		WebSearchStatus:        withDefaultString(m.WebSearchStatus, "untested"),
		WebSearchTestAt:        formatOptionalTimeOrEmpty(m.WebSearchTestAt),
		WebSearchTestMessage:   derefString(m.WebSearchTestMessage),
		WebSearchCitationCount: withDefaultInt(m.WebSearchCitationCount, 0),
		OwnerID:                m.OwnerID,
		TeamID:                 m.TeamID,
		UpdatedAt:              formatOptionalTimeOrEmpty(m.UpdatedAt),
	}
}

// maskApiKey 复刻 Node 的打码：有值时为 "****" + 后 4 位，空值为 ""。
//
// Node 先解密再打码；本服务只读、不解密，因此这里按库中存储值打码末四位
// （契约「与 Node 的差异」一段已登记）。
func maskApiKey(key string) string {
	if key == "" {
		return ""
	}
	runes := []rune(key)
	if len(runes) > 4 {
		runes = runes[len(runes)-4:]
	}
	return "****" + string(runes)
}

// withDefaultBool 复刻 Node 的 `x === null || x === undefined ? fallback : Boolean(x)`。
func withDefaultBool(v *bool, fallback bool) bool {
	if v == nil {
		return fallback
	}
	return *v
}

// withDefaultFloat 复刻 Node 的 `x ?? fallback`：NULL 落回默认值，0 是有效值。
func withDefaultFloat(v *float64, fallback float64) float64 {
	if v == nil {
		return fallback
	}
	return *v
}
