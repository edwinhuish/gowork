package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
)

// TodoRepository 是待办读模型的数据访问接口。
//
// 只服务待办列表端点（纯读）。可见性与「过期归档」是业务规则，放在 service 层；
// 仓储只提供「按团队取」这一原始查询。
type TodoRepository interface {
	// ListByTeam 取某团队的全部待办，顺序与 Node loadTodos 一致：
	// ORDER BY done ASC, created_at DESC（未完成的在前，同序内新创建的在前）。
	ListByTeam(ctx context.Context, teamID string) ([]model.Todo, error)
}

type todoRepository struct {
	db *gorm.DB
}

// NewTodoRepository 构造待办仓储。
func NewTodoRepository(db *gorm.DB) TodoRepository {
	return &todoRepository{db: db}
}

// conn 取这次操作该用的连接：ctx 里带着事务就用事务，否则用池子。
func (r *todoRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

func (r *todoRepository) ListByTeam(ctx context.Context, teamID string) ([]model.Todo, error) {
	var list []model.Todo
	err := r.conn(ctx).
		Where("team_id = ?", teamID).
		Order("done ASC, created_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询团队 %s 的待办: %w", teamID, err)
	}
	return list, nil
}
