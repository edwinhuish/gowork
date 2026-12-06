package repository

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
)

// CaseStudyRepository 是案例的数据访问接口（GET /api/case-studies + 写端点，契约 6g.2）。
type CaseStudyRepository interface {
	// ListByTeam 取某团队的全部案例，顺序对齐 Node loadCaseStudies。
	ListByTeam(ctx context.Context, teamID string) ([]model.CaseStudy, error)

	// GetByID 按 id 取一条；不存在返回 gorm.ErrRecordNotFound 包装。
	GetByID(ctx context.Context, id string) (*model.CaseStudy, error)

	// Create 插入一条案例。
	Create(ctx context.Context, c *model.CaseStudy) error

	// Update 整行覆盖更新。
	Update(ctx context.Context, c *model.CaseStudy) error
}

type caseStudyRepository struct {
	db *gorm.DB
}

// NewCaseStudyRepository 构造案例仓储。
func NewCaseStudyRepository(db *gorm.DB) CaseStudyRepository {
	return &caseStudyRepository{db: db}
}

func (r *caseStudyRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

// ListByTeam 复刻 Node 的 `ORDER BY status = 'published' DESC, updated_at DESC`：
// 已发布优先，同组内按更新时间倒序。
func (r *caseStudyRepository) ListByTeam(ctx context.Context, teamID string) ([]model.CaseStudy, error) {
	var list []model.CaseStudy
	err := r.conn(ctx).
		Where("team_id = ?", teamID).
		Order("status = 'published' DESC, updated_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询团队 %s 的案例: %w", teamID, err)
	}
	return list, nil
}

// GetByID 按 id 取一条案例。
func (r *caseStudyRepository) GetByID(ctx context.Context, id string) (*model.CaseStudy, error) {
	var c model.CaseStudy
	if err := r.conn(ctx).Where("id = ?", id).First(&c).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.ErrNotFound
		}
		return nil, err
	}
	return &c, nil
}

// Create 插入一条案例。
func (r *caseStudyRepository) Create(ctx context.Context, c *model.CaseStudy) error {
	if err := r.conn(ctx).Create(c).Error; err != nil {
		return fmt.Errorf("插入案例: %w", err)
	}
	return nil
}

// Update 整行覆盖更新。
func (r *caseStudyRepository) Update(ctx context.Context, c *model.CaseStudy) error {
	if err := r.conn(ctx).Save(c).Error; err != nil {
		return fmt.Errorf("更新案例: %w", err)
	}
	return nil
}
