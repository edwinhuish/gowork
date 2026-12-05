package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
)

// SupplierRepository 是供应商读写的数据访问接口。
//
// 供应商是团队共享资产：所有方法都按 team_id 过滤，不提供按 owner 的查询——
// 那是客户域的可见性模型，供应商刻意不做（见契约 5c 节）。
type SupplierRepository interface {
	// ListByTeam 取某团队的全部供应商，按更新时间倒序（列表端点的顺序）。
	ListByTeam(ctx context.Context, teamID string) ([]model.Supplier, error)
	// Create 新建一条供应商。ID / 编码由调用方生成后填进 model 再传入。
	Create(ctx context.Context, supplier *model.Supplier) error
	// Update 保存供应商的全量字段（写路径已先按主键查出再改，按主键整行覆盖）。
	Update(ctx context.Context, supplier *model.Supplier) error
	// DeleteByIDs 删除某团队内命中主键集合的供应商，返回实际删除的 id 列表
	// （先按团队过滤再删，调用方据此区分「一条没删」与「删了部分」）。
	DeleteByIDs(ctx context.Context, teamID string, ids []string) ([]string, error)
}

type supplierRepository struct {
	db *gorm.DB
}

// NewSupplierRepository 构造供应商仓储。
func NewSupplierRepository(db *gorm.DB) SupplierRepository {
	return &supplierRepository{db: db}
}

// conn 取这次操作该用的连接：ctx 里带着事务就用事务，否则用池子。
func (r *supplierRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

func (r *supplierRepository) ListByTeam(ctx context.Context, teamID string) ([]model.Supplier, error) {
	var list []model.Supplier
	err := r.conn(ctx).Where("team_id = ?", teamID).Order("updated_at DESC").Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询团队 %s 的供应商: %w", teamID, err)
	}
	return list, nil
}

func (r *supplierRepository) Create(ctx context.Context, supplier *model.Supplier) error {
	if err := r.conn(ctx).Create(supplier).Error; err != nil {
		return fmt.Errorf("写入供应商: %w", err)
	}
	return nil
}

// Update 按主键整行覆盖。不要用 Updates（按非零列）：「把字段改回空串」这类
// 清空操作会被零值检查吞掉，与 Node 的展开合并语义不一致。
func (r *supplierRepository) Update(ctx context.Context, supplier *model.Supplier) error {
	if err := r.conn(ctx).Save(supplier).Error; err != nil {
		return fmt.Errorf("更新供应商 %s: %w", supplier.ID, err)
	}
	return nil
}

// DeleteByIDs 只删团队内的命中项。Node 的 removeMany 同样是先 SELECT 再 DELETE：
// 调用方需要知道「实际删掉了哪些 id」来构造响应的 deleted 数组。
func (r *supplierRepository) DeleteByIDs(ctx context.Context, teamID string, ids []string) ([]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var hit []model.Supplier
	if err := r.conn(ctx).
		Where("team_id = ? AND id IN ?", teamID, ids).
		Find(&hit).Error; err != nil {
		return nil, fmt.Errorf("查询待删供应商: %w", err)
	}
	if len(hit) == 0 {
		return nil, nil
	}
	deleted := make([]string, 0, len(hit))
	for _, s := range hit {
		deleted = append(deleted, s.ID)
	}
	if err := r.conn(ctx).
		Where("team_id = ? AND id IN ?", teamID, deleted).
		Delete(&model.Supplier{}).Error; err != nil {
		return nil, fmt.Errorf("删除供应商: %w", err)
	}
	return deleted, nil
}
