package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
)

// ShipmentRepository 是发货单列表的读模型数据访问接口（仅服务 GET /api/tools/shipments）。
type ShipmentRepository interface {
	// ListByTeam 取某团队的全部发货单，顺序对齐 Node loadShipments（updated_at DESC）。
	ListByTeam(ctx context.Context, teamID string) ([]model.Shipment, error)
	// ListByOwner 取某个用户的全部发货单（销售视角），顺序同上。
	ListByOwner(ctx context.Context, ownerID string) ([]model.Shipment, error)
}

type shipmentRepository struct {
	db *gorm.DB
}

// NewShipmentRepository 构造发货单仓储。
func NewShipmentRepository(db *gorm.DB) ShipmentRepository {
	return &shipmentRepository{db: db}
}

func (r *shipmentRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

func (r *shipmentRepository) ListByTeam(ctx context.Context, teamID string) ([]model.Shipment, error) {
	var list []model.Shipment
	err := r.conn(ctx).
		Where("team_id = ?", teamID).
		Order("updated_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询团队 %s 的发货单: %w", teamID, err)
	}
	return list, nil
}

func (r *shipmentRepository) ListByOwner(ctx context.Context, ownerID string) ([]model.Shipment, error) {
	var list []model.Shipment
	err := r.conn(ctx).
		Where("owner_id = ?", ownerID).
		Order("updated_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询用户 %s 的发货单: %w", ownerID, err)
	}
	return list, nil
}
