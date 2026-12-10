package model

import "time"

// AppSetting 映射 app_settings 表（服务器级 KV 设置，迁移自 GoodJob）：
// 运行时可调的部署配置按 `setting_key` 存一行 JSON。插件域用它落
// `ai_engine_settings:<teamId>`（AI 引擎设置持久化）等键。
// 表结构与 Node 侧（app-settings.ts 的 CREATE TABLE）一致：TEXT 值上限 64KB。
type AppSetting struct {
	SettingKey   string `gorm:"column:setting_key;primaryKey" json:"settingKey"`
	SettingValue string `gorm:"column:setting_value" json:"settingValue"`
	// UpdatedAt 由写入方维护（DATETIME(3)）；读路径不依赖它。
	UpdatedAt *time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

// TableName 固定表名。
func (AppSetting) TableName() string { return "app_settings" }
