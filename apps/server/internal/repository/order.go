package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
)

// OrderRepository 是订单的只读数据访问接口，目前只服务知识库素材的「关联订单」。
//
// Node 侧 orderVisible 是 canSeeOwner 的包装，过滤放在 service；仓储只负责取全集。
type OrderRepository interface {
	// ListAll 取全部订单。Node 的 store.orders 是全量数组，可见性逐个判定。
	ListAll(ctx context.Context) ([]model.Order, error)
	// ListFilesByAssetIDs 按素材 id 批量取关联行；空入参直接返回空切片，不查库。
	ListFilesByAssetIDs(ctx context.Context, assetIDs []string) ([]model.OrderFile, error)
}

type orderRepository struct {
	db *gorm.DB
}

// NewOrderRepository 构造订单仓储。
func NewOrderRepository(db *gorm.DB) OrderRepository {
	return &orderRepository{db: db}
}

func (r *orderRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

func (r *orderRepository) ListAll(ctx context.Context) ([]model.Order, error) {
	var list []model.Order
	if err := r.conn(ctx).Find(&list).Error; err != nil {
		return nil, fmt.Errorf("查询订单全集: %w", err)
	}
	return list, nil
}

func (r *orderRepository) ListFilesByAssetIDs(ctx context.Context, assetIDs []string) ([]model.OrderFile, error) {
	if len(assetIDs) == 0 {
		return []model.OrderFile{}, nil
	}
	var list []model.OrderFile
	if err := r.conn(ctx).Where("asset_id IN ?", assetIDs).Find(&list).Error; err != nil {
		return nil, fmt.Errorf("按素材查询订单附件: %w", err)
	}
	return list, nil
}
