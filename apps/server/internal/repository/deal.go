package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
)

// DealRepository 是商机的数据访问接口。
//
// 读方法服务商机列表端点（纯读）；写方法服务线索转化建商机（契约 6a.8）。
// deals 表按团队取全量，可见性（canSeeOwner）与事件裁剪放在 service 层；
// deal_events 按 deal id 集合取。
type DealRepository interface {
	// ListByTeam 取某团队的全部商机。Node 的 loadDeals 是 SELECT * 无 ORDER BY，
	// 这里同样不排序（排序与否由对拍脚本在比较前按 id 归一）。
	ListByTeam(ctx context.Context, teamID string) ([]model.Deal, error)

	// EventsByDeal 取指定商机的事件流，按 created_at 倒序（对齐 Node loadDealEvents）。
	EventsByDeal(ctx context.Context, dealIDs []string) ([]model.DealEvent, error)

	// GetByID 按主键取一条商机，查不到返回 gorm.ErrRecordNotFound。
	GetByID(ctx context.Context, id string) (*model.Deal, error)

	// Create 新建一条商机。ID 由调用方生成后填进 model 再传入。
	Create(ctx context.Context, deal *model.Deal) error

	// CreateEvent 新建一条商机事件。ID 由调用方生成后填进 model 再传入。
	CreateEvent(ctx context.Context, event *model.DealEvent) error

	// Update 按主键整行覆盖（写路径先查后改；不用 Updates 是避免零值被吞，
	// 与 Node 的 Object.assign 语义一致）。
	Update(ctx context.Context, deal *model.Deal) error

	// Delete 删除商机行（DELETE /api/deals/{id} 前置校验在 service 层）。
	Delete(ctx context.Context, id string) error

	// DeleteEventsByDeal 删除商机的事件流。
	DeleteEventsByDeal(ctx context.Context, dealID string) error

	// DeleteTodosByDeal 删除挂在商机上的待办，返回删除行数（对齐 Node 响应里的 removed.todos）。
	DeleteTodosByDeal(ctx context.Context, dealID string) (int64, error)

	// TradeDocumentsByDeal 取商机关联的单据（删除前置校验；generate-customs 取最新 PI/CI）。
	TradeDocumentsByDeal(ctx context.Context, dealID string) ([]model.TradeDocument, error)

	// GetPackagingPlan 取团队下的包装方案（packaging-plan 关联端点校验用）；
	// 本库无 packaging_plans 表，当前恒返回 notfound 标记，由 service 决定 503/404。
	GetPackagingPlan(ctx context.Context, teamID, planID string) (string, error)
}

type dealRepository struct {
	db *gorm.DB
}

// NewDealRepository 构造商机仓储。
func NewDealRepository(db *gorm.DB) DealRepository {
	return &dealRepository{db: db}
}

func (r *dealRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

func (r *dealRepository) ListByTeam(ctx context.Context, teamID string) ([]model.Deal, error) {
	var list []model.Deal
	if err := r.conn(ctx).Where("team_id = ?", teamID).Find(&list).Error; err != nil {
		return nil, fmt.Errorf("查询团队 %s 的商机: %w", teamID, err)
	}
	return list, nil
}

func (r *dealRepository) EventsByDeal(ctx context.Context, dealIDs []string) ([]model.DealEvent, error) {
	if len(dealIDs) == 0 {
		return []model.DealEvent{}, nil
	}
	var list []model.DealEvent
	err := r.conn(ctx).Where("deal_id IN ?", dealIDs).Order("created_at DESC").Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询商机事件: %w", err)
	}
	return list, nil
}

func (r *dealRepository) GetByID(ctx context.Context, id string) (*model.Deal, error) {
	var deal model.Deal
	if err := r.conn(ctx).Where("id = ?", id).First(&deal).Error; err != nil {
		return nil, err
	}
	return &deal, nil
}

func (r *dealRepository) Create(ctx context.Context, deal *model.Deal) error {
	if err := r.conn(ctx).Create(deal).Error; err != nil {
		return fmt.Errorf("写入商机: %w", err)
	}
	return nil
}

func (r *dealRepository) CreateEvent(ctx context.Context, event *model.DealEvent) error {
	if err := r.conn(ctx).Create(event).Error; err != nil {
		return fmt.Errorf("写入商机事件: %w", err)
	}
	return nil
}

func (r *dealRepository) Update(ctx context.Context, deal *model.Deal) error {
	if err := r.conn(ctx).Save(deal).Error; err != nil {
		return fmt.Errorf("更新商机 %s: %w", deal.ID, err)
	}
	return nil
}

func (r *dealRepository) Delete(ctx context.Context, id string) error {
	if err := r.conn(ctx).Where("id = ?", id).Delete(&model.Deal{}).Error; err != nil {
		return fmt.Errorf("删除商机 %s: %w", id, err)
	}
	return nil
}

func (r *dealRepository) DeleteEventsByDeal(ctx context.Context, dealID string) error {
	if err := r.conn(ctx).Where("deal_id = ?", dealID).Delete(&model.DealEvent{}).Error; err != nil {
		return fmt.Errorf("删除商机事件 %s: %w", dealID, err)
	}
	return nil
}

func (r *dealRepository) DeleteTodosByDeal(ctx context.Context, dealID string) (int64, error) {
	res := r.conn(ctx).Where("deal_id = ?", dealID).Delete(&model.Todo{})
	if res.Error != nil {
		return 0, fmt.Errorf("删除商机待办 %s: %w", dealID, res.Error)
	}
	return res.RowsAffected, nil
}

func (r *dealRepository) TradeDocumentsByDeal(ctx context.Context, dealID string) ([]model.TradeDocument, error) {
	var list []model.TradeDocument
	if err := r.conn(ctx).Where("deal_id = ?", dealID).Find(&list).Error; err != nil {
		return nil, fmt.Errorf("查询商机关联单据 %s: %w", dealID, err)
	}
	return list, nil
}

// GetPackagingPlan 本库无包装方案库（Node 的 getPackagingPlanRepository 缺失场景），
// 与 Node 一致返回不可用，service 层映射 503「包装方案库不可用」。
func (r *dealRepository) GetPackagingPlan(context.Context, string, string) (string, error) {
	return "", errs.New(503, "包装方案库不可用")
}
