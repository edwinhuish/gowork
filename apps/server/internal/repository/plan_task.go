package repository

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
)

// PlanTaskRepository 是计划任务的数据访问接口。
//
// 读：按团队取全集，可见性（只看本人）与业务排序在 service 层。
// 写：Create / Update / Delete 服务计划任务写端点（契约 6e.1）；Update 用 Save 整行覆盖。
type PlanTaskRepository interface {
	// ListByTeam 取某团队的全部计划任务（含已取消/已完成）。
	ListByTeam(ctx context.Context, teamID string) ([]model.PlanTask, error)

	// GetByID 按主键取一条；查不到返回 errs.ErrNotFound。
	GetByID(ctx context.Context, id string) (*model.PlanTask, error)

	// Create 新建一条计划任务。
	Create(ctx context.Context, task *model.PlanTask) error

	// Update 整行覆盖一条计划任务。
	Update(ctx context.Context, task *model.PlanTask) error

	// Delete 物理删除一条计划任务。
	Delete(ctx context.Context, id string) error
}

type planTaskRepository struct {
	db *gorm.DB
}

// NewPlanTaskRepository 构造计划任务仓储。
func NewPlanTaskRepository(db *gorm.DB) PlanTaskRepository {
	return &planTaskRepository{db: db}
}

func (r *planTaskRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

func (r *planTaskRepository) ListByTeam(ctx context.Context, teamID string) ([]model.PlanTask, error) {
	var list []model.PlanTask
	err := r.conn(ctx).
		Where("team_id = ?", teamID).
		Order("updated_at DESC, created_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询团队 %s 的计划任务: %w", teamID, err)
	}
	return list, nil
}

func (r *planTaskRepository) GetByID(ctx context.Context, id string) (*model.PlanTask, error) {
	var task model.PlanTask
	err := r.conn(ctx).Where("id = ?", id).First(&task).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errs.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("查询计划任务 %s: %w", id, err)
	}
	return &task, nil
}

func (r *planTaskRepository) Create(ctx context.Context, task *model.PlanTask) error {
	if err := r.conn(ctx).Create(task).Error; err != nil {
		return fmt.Errorf("写入计划任务 %s: %w", task.ID, err)
	}
	return nil
}

func (r *planTaskRepository) Update(ctx context.Context, task *model.PlanTask) error {
	if err := r.conn(ctx).Save(task).Error; err != nil {
		return fmt.Errorf("更新计划任务 %s: %w", task.ID, err)
	}
	return nil
}

func (r *planTaskRepository) Delete(ctx context.Context, id string) error {
	if err := r.conn(ctx).Where("id = ?", id).Delete(&model.PlanTask{}).Error; err != nil {
		return fmt.Errorf("删除计划任务 %s: %w", id, err)
	}
	return nil
}
