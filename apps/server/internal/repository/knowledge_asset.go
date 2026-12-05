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
	// ListAll 取全部素材，顺序对齐 Node loadKnowledgeAssets 的 created_at DESC。
	// 素材列表端点要先取全集再按 canSeeKnowledgeAsset 逐条判定（team_id 为空时还要反查归属人团队）。
	ListAll(ctx context.Context) ([]model.KnowledgeAsset, error)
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

func (r *knowledgeAssetRepository) ListAll(ctx context.Context) ([]model.KnowledgeAsset, error) {
	var list []model.KnowledgeAsset
	if err := r.conn(ctx).Order("created_at DESC").Find(&list).Error; err != nil {
		return nil, fmt.Errorf("查询知识库素材全集: %w", err)
	}
	return list, nil
}
