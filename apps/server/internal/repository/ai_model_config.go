package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
)

// AiModelConfigRepository 是 AI 模型配置的只读数据访问接口。
//
// 归属是**本人配置**（`owner_id = 当前用户 id`），不是团队可见性，因此只提供按 owner 取数。
// 排序在 SQL 里定死 `enabled DESC, updated_at DESC`，与 Node getAiConfigs 的内存排序一致：
// enabled 为 NULL 的行在 DESC 排序里落到末尾，正好等于 Node 的 Number(Boolean) 口径。
type AiModelConfigRepository interface {
	// ListByOwner 取某用户的全部 AI 配置，按 enabled DESC, updated_at DESC 排序。
	ListByOwner(ctx context.Context, ownerID string) ([]model.AiModelConfig, error)
}

type aiModelConfigRepository struct {
	db *gorm.DB
}

// NewAiModelConfigRepository 构造 AI 模型配置仓储。
func NewAiModelConfigRepository(db *gorm.DB) AiModelConfigRepository {
	return &aiModelConfigRepository{db: db}
}

func (r *aiModelConfigRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

func (r *aiModelConfigRepository) ListByOwner(ctx context.Context, ownerID string) ([]model.AiModelConfig, error) {
	var list []model.AiModelConfig
	err := r.conn(ctx).
		Where("owner_id = ?", ownerID).
		Order("enabled DESC, updated_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询用户 %s 的 AI 配置: %w", ownerID, err)
	}
	return list, nil
}
