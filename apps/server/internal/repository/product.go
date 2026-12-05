package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
)

// ProductRepository 是产品列表的读模型数据访问接口（仅服务 GET /api/tools/products）。
type ProductRepository interface {
	// ListByTeam 取某团队的全部产品，顺序对齐 Node loadProducts（updated_at DESC）。
	ListByTeam(ctx context.Context, teamID string) ([]model.Product, error)
	// FindTeamSystemSettings 取团队系统设置；无记录返回 nil。
	FindTeamSystemSettings(ctx context.Context, teamID string) (*model.TeamSystemSettings, error)
}

type productRepository struct {
	db *gorm.DB
}

// NewProductRepository 构造产品仓储。
func NewProductRepository(db *gorm.DB) ProductRepository {
	return &productRepository{db: db}
}

func (r *productRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

func (r *productRepository) ListByTeam(ctx context.Context, teamID string) ([]model.Product, error) {
	var list []model.Product
	err := r.conn(ctx).
		Where("team_id = ?", teamID).
		Order("updated_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询团队 %s 的产品: %w", teamID, err)
	}
	return list, nil
}

func (r *productRepository) FindTeamSystemSettings(ctx context.Context, teamID string) (*model.TeamSystemSettings, error) {
	var row model.TeamSystemSettings
	err := r.conn(ctx).Where("team_id = ?", teamID).Limit(1).Find(&row).Error
	if err != nil {
		return nil, fmt.Errorf("查询团队 %s 的系统设置: %w", teamID, err)
	}
	if row.TeamID == "" {
		return nil, nil
	}
	return &row, nil
}
