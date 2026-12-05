package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
)

// PeerRepository 是同行池读模型的数据访问接口（仅服务 GET /api/peers）。
//
// 可见性与 scope 选择是业务规则，放在 service 层；仓储只提供两种取数：
// 团队全集（mine 分支）与全量共享池（shared 分支，Node 不按团队过滤）。
type PeerRepository interface {
	// ListByTeam 取某团队的全部同行，顺序对齐 Node loadPeers（updated_at DESC）。
	ListByTeam(ctx context.Context, teamID string) ([]model.Peer, error)

	// ListShared 取所有团队中处于共享池的同行（跨团队）。
	ListShared(ctx context.Context) ([]model.Peer, error)
}

type peerRepository struct {
	db *gorm.DB
}

// NewPeerRepository 构造同行池仓储。
func NewPeerRepository(db *gorm.DB) PeerRepository {
	return &peerRepository{db: db}
}

func (r *peerRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

func (r *peerRepository) ListByTeam(ctx context.Context, teamID string) ([]model.Peer, error) {
	var list []model.Peer
	err := r.conn(ctx).
		Where("team_id = ?", teamID).
		Order("updated_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询团队 %s 的同行: %w", teamID, err)
	}
	return list, nil
}

func (r *peerRepository) ListShared(ctx context.Context) ([]model.Peer, error) {
	var list []model.Peer
	err := r.conn(ctx).
		Where("pool_status = ?", "shared").
		Order("updated_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询共享同行池: %w", err)
	}
	return list, nil
}
