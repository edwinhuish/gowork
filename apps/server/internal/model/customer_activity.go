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

// Deal 映射 deals 表。这里只声明客户列表派生字段用到的列，
// 其余列（商品明细、输赢原因等）在实现商机模块时再补。
type Deal struct {
	ID             string     `gorm:"column:id;primaryKey" json:"id"`
	CustomerID     string     `gorm:"column:customer_id" json:"customerId"`
	Stage          string     `gorm:"column:stage" json:"stage"`
	Amount         float64    `gorm:"column:amount" json:"amount"`
	ArchivedAt     *time.Time `gorm:"column:archived_at" json:"archivedAt"`
	ClosedAt       *time.Time `gorm:"column:closed_at" json:"closedAt"`
	StageChangedAt *time.Time `gorm:"column:stage_changed_at" json:"stageChangedAt"`
}

// TableName 固定表名。
func (Deal) TableName() string { return "deals" }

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
