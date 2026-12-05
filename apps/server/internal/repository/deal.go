package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
)

// DealRepository 是商机读模型的数据访问接口。
//
// 目前只服务商机列表端点（纯读）。deals 表按团队取全量，可见性（canSeeOwner）
// 与事件裁剪放在 service 层；deal_events 按 deal id 集合取。
type DealRepository interface {
	// ListByTeam 取某团队的全部商机。Node 的 loadDeals 是 SELECT * 无 ORDER BY，
	// 这里同样不排序（排序与否由对拍脚本在比较前按 id 归一）。
	ListByTeam(ctx context.Context, teamID string) ([]model.Deal, error)

	// EventsByDeal 取指定商机的事件流，按 created_at 倒序（对齐 Node loadDealEvents）。
	EventsByDeal(ctx context.Context, dealIDs []string) ([]model.DealEvent, error)
}

type dealRepository struct {
	db *gorm.DB
}

// NewDealRepository 构造商机仓储。
func NewDealRepository(db *gorm.DB) DealRepository {
	return &dealRepository{db: db}
}

func (r *dealRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

func (r *dealRepository) ListByTeam(ctx context.Context, teamID string) ([]model.Deal, error) {
	var list []model.Deal
	if err := r.conn(ctx).Where("team_id = ?", teamID).Find(&list).Error; err != nil {
		return nil, fmt.Errorf("查询团队 %s 的商机: %w", teamID, err)
	}
	return list, nil
}

func (r *dealRepository) EventsByDeal(ctx context.Context, dealIDs []string) ([]model.DealEvent, error) {
	if len(dealIDs) == 0 {
		return []model.DealEvent{}, nil
	}
	var list []model.DealEvent
	err := r.conn(ctx).Where("deal_id IN ?", dealIDs).Order("created_at DESC").Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询商机事件: %w", err)
	}
	return list, nil
}
