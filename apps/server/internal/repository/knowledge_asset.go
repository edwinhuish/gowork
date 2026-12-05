package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
)

// KnowledgeAssetRepository 是知识库素材的只读数据访问接口。
//
// 仪表盘只用它算「未发布资料数」与可见性；可见性（canSeeKnowledgeAsset）放在 service，
// 仓储只按团队相关范围取数。
type KnowledgeAssetRepository interface {
	// ListVisible 取 team_id 为本团队 / "all" / 空串的资料，顺序对齐 Node
	// loadKnowledgeAssets 的 created_at DESC。
	ListVisible(ctx context.Context, teamID string) ([]model.KnowledgeAsset, error)
}

type knowledgeAssetRepository struct {
	db *gorm.DB
}

// NewKnowledgeAssetRepository 构造知识库素材仓储。
func NewKnowledgeAssetRepository(db *gorm.DB) KnowledgeAssetRepository {
	return &knowledgeAssetRepository{db: db}
}

func (r *knowledgeAssetRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

func (r *knowledgeAssetRepository) ListVisible(ctx context.Context, teamID string) ([]model.KnowledgeAsset, error) {
	var list []model.KnowledgeAsset
	err := r.conn(ctx).
		Where("team_id = ? OR team_id = ? OR team_id = ?", teamID, "all", "").
		Order("created_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询团队 %s 的知识库素材: %w", teamID, err)
	}
	return list, nil
}

// WecomMessageRepository 是企微消息的只读数据访问接口。
//
// 仪表盘只统计 status=="pending" 的条数，并复刻 Node 的 canSeeOwner 过滤。
type WecomMessageRepository interface {
	// ListByTeam 取某团队的全部企微消息，顺序对齐 Node loadWecomMessages（不排序）。
	ListByTeam(ctx context.Context, teamID string) ([]model.WecomMessage, error)
}

type wecomMessageRepository struct {
	db *gorm.DB
}

// NewWecomMessageRepository 构造企微消息仓储。
func NewWecomMessageRepository(db *gorm.DB) WecomMessageRepository {
	return &wecomMessageRepository{db: db}
}

func (r *wecomMessageRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

func (r *wecomMessageRepository) ListByTeam(ctx context.Context, teamID string) ([]model.WecomMessage, error) {
	var list []model.WecomMessage
	if err := r.conn(ctx).Where("team_id = ?", teamID).Find(&list).Error; err != nil {
		return nil, fmt.Errorf("查询团队 %s 的企微消息: %w", teamID, err)
	}
	return list, nil
}
