package model

import "time"

// Shipment 映射 shipments 表（迁移自 GoodJob），只做读模型。
//
// loadShipments 几乎全部列都 `|| ""`（NOT NULL DEFAULT ”），所以绝大多数用 string。
// 例外：destination_address/note 是 TEXT（可空，仍 `|| ""`）；tracking_events/items 是 JSON 列，
// 原样读成字符串再解析；last_synced_at 虽为 varchar，但 Node 给 `|| undefined`（空串→键缺失）；
// order_id 较新，老库可能有 NULL，`|| ""`；updated_at 是时间列。
type Shipment struct {
	ID         string `gorm:"column:id;primaryKey" json:"id"`
	ShipmentNo string `gorm:"column:shipment_no" json:"shipmentNo"`
	DealID     string `gorm:"column:deal_id" json:"dealId"`
	DealTitle  string `gorm:"column:deal_title" json:"dealTitle"`

	CustomerName       string  `gorm:"column:customer_name" json:"customerName"`
	DestinationCountry string  `gorm:"column:destination_country" json:"destinationCountry"`
	DestinationPort    string  `gorm:"column:destination_port" json:"destinationPort"`
	DestinationAddress *string `gorm:"column:destination_address" json:"destinationAddress"`

	Courier          string `gorm:"column:courier" json:"courier"`
	TrackingCode     string `gorm:"column:tracking_code" json:"trackingCode"`
	TrackingImageURL string `gorm:"column:tracking_image_url" json:"trackingImageUrl"`

	Status         string  `gorm:"column:status" json:"status"`
	StatusSource   string  `gorm:"column:status_source" json:"statusSource"`
	LastSyncedAt   *string `gorm:"column:last_synced_at" json:"lastSyncedAt"`
	SyncError      string  `gorm:"column:sync_error" json:"syncError"`
	TrackingEvents *string `gorm:"column:tracking_events" json:"trackingEvents"`

	ShippedAt        string  `gorm:"column:shipped_at" json:"shippedAt"`
	EstimatedArrival string  `gorm:"column:estimated_arrival" json:"estimatedArrival"`
	Note             *string `gorm:"column:note" json:"note"`
	Items            *string `gorm:"column:items" json:"items"`

	OrderID string `gorm:"column:order_id" json:"orderId"`

	OwnerID   string     `gorm:"column:owner_id" json:"ownerId"`
	TeamID    string     `gorm:"column:team_id" json:"teamId"`
	UpdatedAt *time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

// TableName 固定表名。
func (Shipment) TableName() string { return "shipments" }
