package repository

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
)

// PeerRepository 是同行池的数据访问接口（列表 + 写端点，契约 6g.1 / 6g.3）。
//
// 可见性与 scope 选择是业务规则，放在 service 层；仓储只提供取数与落库。
type PeerRepository interface {
	// ListByTeam 取某团队的全部同行，顺序对齐 Node loadPeers（updated_at DESC）。
	ListByTeam(ctx context.Context, teamID string) ([]model.Peer, error)

	// ListShared 取所有团队中处于共享池的同行（跨团队）。
	ListShared(ctx context.Context) ([]model.Peer, error)

	// ListAll 取全部同行（创建查重、导入、收录的团队口径查重用）。
	ListAll(ctx context.Context) ([]model.Peer, error)

	// GetByID 按主键取一条；不存在返回 errs.ErrNotFound。
	GetByID(ctx context.Context, id string) (*model.Peer, error)

	// Create 插入一条同行。
	Create(ctx context.Context, p *model.Peer) error

	// Update 整行覆盖更新。
	Update(ctx context.Context, p *model.Peer) error

	// Delete 按 id 物理删除。
	Delete(ctx context.Context, id string) error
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

func (r *peerRepository) ListAll(ctx context.Context) ([]model.Peer, error) {
	var list []model.Peer
	if err := r.conn(ctx).Order("updated_at DESC").Find(&list).Error; err != nil {
		return nil, fmt.Errorf("查询全部同行: %w", err)
	}
	return list, nil
}

func (r *peerRepository) GetByID(ctx context.Context, id string) (*model.Peer, error) {
	var p model.Peer
	if err := r.conn(ctx).Where("id = ?", id).First(&p).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

func (r *peerRepository) Create(ctx context.Context, p *model.Peer) error {
	if err := r.conn(ctx).Create(p).Error; err != nil {
		return fmt.Errorf("插入同行: %w", err)
	}
	return nil
}

func (r *peerRepository) Update(ctx context.Context, p *model.Peer) error {
	if err := r.conn(ctx).Save(p).Error; err != nil {
		return fmt.Errorf("更新同行: %w", err)
	}
	return nil
}

func (r *peerRepository) Delete(ctx context.Context, id string) error {
	if err := r.conn(ctx).Where("id = ?", id).Delete(&model.Peer{}).Error; err != nil {
		return fmt.Errorf("删除同行: %w", err)
	}
	return nil
}
