package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
)

// CustomerRepository 是客户读写的数据访问接口。
//
// 读方法服务客户列表端点；写方法服务客户创建 / 更新 / 批量删除 / 跟进记录
// （见契约 5b 节）。可见性规则（谁能看哪个客户）不在这里做：那是业务规则，
// 放在 service 层。仓储只提供「按团队取」「按归属人取」这类原始查询。
type CustomerRepository interface {
	// Create 新建一条客户。ID 由调用方生成后填进 model 再传入。
	Create(ctx context.Context, customer *model.Customer) error
	// CreateActivity 新建一条跟进记录。ID 由调用方生成后填进 model 再传入。
	CreateActivity(ctx context.Context, activity *model.CustomerActivity) error
	// ActivityByID 按主键取一条跟进记录，查不到返回 gorm.ErrRecordNotFound。
	// 插件同日重跑的改写路径按 id 精确取用。
	ActivityByID(ctx context.Context, id string) (*model.CustomerActivity, error)
	// UpdateActivity 保存跟进记录的全量字段（写路径已先按主键查出再改）。
	UpdateActivity(ctx context.Context, activity *model.CustomerActivity) error
	// ListByTeam 取某团队的全部客户。
	ListByTeam(ctx context.Context, teamID string) ([]model.Customer, error)
	// ListByOwner 取某团队下归属指定人的客户。
	ListByOwner(ctx context.Context, teamID, ownerID string) ([]model.Customer, error)
	// ActivitiesByCustomer 取指定客户的跟进记录，按创建时间倒序（最新在前）。
	ActivitiesByCustomer(ctx context.Context, customerIDs []string) ([]model.CustomerActivity, error)
	// DealsByCustomer 取指定客户的全部商机。
	DealsByCustomer(ctx context.Context, customerIDs []string) ([]model.Deal, error)
	// WhatsAppBindingsByCustomer 取指定客户的 WhatsApp 绑定。
	WhatsAppBindingsByCustomer(ctx context.Context, customerIDs []string) ([]model.WhatsAppBinding, error)
	// PendingSuggestionsByCustomer 取指定客户的待处理智能建议，按创建时间倒序。
	PendingSuggestionsByCustomer(ctx context.Context, customerIDs []string) ([]model.CustomerIntelligenceSuggestion, error)
	// Update 保存客户的全量字段（写路径已先按主键查出再改，按主键整行覆盖）。
	Update(ctx context.Context, customer *model.Customer) error
	// DeleteActivitiesByCustomerIDs 删除指定客户的全部跟进记录，返回删除行数。
	DeleteActivitiesByCustomerIDs(ctx context.Context, customerIDs []string) (int64, error)
	// DeleteSuggestionsByCustomerIDs 删除指定客户的全部智能建议，返回删除行数。
	DeleteSuggestionsByCustomerIDs(ctx context.Context, customerIDs []string) (int64, error)
	// DealsIDsByCustomerIDs 取指定客户全部商机的主键（批量删除时要级联删事件）。
	DealIDsByCustomerIDs(ctx context.Context, customerIDs []string) ([]string, error)
	// DeleteDealsByCustomerIDs 删除指定客户的全部商机，返回删除行数。
	DeleteDealsByCustomerIDs(ctx context.Context, customerIDs []string) (int64, error)
	// DeleteDealEventsByDealIDs 删除指定商机的全部事件，返回删除行数。
	DeleteDealEventsByDealIDs(ctx context.Context, dealIDs []string) (int64, error)
	// DeleteCustomersByIDs 按主键删除客户，返回删除行数。
	DeleteCustomersByIDs(ctx context.Context, ids []string) (int64, error)
	// TodosOwnedBy 取某人名下的全部待办（批量删除时按客户名清理本人待办用）。
	TodosOwnedBy(ctx context.Context, ownerID string) ([]model.Todo, error)
	// DeleteTodosByIDs 按主键删除待办，返回删除行数。
	DeleteTodosByIDs(ctx context.Context, ids []string) (int64, error)
	// GetByID 按主键取一条客户，查不到返回 gorm.ErrRecordNotFound。
	// 线索转化（existing 分支与已转回放）按 id 精确取用。
	GetByID(ctx context.Context, id string) (*model.Customer, error)
}

type customerRepository struct {
	db *gorm.DB
}

// NewCustomerRepository 构造客户仓储。
func NewCustomerRepository(db *gorm.DB) CustomerRepository {
	return &customerRepository{db: db}
}

// conn 取这次操作该用的连接：ctx 里带着事务就用事务，否则用池子。
func (r *customerRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

func (r *customerRepository) ListByTeam(ctx context.Context, teamID string) ([]model.Customer, error) {
	var list []model.Customer
	err := r.conn(ctx).Where("team_id = ?", teamID).Order("created_at DESC").Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询团队 %s 的客户: %w", teamID, err)
	}
	return list, nil
}

func (r *customerRepository) ListByOwner(ctx context.Context, teamID, ownerID string) ([]model.Customer, error) {
	var list []model.Customer
	err := r.conn(ctx).
		Where("team_id = ? AND owner_id = ?", teamID, ownerID).
		Order("created_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询团队 %s 归属人 %s 的客户: %w", teamID, ownerID, err)
	}
	return list, nil
}

func (r *customerRepository) ActivitiesByCustomer(ctx context.Context, customerIDs []string) ([]model.CustomerActivity, error) {
	if len(customerIDs) == 0 {
		return nil, nil
	}
	var list []model.CustomerActivity
	err := r.conn(ctx).
		Where("customer_id IN ?", customerIDs).
		Order("created_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询客户跟进记录: %w", err)
	}
	return list, nil
}

func (r *customerRepository) DealsByCustomer(ctx context.Context, customerIDs []string) ([]model.Deal, error) {
	if len(customerIDs) == 0 {
		return nil, nil
	}
	var list []model.Deal
	err := r.conn(ctx).
		Where("customer_id IN ?", customerIDs).
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询客户商机: %w", err)
	}
	return list, nil
}

func (r *customerRepository) WhatsAppBindingsByCustomer(ctx context.Context, customerIDs []string) ([]model.WhatsAppBinding, error) {
	if len(customerIDs) == 0 {
		return nil, nil
	}
	var list []model.WhatsAppBinding
	err := r.conn(ctx).
		Where("customer_id IN ?", customerIDs).
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询客户 WhatsApp 绑定: %w", err)
	}
	return list, nil
}

func (r *customerRepository) PendingSuggestionsByCustomer(ctx context.Context, customerIDs []string) ([]model.CustomerIntelligenceSuggestion, error) {
	if len(customerIDs) == 0 {
		return nil, nil
	}
	var list []model.CustomerIntelligenceSuggestion
	err := r.conn(ctx).
		Where("customer_id IN ? AND suggestion_status = ?", customerIDs, "pending").
		Order("created_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询客户待处理智能建议: %w", err)
	}
	return list, nil
}

func (r *customerRepository) Create(ctx context.Context, customer *model.Customer) error {
	if err := r.conn(ctx).Create(customer).Error; err != nil {
		return fmt.Errorf("写入客户: %w", err)
	}
	return nil
}

func (r *customerRepository) CreateActivity(ctx context.Context, activity *model.CustomerActivity) error {
	if err := r.conn(ctx).Create(activity).Error; err != nil {
		return fmt.Errorf("写入跟进记录: %w", err)
	}
	return nil
}

func (r *customerRepository) ActivityByID(ctx context.Context, id string) (*model.CustomerActivity, error) {
	var activity model.CustomerActivity
	if err := r.conn(ctx).Where("id = ?", id).First(&activity).Error; err != nil {
		return nil, err
	}
	return &activity, nil
}

func (r *customerRepository) UpdateActivity(ctx context.Context, activity *model.CustomerActivity) error {
	if err := r.conn(ctx).Save(activity).Error; err != nil {
		return fmt.Errorf("更新跟进记录: %w", err)
	}
	return nil
}

// Update 按主键整行覆盖。不要用 Updates（按非零列）：「把字段改回空串」这类
// 清空操作会被零值检查吞掉，与 Node 的 Object.assign 语义不一致。
func (r *customerRepository) Update(ctx context.Context, customer *model.Customer) error {
	if err := r.conn(ctx).Save(customer).Error; err != nil {
		return fmt.Errorf("更新客户 %s: %w", customer.ID, err)
	}
	return nil
}

// deleteByCustomers / deleteByDeals 是三条级联删除共用的形状：空入参直接返回 0。
func (r *customerRepository) deleteByCustomers(ctx context.Context, table string, customerIDs []string) (int64, error) {
	if len(customerIDs) == 0 {
		return 0, nil
	}
	res := r.conn(ctx).Table(table).Where("customer_id IN ?", customerIDs).Delete(nil)
	return res.RowsAffected, res.Error
}

func (r *customerRepository) DeleteActivitiesByCustomerIDs(ctx context.Context, customerIDs []string) (int64, error) {
	n, err := r.deleteByCustomers(ctx, "customer_activities", customerIDs)
	if err != nil {
		return 0, fmt.Errorf("删除客户跟进记录: %w", err)
	}
	return n, nil
}

func (r *customerRepository) DeleteSuggestionsByCustomerIDs(ctx context.Context, customerIDs []string) (int64, error) {
	n, err := r.deleteByCustomers(ctx, "customer_intelligence_suggestions", customerIDs)
	if err != nil {
		return 0, fmt.Errorf("删除客户智能建议: %w", err)
	}
	return n, nil
}

func (r *customerRepository) DealIDsByCustomerIDs(ctx context.Context, customerIDs []string) ([]string, error) {
	if len(customerIDs) == 0 {
		return nil, nil
	}
	var ids []string
	err := r.conn(ctx).Model(&model.Deal{}).
		Where("customer_id IN ?", customerIDs).
		Pluck("id", &ids).Error
	if err != nil {
		return nil, fmt.Errorf("查询客户商机主键: %w", err)
	}
	return ids, nil
}

func (r *customerRepository) DeleteDealsByCustomerIDs(ctx context.Context, customerIDs []string) (int64, error) {
	n, err := r.deleteByCustomers(ctx, "deals", customerIDs)
	if err != nil {
		return 0, fmt.Errorf("删除客户商机: %w", err)
	}
	return n, nil
}

func (r *customerRepository) DeleteDealEventsByDealIDs(ctx context.Context, dealIDs []string) (int64, error) {
	if len(dealIDs) == 0 {
		return 0, nil
	}
	res := r.conn(ctx).Where("deal_id IN ?", dealIDs).Delete(&model.DealEvent{})
	if res.Error != nil {
		return 0, fmt.Errorf("删除商机事件: %w", res.Error)
	}
	return res.RowsAffected, nil
}

func (r *customerRepository) DeleteCustomersByIDs(ctx context.Context, ids []string) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	res := r.conn(ctx).Where("id IN ?", ids).Delete(&model.Customer{})
	if res.Error != nil {
		return 0, fmt.Errorf("删除客户: %w", res.Error)
	}
	return res.RowsAffected, nil
}

func (r *customerRepository) TodosOwnedBy(ctx context.Context, ownerID string) ([]model.Todo, error) {
	var list []model.Todo
	err := r.conn(ctx).Where("owner_id = ?", ownerID).Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询用户待办: %w", err)
	}
	return list, nil
}

func (r *customerRepository) DeleteTodosByIDs(ctx context.Context, ids []string) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	res := r.conn(ctx).Where("id IN ?", ids).Delete(&model.Todo{})
	if res.Error != nil {
		return 0, fmt.Errorf("删除待办: %w", res.Error)
	}
	return res.RowsAffected, nil
}

func (r *customerRepository) GetByID(ctx context.Context, id string) (*model.Customer, error) {
	var customer model.Customer
	if err := r.conn(ctx).Where("id = ?", id).First(&customer).Error; err != nil {
		return nil, err
	}
	return &customer, nil
}
