package dto

// ShipmentItemView 是发货单里的一个装箱条目，对齐前端 models.ts 的 ShipmentItem。
// items JSON 列原样解析后透出，不做字段级兜底（Node 直接 JSON.parse 后返回）。
type ShipmentItemView struct {
	ID          string  `json:"id"`
	ProductName string  `json:"productName"`
	Model       string  `json:"model"`
	HsCode      string  `json:"hsCode"`
	Quantity    float64 `json:"quantity"`
	Unit        string  `json:"unit"`
	NetWeight   float64 `json:"netWeight"`
	GrossWeight float64 `json:"grossWeight"`
	Length      float64 `json:"length"`
	Width       float64 `json:"width"`
	Height      float64 `json:"height"`
	Volume      float64 `json:"volume"`
	Note        string  `json:"note"`
}

// TrackingEventView 是物流轨迹事件，对齐前端 models.ts 的 TrackingEvent。
type TrackingEventView struct {
	ID          string `json:"id"`
	Time        string `json:"time"`
	Status      string `json:"status"`
	Location    string `json:"location"`
	Description string `json:"description"`
}

// ShipmentResponse 是发货单列表里的一行，对齐前端 models.ts 的 Shipment 与 Node loadShipments。
//
// 序列化口径：
//   - 字符串列 `|| ""` 恒为字符串；status/statusSource 有默认 draft/local；
//   - destinationAddress/note 等 TEXT 列也 `|| ""`；
//   - lastSyncedAt 是 `|| undefined`：空串时键缺失（指针 + omitempty）；
//   - syncError `|| ""`（保留空串键）；
//   - trackingEvents/items 恒为数组（JSON 列解析，空/非法回 []）；
//   - updatedAt 有值为 ISO，无值时原值（这里给空串）。
type ShipmentResponse struct {
	ID         string `json:"id"`
	ShipmentNo string `json:"shipmentNo"`
	DealID     string `json:"dealId"`
	DealTitle  string `json:"dealTitle"`

	OrderID            string `json:"orderId"`
	CustomerName       string `json:"customerName"`
	DestinationCountry string `json:"destinationCountry"`
	DestinationPort    string `json:"destinationPort"`
	DestinationAddress string `json:"destinationAddress"`

	Courier          string `json:"courier"`
	TrackingCode     string `json:"trackingCode"`
	TrackingImageURL string `json:"trackingImageUrl"`

	Status       string `json:"status"`
	StatusSource string `json:"statusSource"`

	LastSyncedAt   *string             `json:"lastSyncedAt,omitempty"`
	SyncError      string              `json:"syncError"`
	TrackingEvents []TrackingEventView `json:"trackingEvents"`

	ShippedAt        string             `json:"shippedAt"`
	EstimatedArrival string             `json:"estimatedArrival"`
	Note             string             `json:"note"`
	Items            []ShipmentItemView `json:"items"`

	OwnerID   string `json:"ownerId"`
	TeamID    string `json:"teamId"`
	UpdatedAt string `json:"updatedAt"`
}

// ShipmentListResponse 是 GET /api/tools/shipments 的响应体：{shipments: [...]}。
type ShipmentListResponse struct {
	Shipments []ShipmentResponse `json:"shipments"`
}
