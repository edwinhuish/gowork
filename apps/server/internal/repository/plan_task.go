package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
)

// PlanTaskRepository 是计划任务读模型的数据访问接口（仅服务 GET /api/plan-tasks）。
//
// 可见性与状态排序是业务规则，放在 service 层；仓储只提供「按团队取全集」，
// 顺序按 created_at DESC 粗排，最终顺序由 service 的 sortPlanTasks 决定（对齐 Node 口径）。
type PlanTaskRepository interface {
	// ListByTeam 取某团队的全部计划任务（含已取消/已完成）。
	ListByTeam(ctx context.Context, teamID string) ([]model.PlanTask, error)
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
