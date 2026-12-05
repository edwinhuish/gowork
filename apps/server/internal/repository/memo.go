package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
)

// MemoRepository 是备忘读模型的数据访问接口（仅服务 GET /api/memos 列表）。
//
// 可见性与回收站过滤是业务规则，放在 service 层；仓储只提供「按团队取全集」，
// 顺序与 Node loadMemos 一致：pinned DESC, archived ASC, updated_at DESC。
type MemoRepository interface {
	// ListByTeam 取某团队的全部备忘（含回收站行），顺序对齐 Node loadMemos。
	ListByTeam(ctx context.Context, teamID string) ([]model.Memo, error)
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
