package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
)

// ProblemRepository 是问题列表的读模型数据访问接口（仅服务 GET /api/problems）。
type ProblemRepository interface {
	// ListByTeam 取某团队的全部问题，顺序对齐 Node loadProblems。
	ListByTeam(ctx context.Context, teamID string) ([]model.Problem, error)
}

type problemRepository struct {
	db *gorm.DB
}

// NewProblemRepository 构造问题仓储。
func NewProblemRepository(db *gorm.DB) ProblemRepository {
	return &problemRepository{db: db}
}

func (r *problemRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

// ListByTeam 复刻 Node 的 `ORDER BY status = 'resolved' ASC, created_at DESC`：
// 未解决的排前面，同组内按创建时间倒序。
func (r *problemRepository) ListByTeam(ctx context.Context, teamID string) ([]model.Problem, error) {
	var list []model.Problem
	err := r.conn(ctx).
		Where("team_id = ?", teamID).
		Order("status = 'resolved' ASC, created_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询团队 %s 的问题: %w", teamID, err)
	}
	return list, nil
}
