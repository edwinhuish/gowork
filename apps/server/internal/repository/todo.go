package repository

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
)

// TodoRepository 是待办的数据访问接口。
//
// 读：按团队取全集，可见性（只看本人）与「过期归档」是业务规则，放在 service 层。
// 写：Create / Update / Delete 服务待办写端点（契约 6c.1）；Update 用 Save 整行覆盖，
// 不能用 Updates——零值检查会吞掉「改回空串 / 清空时间」这类合法写法。
type TodoRepository interface {
	// ListByTeam 取某团队的全部待办，顺序与 Node loadTodos 一致：
	// ORDER BY done ASC, created_at DESC（未完成的在前，同序内新创建的在前）。
	ListByTeam(ctx context.Context, teamID string) ([]model.Todo, error)

	// GetByID 按主键取一条；查不到返回 errs.ErrNotFound。
	GetByID(ctx context.Context, id string) (*model.Todo, error)

	// Create 新建一条待办。
	Create(ctx context.Context, todo *model.Todo) error

	// Update 整行覆盖一条待办。
	Update(ctx context.Context, todo *model.Todo) error

	// Delete 物理删除一条待办。
	Delete(ctx context.Context, id string) error

	// MinSortOrder 取某用户待办的最小 sort_order，无记录返回 0（false）。
	// service 用它实现 Node 的 nextTodoSortOrder（Math.min(0, ...)-1，恒为负数递减）。
	MinSortOrder(ctx context.Context, ownerID string) (int, bool, error)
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

func (r *todoRepository) GetByID(ctx context.Context, id string) (*model.Todo, error) {
	var todo model.Todo
	err := r.conn(ctx).Where("id = ?", id).First(&todo).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errs.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("查询待办 %s: %w", id, err)
	}
	return &todo, nil
}

func (r *todoRepository) Create(ctx context.Context, todo *model.Todo) error {
	if err := r.conn(ctx).Create(todo).Error; err != nil {
		return fmt.Errorf("写入待办 %s: %w", todo.ID, err)
	}
	return nil
}

func (r *todoRepository) Update(ctx context.Context, todo *model.Todo) error {
	if err := r.conn(ctx).Save(todo).Error; err != nil {
		return fmt.Errorf("更新待办 %s: %w", todo.ID, err)
	}
	return nil
}

func (r *todoRepository) Delete(ctx context.Context, id string) error {
	if err := r.conn(ctx).Where("id = ?", id).Delete(&model.Todo{}).Error; err != nil {
		return fmt.Errorf("删除待办 %s: %w", id, err)
	}
	return nil
}

func (r *todoRepository) MinSortOrder(ctx context.Context, ownerID string) (int, bool, error) {
	var min *int
	err := r.conn(ctx).
		Model(&model.Todo{}).
		Select("MIN(sort_order)").
		Where("owner_id = ?", ownerID).
		Scan(&min).Error
	if err != nil {
		return 0, false, fmt.Errorf("查询待办最小排序: %w", err)
	}
	if min == nil {
		return 0, false, nil
	}
	return *min, true, nil
}
