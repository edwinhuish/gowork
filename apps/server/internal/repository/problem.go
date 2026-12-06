package repository

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
)

// ProblemRepository 是问题的数据访问接口（GET /api/problems + 写端点，契约 6g.1）。
type ProblemRepository interface {
	// ListByTeam 取某团队的全部问题，顺序对齐 Node loadProblems。
	ListByTeam(ctx context.Context, teamID string) ([]model.Problem, error)

	// GetByID 按 id 取一条；不存在返回 gorm.ErrRecordNotFound 包装。
	GetByID(ctx context.Context, id string) (*model.Problem, error)

	// Create 插入一条问题。
	Create(ctx context.Context, p *model.Problem) error

	// Update 整行覆盖更新。
	Update(ctx context.Context, p *model.Problem) error

	// Delete 按 id 物理删除。
	Delete(ctx context.Context, id string) error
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

// GetByID 按 id 取一条问题。
func (r *problemRepository) GetByID(ctx context.Context, id string) (*model.Problem, error) {
	var p model.Problem
	if err := r.conn(ctx).Where("id = ?", id).First(&p).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

// Create 插入一条问题。
func (r *problemRepository) Create(ctx context.Context, p *model.Problem) error {
	if err := r.conn(ctx).Create(p).Error; err != nil {
		return fmt.Errorf("插入问题: %w", err)
	}
	return nil
}

// Update 整行覆盖更新（Save，不用 Updates——零值检查会吞合法写法）。
func (r *problemRepository) Update(ctx context.Context, p *model.Problem) error {
	if err := r.conn(ctx).Save(p).Error; err != nil {
		return fmt.Errorf("更新问题: %w", err)
	}
	return nil
}

// Delete 按 id 物理删除。
func (r *problemRepository) Delete(ctx context.Context, id string) error {
	if err := r.conn(ctx).Where("id = ?", id).Delete(&model.Problem{}).Error; err != nil {
		return fmt.Errorf("删除问题: %w", err)
	}
	return nil
}
