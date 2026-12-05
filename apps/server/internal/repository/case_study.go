package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
)

// CaseStudyRepository 是案例读模型的数据访问接口（仅服务 GET /api/case-studies）。
type CaseStudyRepository interface {
	// ListByTeam 取某团队的全部案例，顺序对齐 Node loadCaseStudies。
	ListByTeam(ctx context.Context, teamID string) ([]model.CaseStudy, error)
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
