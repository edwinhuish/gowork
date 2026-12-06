package repository

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
)

// MemoRepository 是备忘的数据访问接口（GET /api/memos + 写端点，契约 6i.1）。
//
// 可见性与回收站过滤是业务规则，放在 service 层；仓储只提供「按团队取全集」，
// 顺序与 Node loadMemos 一致：pinned DESC, archived ASC, updated_at DESC。
type MemoRepository interface {
	// ListByTeam 取某团队的全部备忘（含回收站行），顺序对齐 Node loadMemos。
	ListByTeam(ctx context.Context, teamID string) ([]model.Memo, error)

	// GetByID 按主键取一条；不存在返回 errs.ErrNotFound。
	GetByID(ctx context.Context, id string) (*model.Memo, error)

	// Create 插入一条备忘。
	Create(ctx context.Context, m *model.Memo) error

	// Update 整行覆盖更新。
	Update(ctx context.Context, m *model.Memo) error

	// Delete 按 id 物理删除（permanent 端点用）。
	Delete(ctx context.Context, id string) error
}

type memoRepository struct {
	db *gorm.DB
}

// NewMemoRepository 构造备忘仓储。
func NewMemoRepository(db *gorm.DB) MemoRepository {
	return &memoRepository{db: db}
}

func (r *memoRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

func (r *memoRepository) ListByTeam(ctx context.Context, teamID string) ([]model.Memo, error) {
	var list []model.Memo
	err := r.conn(ctx).
		Where("team_id = ?", teamID).
		Order("pinned DESC, archived ASC, updated_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询团队 %s 的备忘: %w", teamID, err)
	}
	return list, nil
}

// GetByID 按主键取一条备忘。
func (r *memoRepository) GetByID(ctx context.Context, id string) (*model.Memo, error) {
	var m model.Memo
	if err := r.conn(ctx).Where("id = ?", id).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.ErrNotFound
		}
		return nil, err
	}
	return &m, nil
}

// Create 插入一条备忘。
func (r *memoRepository) Create(ctx context.Context, m *model.Memo) error {
	if err := r.conn(ctx).Create(m).Error; err != nil {
		return fmt.Errorf("插入备忘: %w", err)
	}
	return nil
}

// Update 整行覆盖更新（Save）。
func (r *memoRepository) Update(ctx context.Context, m *model.Memo) error {
	if err := r.conn(ctx).Save(m).Error; err != nil {
		return fmt.Errorf("更新备忘: %w", err)
	}
	return nil
}

// Delete 按 id 物理删除。
func (r *memoRepository) Delete(ctx context.Context, id string) error {
	if err := r.conn(ctx).Where("id = ?", id).Delete(&model.Memo{}).Error; err != nil {
		return fmt.Errorf("删除备忘: %w", err)
	}
	return nil
}
