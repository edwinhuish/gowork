package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
)

// WebsiteOpportunityRepository 是网站商机的只读数据访问接口。
//
// 可见性（canSeeOwner）是业务规则，放在 service；仓储只负责按 Node 的取数口径
// （`ORDER BY created_at DESC`）取全集。
type WebsiteOpportunityRepository interface {
	// ListAll 取全部网站商机，按 created_at DESC 排序（对齐 Node loadWebsiteOpportunities）。
	ListAll(ctx context.Context) ([]model.WebsiteOpportunity, error)
}

type websiteOpportunityRepository struct {
	db *gorm.DB
}

// NewWebsiteOpportunityRepository 构造网站商机仓储。
func NewWebsiteOpportunityRepository(db *gorm.DB) WebsiteOpportunityRepository {
	return &websiteOpportunityRepository{db: db}
}

func (r *websiteOpportunityRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

func (r *websiteOpportunityRepository) ListAll(ctx context.Context) ([]model.WebsiteOpportunity, error) {
	var list []model.WebsiteOpportunity
	if err := r.conn(ctx).Order("created_at DESC").Find(&list).Error; err != nil {
		return nil, fmt.Errorf("查询网站商机: %w", err)
	}
	return list, nil
}
