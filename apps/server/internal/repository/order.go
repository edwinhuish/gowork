package repository

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"

	"example.com/app/internal/model"
)

// OrderRepository 是订单域的数据访问接口：知识库素材的「关联订单」与订单域端点共用。
//
// Node 侧 orderVisible 是 canSeeOwner 的包装，可见性过滤放在 service；仓储只负责取数。
type OrderRepository interface {
	// ListAll 取全部订单。Node 的 store.orders 是全量数组，可见性逐个判定。
	ListAll(ctx context.Context) ([]model.Order, error)
	// GetByID 按主键取一条订单，查不到返回 gorm.ErrRecordNotFound。
	GetByID(ctx context.Context, id string) (*model.Order, error)
	// Create 新建一条订单。ID / orderNo 由调用方生成后填进 model 再传入。
	Create(ctx context.Context, order *model.Order) error
	// Update 保存整条订单（全字段覆盖）。
	Update(ctx context.Context, order *model.Order) error
	// ListFilesByAssetIDs 按素材 id 批量取关联行；空入参直接返回空切片，不查库。
	ListFilesByAssetIDs(ctx context.Context, assetIDs []string) ([]model.OrderFile, error)

	// ItemsByOrder 取一条订单的全部明细，按 line_no ASC。
	ItemsByOrder(ctx context.Context, orderID string) ([]model.OrderItem, error)
	// ReplaceItems 整表替换一条订单的明细：先删后插，调用方在事务里调用。
	ReplaceItems(ctx context.Context, orderID string, items []model.OrderItem) error

	// EventsByOrder 取一条订单的事件流，按 created_at ASC（对齐 Node loadOrderEvents）。
	EventsByOrder(ctx context.Context, orderID string) ([]model.OrderEvent, error)
	// CreateEvent 新建一条订单事件。
	CreateEvent(ctx context.Context, event *model.OrderEvent) error

	// FilesByOrder 取一条订单的文件关联，按 created_at ASC。
	FilesByOrder(ctx context.Context, orderID string) ([]model.OrderFile, error)
	// GetFile 按主键取一条文件关联，查不到返回 gorm.ErrRecordNotFound。
	GetFile(ctx context.Context, id string) (*model.OrderFile, error)
	// CreateFile 新建一条文件关联。
	CreateFile(ctx context.Context, file *model.OrderFile) error
	// UpdateFile 保存一条文件关联（note 覆盖）。
	UpdateFile(ctx context.Context, file *model.OrderFile) error
	// DeleteFile 删除一条文件关联。
	DeleteFile(ctx context.Context, id string) error

	// ListWonDealsWithoutOrder 扫「已成交且没有关联订单」的商机，按 closed_at ASC，
	// 供 backfill 逐个建单。可见性过滤在 service。
	ListWonDealsWithoutOrder(ctx context.Context) ([]model.Deal, error)
	// ListAllDeals 全量商机（service 里补 canSeeOwner 过滤与 closedAt 排序）。
	ListAllDeals(ctx context.Context) ([]model.Deal, error)
	// UpdateDeal 保存商机（backfill 回写 deal.orderId）。
	UpdateDeal(ctx context.Context, deal *model.Deal) error
}

type orderRepository struct {
	db *gorm.DB
}

// NewOrderRepository 构造订单仓储。
func NewOrderRepository(db *gorm.DB) OrderRepository {
	return &orderRepository{db: db}
}

func (r *orderRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

func (r *orderRepository) ListAll(ctx context.Context) ([]model.Order, error) {
	var list []model.Order
	if err := r.conn(ctx).Find(&list).Error; err != nil {
		return nil, fmt.Errorf("查询订单全集: %w", err)
	}
	return list, nil
}

func (r *orderRepository) GetByID(ctx context.Context, id string) (*model.Order, error) {
	var order model.Order
	if err := r.conn(ctx).Where("id = ?", id).First(&order).Error; err != nil {
		return nil, err
	}
	return &order, nil
}

func (r *orderRepository) Create(ctx context.Context, order *model.Order) error {
	if err := r.conn(ctx).Create(order).Error; err != nil {
		return fmt.Errorf("创建订单: %w", err)
	}
	return nil
}

func (r *orderRepository) Update(ctx context.Context, order *model.Order) error {
	now := time.Now()
	order.UpdatedAt = &now
	if err := r.conn(ctx).Save(order).Error; err != nil {
		return fmt.Errorf("保存订单: %w", err)
	}
	return nil
}

func (r *orderRepository) ListFilesByAssetIDs(ctx context.Context, assetIDs []string) ([]model.OrderFile, error) {
	if len(assetIDs) == 0 {
		return []model.OrderFile{}, nil
	}
	var list []model.OrderFile
	if err := r.conn(ctx).Where("asset_id IN ?", assetIDs).Find(&list).Error; err != nil {
		return nil, fmt.Errorf("按素材查询订单附件: %w", err)
	}
	return list, nil
}

func (r *orderRepository) ItemsByOrder(ctx context.Context, orderID string) ([]model.OrderItem, error) {
	var list []model.OrderItem
	if err := r.conn(ctx).Where("order_id = ?", orderID).Order("line_no ASC").Find(&list).Error; err != nil {
		return nil, fmt.Errorf("查询订单明细: %w", err)
	}
	return list, nil
}

func (r *orderRepository) ReplaceItems(ctx context.Context, orderID string, items []model.OrderItem) error {
	if err := r.conn(ctx).Where("order_id = ?", orderID).Delete(&model.OrderItem{}).Error; err != nil {
		return fmt.Errorf("删除旧订单明细: %w", err)
	}
	for i := range items {
		if err := r.conn(ctx).Create(&items[i]).Error; err != nil {
			return fmt.Errorf("插入订单明细: %w", err)
		}
	}
	return nil
}

func (r *orderRepository) EventsByOrder(ctx context.Context, orderID string) ([]model.OrderEvent, error) {
	var list []model.OrderEvent
	if err := r.conn(ctx).Where("order_id = ?", orderID).Order("created_at ASC, id ASC").Find(&list).Error; err != nil {
		return nil, fmt.Errorf("查询订单事件: %w", err)
	}
	return list, nil
}

func (r *orderRepository) CreateEvent(ctx context.Context, event *model.OrderEvent) error {
	if err := r.conn(ctx).Create(event).Error; err != nil {
		return fmt.Errorf("创建订单事件: %w", err)
	}
	return nil
}

func (r *orderRepository) FilesByOrder(ctx context.Context, orderID string) ([]model.OrderFile, error) {
	var list []model.OrderFile
	if err := r.conn(ctx).Where("order_id = ?", orderID).Order("created_at ASC, id ASC").Find(&list).Error; err != nil {
		return nil, fmt.Errorf("查询订单附件: %w", err)
	}
	return list, nil
}

func (r *orderRepository) GetFile(ctx context.Context, id string) (*model.OrderFile, error) {
	var file model.OrderFile
	if err := r.conn(ctx).Where("id = ?", id).First(&file).Error; err != nil {
		return nil, err
	}
	return &file, nil
}

func (r *orderRepository) CreateFile(ctx context.Context, file *model.OrderFile) error {
	if err := r.conn(ctx).Create(file).Error; err != nil {
		return fmt.Errorf("创建订单附件: %w", err)
	}
	return nil
}

func (r *orderRepository) UpdateFile(ctx context.Context, file *model.OrderFile) error {
	if err := r.conn(ctx).Save(file).Error; err != nil {
		return fmt.Errorf("保存订单附件: %w", err)
	}
	return nil
}

func (r *orderRepository) DeleteFile(ctx context.Context, id string) error {
	if err := r.conn(ctx).Where("id = ?", id).Delete(&model.OrderFile{}).Error; err != nil {
		return fmt.Errorf("删除订单附件: %w", err)
	}
	return nil
}

func (r *orderRepository) ListWonDealsWithoutOrder(ctx context.Context) ([]model.Deal, error) {
	var list []model.Deal
	if err := r.conn(ctx).
		Where("stage = ? AND (order_id IS NULL OR order_id = '')", "成交").
		Order("closed_at ASC").
		Find(&list).Error; err != nil {
		return nil, fmt.Errorf("查询已成交未建单商机: %w", err)
	}
	return list, nil
}

func (r *orderRepository) ListAllDeals(ctx context.Context) ([]model.Deal, error) {
	var list []model.Deal
	if err := r.conn(ctx).Find(&list).Error; err != nil {
		return nil, fmt.Errorf("查询商机全集: %w", err)
	}
	return list, nil
}

func (r *orderRepository) UpdateDeal(ctx context.Context, deal *model.Deal) error {
	if err := r.conn(ctx).Save(deal).Error; err != nil {
		return fmt.Errorf("保存商机: %w", err)
	}
	return nil
}
