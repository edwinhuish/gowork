package model

import "time"

// CustomerActivity 映射 customer_activities 表（客户跟进记录）。
type CustomerActivity struct {
	ID           string     `gorm:"column:id;primaryKey" json:"id"`
	CustomerID   string     `gorm:"column:customer_id" json:"customerId"`
	Type         string     `gorm:"column:type" json:"type"`
	Content      string     `gorm:"column:content" json:"content"`
	OperatorID   string     `gorm:"column:operator_id" json:"operatorId"`
	NextReminder string     `gorm:"column:next_reminder" json:"nextReminder"`
	EditedBy     string     `gorm:"column:edited_by" json:"editedBy"`
	CreatedAt    time.Time  `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt    *time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

// TableName 固定表名。
func (CustomerActivity) TableName() string { return "customer_activities" }

// Deal 映射 deals 表（迁移自 GoodJob，表名与列名沿用 Node 原库）。
//
// 客户列表的派生字段只用到 stage/amount/archived_at/closed_at/stage_changed_at；
// 商机列表端点要用完整字段，所以这里一次性声明全列。列只在 Node 侧演进，
// 这里不负责建表。
type Deal struct {
	ID         string `gorm:"column:id;primaryKey" json:"id"`
	CustomerID string `gorm:"column:customer_id" json:"customerId"`
	Title      string `gorm:"column:title" json:"title"`
	Stage      string `gorm:"column:stage" json:"stage"`

	Product         string  `gorm:"column:product" json:"product"`
	Quantity        int     `gorm:"column:quantity" json:"quantity"`
	UnitPrice       float64 `gorm:"column:unit_price" json:"unitPrice"`
	ItemsJSON       string  `gorm:"column:items_json" json:"itemsJson"`
	Amount          float64 `gorm:"column:amount" json:"amount"`
	Currency        string  `gorm:"column:currency" json:"currency"`
	AmountType      string  `gorm:"column:amount_type" json:"amountType"`
	OwnerID         string  `gorm:"column:owner_id" json:"ownerId"`
	TeamID          string  `gorm:"column:team_id" json:"teamId"`
	NextAction      string  `gorm:"column:next_action" json:"nextAction"`
	NextActionAt    string  `gorm:"column:next_action_at" json:"nextActionAt"`
	ExpectedCloseAt string  `gorm:"column:expected_close_at" json:"expectedCloseAt"`

	ArchivedAt     *time.Time `gorm:"column:archived_at" json:"archivedAt"`
	ClosedAt       *time.Time `gorm:"column:closed_at" json:"closedAt"`
	StageChangedAt *time.Time `gorm:"column:stage_changed_at" json:"stageChangedAt"`

	WonReason          string `gorm:"column:won_reason" json:"wonReason"`
	LostReason         string `gorm:"column:lost_reason" json:"lostReason"`
	LostReasonCategory string `gorm:"column:lost_reason_category" json:"lostReasonCategory"`
	RevisitAt          string `gorm:"column:revisit_at" json:"revisitAt"`
	OrderID            string `gorm:"column:order_id" json:"orderId"`
	PackagingPlanID    string `gorm:"column:packaging_plan_id" json:"packagingPlanId"`

	UpdatedAt time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

// TableName 固定表名。
func (Deal) TableName() string { return "deals" }

// DealEvent 映射 deal_events 表（商机事件流）。
//
// 注意类型列在库里叫 event_type（不是 type）；from_stage/to_stage 等 JSON 为空时
// Node 返回 undefined（键不出现），Go 侧用指针 + omitempty 对齐。
type DealEvent struct {
	ID                string    `gorm:"column:id;primaryKey" json:"id"`
	DealID            string    `gorm:"column:deal_id" json:"dealId"`
	Type              string    `gorm:"column:event_type" json:"type"`
	Content           string    `gorm:"column:content" json:"content"`
	OperatorID        string    `gorm:"column:operator_id" json:"operatorId"`
	FromStage         *string   `gorm:"column:from_stage" json:"fromStage,omitempty"`
	ToStage           *string   `gorm:"column:to_stage" json:"toStage,omitempty"`
	NextAction        *string   `gorm:"column:next_action" json:"nextAction,omitempty"`
	NextActionAt      *string   `gorm:"column:next_action_at" json:"nextActionAt,omitempty"`
	RelatedDocumentID *string   `gorm:"column:related_document_id" json:"relatedDocumentId,omitempty"`
	CreatedAt         time.Time `gorm:"column:created_at" json:"createdAt"`
}

// TableName 固定表名。
func (DealEvent) TableName() string { return "deal_events" }

// WhatsAppBinding 映射 whatsapp_bindings 表（只取客户与号码两列）。
//
// customer_id 在库里有唯一索引，一个客户至多一条绑定。
type WhatsAppBinding struct {
	ID          string `gorm:"column:id;primaryKey" json:"id"`
	CustomerID  string `gorm:"column:customer_id" json:"customerId"`
	PhoneNumber string `gorm:"column:phone_number" json:"phoneNumber"`
}

// TableName 固定表名。
func (WhatsAppBinding) TableName() string { return "whatsapp_bindings" }

// CustomerIntelligenceSuggestion 映射 customer_intelligence_suggestions 表。
//
// 注意状态列在库里叫 suggestion_status（不是 status），映射时不能想当然。
type CustomerIntelligenceSuggestion struct {
	ID         string    `gorm:"column:id;primaryKey" json:"id"`
	TeamID     string    `gorm:"column:team_id" json:"teamId"`
	OwnerID    string    `gorm:"column:owner_id" json:"ownerId"`
	CustomerID string    `gorm:"column:customer_id" json:"customerId"`
	Status     string    `gorm:"column:suggestion_status" json:"status"`
	CreatedAt  time.Time `gorm:"column:created_at" json:"createdAt"`
}

// TableName 固定表名。
func (CustomerIntelligenceSuggestion) TableName() string {
	return "customer_intelligence_suggestions"
}
