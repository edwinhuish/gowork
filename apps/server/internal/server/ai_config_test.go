package server_test

import (
	"net/http"
	"testing"
	"time"

	"example.com/app/internal/model"
)

// TestAiConfigEndpoint 走真实 HTTP 链路验证 AI 配置只读端点：
// 空库 config=null/configs=[]、apiKey 打码、默认值兜底、排序、选取、他人配置不可见、未登录 401。
func TestAiConfigEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	// 空库：config 为 null，configs 为 []（不是 null）。
	status, _, doc := call(t, srv, http.MethodGet, "/api/tools/ai-config", "", token)
	if status != http.StatusOK {
		t.Fatalf("空库状态码 = %d，响应 %v", status, doc)
	}
	if doc["config"] != nil {
		t.Errorf("空库 config 应为 null，实际 %v", doc["config"])
	}
	empty, ok := doc["configs"].([]any)
	if !ok {
		t.Fatalf("configs 应为数组，实际 %T", doc["configs"])
	}
	if len(empty) != 0 {
		t.Fatalf("空库 configs 应为空数组，实际 %v", empty)
	}

	base := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	// 本人名下三条：
	//  - c-disabled：enabled=false，但更新更晚；
	//  - c-enabled：enabled=true 且无 key（不可被选中）；
	//  - c-enabled-key：enabled=true 且有 key（应被选中）。
	// 排序 enabled DESC, updated_at DESC ⇒ c-enabled-key, c-enabled, c-disabled（前两者同 enabled，按时间倒序）。
	rows := []model.AiModelConfig{
		{
			ID: "c-disabled", Provider: "openai", Name: "停用", BaseURL: "https://x", Model: "m1",
			APIKey: strPtr("sk-disabled-9999"), Enabled: boolPtr(false),
			OwnerID: userID, TeamID: "team-ai", UpdatedAt: timePtr(base.Add(3 * time.Hour)),
		},
		{
			ID: "c-enabled", Provider: "", Name: "无密钥", BaseURL: "https://y", Model: "m2",
			APIKey: nil, Enabled: boolPtr(true),
			OwnerID: userID, TeamID: "team-ai", UpdatedAt: timePtr(base.Add(2 * time.Hour)),
		},
		{
			ID: "c-enabled-key", Provider: "anthropic", Protocol: strPtr("openai-compatible"),
			Name: "可用", BaseURL: "https://z", Model: "m3",
			APIKey: strPtr("sk-live-abcd1234"), Enabled: boolPtr(true),
			OwnerID: userID, TeamID: "team-ai", UpdatedAt: timePtr(base.Add(time.Hour)),
		},
		// 他人名下：不可见。
		{
			ID: "c-other", Provider: "openai", Name: "他人", BaseURL: "https://o", Model: "m9",
			APIKey: strPtr("sk-other-0000"), Enabled: boolPtr(true),
			OwnerID: "someone-else", TeamID: "team-ai", UpdatedAt: timePtr(base.Add(4 * time.Hour)),
		},
	}
	for i := range rows {
		if err := app.DB.Create(&rows[i]).Error; err != nil {
			t.Fatalf("写入 AI 配置: %v", err)
		}
	}

	status, _, doc = call(t, srv, http.MethodGet, "/api/tools/ai-config", "", token)
	if status != http.StatusOK {
		t.Fatalf("状态码 = %d，响应 %v", status, doc)
	}
	list, _ := doc["configs"].([]any)
	if len(list) != 3 {
		t.Fatalf("configs 应只含本人 3 条（他人不可见），实际 %v", list)
	}

	// 排序：enabled DESC, updated_at DESC（同 enabled 时新→旧）。
	wantOrder := []string{"c-enabled", "c-enabled-key", "c-disabled"}
	for i, want := range wantOrder {
		item, _ := list[i].(map[string]any)
		if item["id"] != want {
			t.Errorf("configs[%d].id = %v，期望 %s", i, item["id"], want)
		}
	}

	// 选中项：第一条 enabled 且有 key ⇒ c-enabled-key。
	cfg, _ := doc["config"].(map[string]any)
	if cfg == nil || cfg["id"] != "c-enabled-key" {
		t.Fatalf("config 应选中 c-enabled-key，实际 %v", doc["config"])
	}
	// 打码：**** + 后 4 位。
	if cfg["apiKey"] != "****1234" {
		t.Errorf("apiKey 打码 = %v，期望 ****1234", cfg["apiKey"])
	}
	if cfg["hasApiKey"] != true {
		t.Errorf("hasApiKey = %v，期望 true", cfg["hasApiKey"])
	}
	if cfg["temperature"] != 0.1 {
		t.Errorf("temperature 空值兜底 = %v，期望 0.1", cfg["temperature"])
	}
	if cfg["protocol"] != "openai-compatible" {
		t.Errorf("protocol = %v", cfg["protocol"])
	}
	// 时间格式与 Node toISOString() 对齐。
	if cfg["updatedAt"] != "2026-05-01T13:00:00.000Z" {
		t.Errorf("updatedAt = %v", cfg["updatedAt"])
	}
	if cfg["lastTestAt"] != "" || cfg["webSearchTestAt"] != "" {
		t.Errorf("空时间应兜底为 \"\"，实际 %v/%v", cfg["lastTestAt"], cfg["webSearchTestAt"])
	}
	if cfg["lastTestStatus"] != "untested" || cfg["webSearchStatus"] != "untested" {
		t.Errorf("测试状态兜底失败: %v/%v", cfg["lastTestStatus"], cfg["webSearchStatus"])
	}

	// 无密钥行：apiKey 为 ""、hasApiKey=false，provider 空回 openai，use* 默认值。
	noKey := findConfig(t, list, "c-enabled")
	if noKey["apiKey"] != "" || noKey["hasApiKey"] != false {
		t.Errorf("无密钥打码不符: %v/%v", noKey["apiKey"], noKey["hasApiKey"])
	}
	if noKey["provider"] != "openai" {
		t.Errorf("provider 空应回 openai，实际 %v", noKey["provider"])
	}
	for _, key := range []string{"useLeadFinder", "useWebsiteParse", "useScoring", "useEmailDraft"} {
		if noKey[key] != true {
			t.Errorf("%s NULL 应兜底为 true，实际 %v", key, noKey[key])
		}
	}
	if noKey["useExam"] != false {
		t.Errorf("useExam NULL 应兜底为 false，实际 %v", noKey["useExam"])
	}

	// 未登录 401。
	status, _, _ = call(t, srv, http.MethodGet, "/api/tools/ai-config", "", "")
	if status != http.StatusUnauthorized {
		t.Errorf("未登录状态码 = %d，期望 401", status)
	}
}

// TestAiConfigSelectsFirstWhenNoneUsable 覆盖「无可用配置时选第一条」的兜底分支。
func TestAiConfigSelectsFirstWhenNoneUsable(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	base := time.Date(2026, 5, 2, 8, 0, 0, 0, time.UTC)
	rows := []model.AiModelConfig{
		{ID: "d-1", Provider: "openai", Name: "A", BaseURL: "u1", Model: "m", Enabled: boolPtr(false),
			OwnerID: userID, UpdatedAt: timePtr(base.Add(time.Hour))},
		{ID: "d-2", Provider: "openai", Name: "B", BaseURL: "u2", Model: "m", Enabled: boolPtr(true),
			OwnerID: userID, UpdatedAt: timePtr(base)},
	}
	for i := range rows {
		if err := app.DB.Create(&rows[i]).Error; err != nil {
			t.Fatalf("写入 AI 配置: %v", err)
		}
	}

	_, _, doc := call(t, srv, http.MethodGet, "/api/tools/ai-config", "", token)
	cfg, _ := doc["config"].(map[string]any)
	// 无 enabled+key 的组合，退回排序首条（enabled DESC ⇒ d-2）。
	if cfg == nil || cfg["id"] != "d-2" {
		t.Fatalf("无可用配置时应选中排序首条 d-2，实际 %v", doc["config"])
	}
}

func boolPtr(b bool) *bool { return &b }

// findConfig 按 id 在 configs 数组里取一条，避免依赖排序下标。
func findConfig(t *testing.T, list []any, id string) map[string]any {
	t.Helper()
	for _, item := range list {
		m, _ := item.(map[string]any)
		if m["id"] == id {
			return m
		}
	}
	t.Fatalf("configs 中找不到 id=%s", id)
	return nil
}
