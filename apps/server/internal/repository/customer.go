package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
)

// CustomerRepository 是客户读模型的数据访问接口。
//
// 目前只服务客户列表端点（纯读）。写入路径等到实现增删改时再加，
// 避免在没有真实写需求时提前设计事务边界。
//
// 可见性规则（谁能看哪个客户）不在这里做：那是业务规则，放在 service 层。
// 仓储只提供「按团队取」「按归属人取」这类原始查询。
type CustomerRepository interface {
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
