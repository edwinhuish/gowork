package model

import "time"

// Customer 映射 customers 表（迁移自 GoodJob，表名与列名沿用 Node 原库）。
//
// 列只在 Node 侧 create/alter 时演进，这里不负责建表——生产库的表结构以 Node 的
// mysql-store.ts 为准，Go 侧只做映射。created_at 由数据库默认值填充。
type Customer struct {
	ID           string     `gorm:"column:id;primaryKey" json:"id"`
	Company      string     `gorm:"column:company" json:"company"`
	Country      string     `gorm:"column:country" json:"country"`
	Contact      string     `gorm:"column:contact" json:"contact"`
	Whatsapp     string     `gorm:"column:whatsapp" json:"whatsapp"`
	Wechat       string     `gorm:"column:wechat" json:"wechat"`
	OtherNotes   string     `gorm:"column:other_notes" json:"otherNotes"`
	OwnerID      string     `gorm:"column:owner_id" json:"ownerId"`
	TeamID       string     `gorm:"column:team_id" json:"teamId"`
	Stage        string     `gorm:"column:stage" json:"stage"`
	Amount       float64    `gorm:"column:amount" json:"amount"`
	Health       int        `gorm:"column:health" json:"health"`
	Source       string     `gorm:"column:customer_source" json:"source"`
	Grade        string     `gorm:"column:customer_grade" json:"grade"`
	Lifecycle    string     `gorm:"column:lifecycle_status" json:"lifecycleStatus"`
	WonAt        *time.Time `gorm:"column:won_at" json:"wonAt"`
	WonByDealID  string     `gorm:"column:won_by_deal_id" json:"wonByDealId"`
	NextReminder string     `gorm:"column:next_reminder" json:"nextReminder"`
	WecomBound   bool       `gorm:"column:wecom_bound" json:"wecomBound"`

	BillingName          string `gorm:"column:billing_name" json:"billingName"`
	CompanyFullName      string `gorm:"column:company_full_name" json:"companyFullName"`
	BillingAddress       string `gorm:"column:billing_address" json:"billingAddress"`
	DocumentContact      string `gorm:"column:document_contact" json:"documentContact"`
	ContactRemark        string `gorm:"column:contact_remark" json:"contactRemark"`
	Phone                string `gorm:"column:phone" json:"phone"`
	Email                string `gorm:"column:email" json:"email"`
	Website              string `gorm:"column:website" json:"website"`
	DefaultPortDischarge string `gorm:"column:default_port_discharge" json:"defaultPortDischarge"`
	DefaultIncoterm      string `gorm:"column:default_incoterm" json:"defaultIncoterm"`
	DefaultPaymentTerm   string `gorm:"column:default_payment_term" json:"defaultPaymentTerm"`

	// 公池/归属流转相关列：Node 侧由 ensureColumn 补齐，旧库可能缺列。
	PoolStatus       string     `gorm:"column:pool_status" json:"poolStatus"`
	PreviousOwnerID  string     `gorm:"column:previous_owner_id" json:"previousOwnerId"`
	ReleasedBy       string     `gorm:"column:released_by" json:"releasedBy"`
	ReleasedAt       *time.Time `gorm:"column:released_at" json:"releasedAt"`
	ReleaseReason    string     `gorm:"column:release_reason" json:"releaseReason"`
	ClaimedAt        *time.Time `gorm:"column:claimed_at" json:"claimedAt"`
	OwnershipVersion int        `gorm:"column:ownership_version" json:"ownershipVersion"`

	CreatedAt time.Time `gorm:"column:created_at" json:"createdAt"`
}

// TableName 固定表名：Node 原库用的是复数 customers。
func (Customer) TableName() string { return "customers" }

// IsPublic 判断客户是否处于公池（未被任何人认领）。
//
// 对齐 Node 的 isPublicCustomer：只认 pool_status === "public"。
func (c *Customer) IsPublic() bool { return c.PoolStatus == "public" }
