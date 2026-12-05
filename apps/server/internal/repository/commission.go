package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
)

// CommissionRepository 是提成模块的只读数据访问接口。
//
// 权限与归属过滤（谁能看谁）是业务规则，放在 service 层；仓储只负责按团队 / 月份 / 主键
// 取数，排序与 Node 的 loader 保持一致（见 mysql-store.ts 里各 load* 的 ORDER BY）。
type CommissionRepository interface {
	// ListProductsByTeam 取某团队可见的产品：team_id = 团队，或 team_id = "all"（全公司通用）。
	// 顺序对齐 loadCommissionProducts：启用在前、updated_at DESC。
	ListProductsByTeam(ctx context.Context, teamID string) ([]model.CommissionProduct, error)
	// ListRulesByProductIDs 按产品 id 取规则；空入参返回空切片，不会退化成取全集。
	// 顺序对齐 loadCommissionRules：enabled DESC、created_at DESC。
	ListRulesByProductIDs(ctx context.Context, productIDs []string) ([]model.CommissionRule, error)
	// ListSalesRecordsByMonth 取某月全部销售记录，由 service 再做归属过滤。
	// 顺序对齐 loadMonthlySalesRecords：month_value DESC、updated_at DESC。
	ListSalesRecordsByMonth(ctx context.Context, month string) ([]model.MonthlySalesRecord, error)
	// ListCalculationsByMonth 取某月全部计算单（含历史版本 is_current = 0）。
	// 顺序对齐 loadCommissionCalculations：month_value DESC、calculated_at DESC。
	ListCalculationsByMonth(ctx context.Context, month string) ([]model.CommissionCalculation, error)
	// ListItemsByCalculationIDs 按计算单 id 取明细；空入参返回空切片。
	// 顺序对齐 loadCommissionItems：created_at DESC。
	ListItemsByCalculationIDs(ctx context.Context, calculationIDs []string) ([]model.CommissionItem, error)
	// ListActiveUsersByTeam 取某团队的全部在职账号（status = "active"），供审核人挑选归属人。
	ListActiveUsersByTeam(ctx context.Context, teamID string) ([]model.User, error)
	// TeamUserIDs 取某团队全部账号 id（不限状态），用于判断目标归属人是否属于本团队。
	TeamUserIDs(ctx context.Context, teamID string) ([]string, error)
}

type commissionRepository struct {
	db *gorm.DB
}

// NewCommissionRepository 构造提成仓储。
func NewCommissionRepository(db *gorm.DB) CommissionRepository {
	return &commissionRepository{db: db}
}

func (r *commissionRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

func (r *commissionRepository) ListProductsByTeam(ctx context.Context, teamID string) ([]model.CommissionProduct, error) {
	var list []model.CommissionProduct
	err := r.conn(ctx).
		Where("team_id = ? OR team_id = ?", teamID, "all").
		Order("status = 'active' DESC").
		Order("updated_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询团队 %s 的提成产品: %w", teamID, err)
	}
	return list, nil
}

func (r *commissionRepository) ListRulesByProductIDs(ctx context.Context, productIDs []string) ([]model.CommissionRule, error) {
	if len(productIDs) == 0 {
		return []model.CommissionRule{}, nil
	}
	var list []model.CommissionRule
	err := r.conn(ctx).
		Where("product_id IN ?", productIDs).
		Order("enabled DESC").
		Order("created_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询提成规则: %w", err)
	}
	return list, nil
}

func (r *commissionRepository) ListSalesRecordsByMonth(ctx context.Context, month string) ([]model.MonthlySalesRecord, error) {
	var list []model.MonthlySalesRecord
	err := r.conn(ctx).
		Where("month_value = ?", month).
		Order("month_value DESC").
		Order("updated_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询 %s 的销售记录: %w", month, err)
	}
	return list, nil
}

func (r *commissionRepository) ListCalculationsByMonth(ctx context.Context, month string) ([]model.CommissionCalculation, error) {
	var list []model.CommissionCalculation
	err := r.conn(ctx).
		Where("month_value = ?", month).
		Order("month_value DESC").
		Order("calculated_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询 %s 的提成计算单: %w", month, err)
	}
	return list, nil
}

func (r *commissionRepository) ListItemsByCalculationIDs(ctx context.Context, calculationIDs []string) ([]model.CommissionItem, error) {
	if len(calculationIDs) == 0 {
		return []model.CommissionItem{}, nil
	}
	var list []model.CommissionItem
	err := r.conn(ctx).
		Where("calculation_id IN ?", calculationIDs).
		Order("created_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询提成明细: %w", err)
	}
	return list, nil
}

func (r *commissionRepository) ListActiveUsersByTeam(ctx context.Context, teamID string) ([]model.User, error) {
	var list []model.User
	err := r.conn(ctx).
		Where("team_id = ? AND status = ?", teamID, model.UserStatusActive).
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询团队 %s 的账号: %w", teamID, err)
	}
	return list, nil
}

func (r *commissionRepository) TeamUserIDs(ctx context.Context, teamID string) ([]string, error) {
	var ids []string
	err := r.conn(ctx).
		Model(&model.User{}).
		Where("team_id = ?", teamID).
		Pluck("id", &ids).Error
	if err != nil {
		return nil, fmt.Errorf("查询团队 %s 的账号 id: %w", teamID, err)
	}
	return ids, nil
}
