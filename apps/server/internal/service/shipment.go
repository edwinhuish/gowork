package service

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/authz"
	"example.com/app/internal/pkg/role"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// ShipmentService 负责发货单列表。
//
// 对齐 GoodJob GET /api/tools/shipments（packages/backend/src/routes/tools.ts:1462）。
// 可见性与 canSeeOwner 不同：管理/经理看本团队全部，其余（含销售）只看自己名下；
// 平台身份一律看不到。
type ShipmentService interface {
	List(ctx context.Context, actor *ctxs.Principal) ([]dto.ShipmentResponse, error)
}

type shipmentService struct {
	shipments repository.ShipmentRepository
}

// NewShipmentService 构造发货单服务。
func NewShipmentService(shipments repository.ShipmentRepository) ShipmentService {
	return &shipmentService{shipments: shipments}
}

func (s *shipmentService) List(ctx context.Context, actor *ctxs.Principal) ([]dto.ShipmentResponse, error) {
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return nil, err
	}

	// canSeeTeamShipments：非平台身份且角色为 super_admin/admin/manager。
	canSeeTeam := actor.Role == role.SuperAdmin || actor.Role == role.Admin || actor.Role == role.Manager

	var rows []model.Shipment
	var err error
	if canSeeTeam {
		if actor.TeamID() == "" {
			return []dto.ShipmentResponse{}, nil
		}
		rows, err = s.shipments.ListByTeam(ctx, actor.TeamID())
	} else {
		rows, err = s.shipments.ListByOwner(ctx, actor.UserID)
	}
	if err != nil {
		return nil, fmt.Errorf("读取发货单列表: %w", err)
	}

	out := make([]dto.ShipmentResponse, 0, len(rows))
	for i := range rows {
		out = append(out, shipmentToResponse(&rows[i]))
	}
	// 与 Node 一致再按 updatedAt 倒序稳一次。
	sort.SliceStable(out, func(i, j int) bool { return out[i].UpdatedAt > out[j].UpdatedAt })
	return out, nil
}

// shipmentToResponse 复刻 Node loadShipments 的逐字段口径。
func shipmentToResponse(s *model.Shipment) dto.ShipmentResponse {
	return dto.ShipmentResponse{
		ID:                 s.ID,
		ShipmentNo:         s.ShipmentNo,
		DealID:             s.DealID,
		DealTitle:          s.DealTitle,
		OrderID:            s.OrderID,
		CustomerName:       s.CustomerName,
		DestinationCountry: s.DestinationCountry,
		DestinationPort:    s.DestinationPort,
		DestinationAddress: derefString(s.DestinationAddress),
		Courier:            s.Courier,
		TrackingCode:       s.TrackingCode,
		TrackingImageURL:   s.TrackingImageURL,
		Status:             defaultStringOr(s.Status, "draft"),
		StatusSource:       defaultStringOr(s.StatusSource, "local"),
		LastSyncedAt:       emptyToNil(s.LastSyncedAt),
		SyncError:          s.SyncError,
		TrackingEvents:     parseTrackingEvents(s.TrackingEvents),
		ShippedAt:          s.ShippedAt,
		EstimatedArrival:   s.EstimatedArrival,
		Note:               derefString(s.Note),
		Items:              parseShipmentItems(s.Items),
		OwnerID:            s.OwnerID,
		TeamID:             s.TeamID,
		UpdatedAt:          formatOptionalTimeOrEmpty(s.UpdatedAt),
	}
}

// emptyToNil 复刻 `value || undefined`：空串视为无值（键缺失）。
func emptyToNil(s *string) *string {
	if s == nil || *s == "" {
		return nil
	}
	return s
}

// defaultStringOr 与 Node `row.x || fallback` 等价：空串回落默认值。
// （与 defaultString 的区别：本函数接收非指针字符串。）
func defaultStringOr(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

// parseTrackingEvents 解析 tracking_events JSON 列：空/非法回空数组（Node parseJsonObject 的 [] 兜底）。
func parseTrackingEvents(raw *string) []dto.TrackingEventView {
	out := []dto.TrackingEventView{}
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return out
	}
	if err := json.Unmarshal([]byte(*raw), &out); err != nil {
		return []dto.TrackingEventView{}
	}
	if out == nil {
		return []dto.TrackingEventView{}
	}
	return out
}

// parseShipmentItems 解析 items JSON 列：空/非法回空数组。
func parseShipmentItems(raw *string) []dto.ShipmentItemView {
	out := []dto.ShipmentItemView{}
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return out
	}
	if err := json.Unmarshal([]byte(*raw), &out); err != nil {
		return []dto.ShipmentItemView{}
	}
	if out == nil {
		return []dto.ShipmentItemView{}
	}
	return out
}
