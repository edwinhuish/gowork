package repository

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
)

// PlanTemplateRepository 是计划模板的数据访问接口。
//
// 读：按团队取全集（Node 无个人边界，模板是团队资产）。
// 写：Create / Update / Delete 服务计划模板写端点（契约 6e.1）。
type PlanTemplateRepository interface {
	// ListByTeam 取某团队的全部模板。
	ListByTeam(ctx context.Context, teamID string) ([]model.PlanTemplate, error)

	// GetByID 按主键取一条；查不到返回 errs.ErrNotFound。
	GetByID(ctx context.Context, id string) (*model.PlanTemplate, error)

	// Create 新建一条模板。
	Create(ctx context.Context, tpl *model.PlanTemplate) error

	// Update 整行覆盖一条模板。
	Update(ctx context.Context, tpl *model.PlanTemplate) error

	// Delete 物理删除一条模板。
	Delete(ctx context.Context, id string) error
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

func (r *planTemplateRepository) GetByID(ctx context.Context, id string) (*model.PlanTemplate, error) {
	var tpl model.PlanTemplate
	err := r.conn(ctx).Where("id = ?", id).First(&tpl).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errs.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("查询计划模板 %s: %w", id, err)
	}
	return &tpl, nil
}

func (r *planTemplateRepository) Create(ctx context.Context, tpl *model.PlanTemplate) error {
	if err := r.conn(ctx).Create(tpl).Error; err != nil {
		return fmt.Errorf("写入计划模板 %s: %w", tpl.ID, err)
	}
	return nil
}

func (r *planTemplateRepository) Update(ctx context.Context, tpl *model.PlanTemplate) error {
	if err := r.conn(ctx).Save(tpl).Error; err != nil {
		return fmt.Errorf("更新计划模板 %s: %w", tpl.ID, err)
	}
	return nil
}

func (r *planTemplateRepository) Delete(ctx context.Context, id string) error {
	if err := r.conn(ctx).Where("id = ?", id).Delete(&model.PlanTemplate{}).Error; err != nil {
		return fmt.Errorf("删除计划模板 %s: %w", id, err)
	}
	return nil
}
