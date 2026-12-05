package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
)

// PlanTemplateRepository 是计划模板读模型的数据访问接口（仅服务 GET /api/plan-templates）。
type PlanTemplateRepository interface {
	// ListByTeam 取某团队的全部模板。
	ListByTeam(ctx context.Context, teamID string) ([]model.PlanTemplate, error)
}

type planTemplateRepository struct {
	db *gorm.DB
}

// NewPlanTemplateRepository 构造计划模板仓储。
func NewPlanTemplateRepository(db *gorm.DB) PlanTemplateRepository {
	return &planTemplateRepository{db: db}
}

func (r *planTemplateRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

func (r *planTemplateRepository) ListByTeam(ctx context.Context, teamID string) ([]model.PlanTemplate, error) {
	var list []model.PlanTemplate
	err := r.conn(ctx).
		Where("team_id = ?", teamID).
		Order("sort_order ASC, updated_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询团队 %s 的计划模板: %w", teamID, err)
	}
	return list, nil
}
