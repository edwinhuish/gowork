package model

import "time"

// Supplier 映射 suppliers 表（迁移自 GoodJob，表名与列名沿用 Node 原库）。
//
// 与客户的归属口径不同：供应商是公司共享的团队资产，全部读写按 team_id 过滤，
// owner_id 只是录入人。列结构以 Node supplier-repository.ts 的 ensureSupplierSchema 为准，
// 这里不负责建表。
type Supplier struct {
	ID      string `gorm:"column:id;primaryKey" json:"id"`
	OwnerID string `gorm:"column:owner_id" json:"ownerId"`
	TeamID  string `gorm:"column:team_id" json:"teamId"`
	// Code 对应列 supplier_code：对外可引用的稳定编号（SUP-0001 形式，团队内唯一）。
	Code            string `gorm:"column:supplier_code" json:"code"`
	Company         string `gorm:"column:company" json:"company"`
	CompanyFullName string `gorm:"column:company_full_name" json:"companyFullName"`
	Country         string `gorm:"column:country" json:"country"`
	Category        string `gorm:"column:category" json:"category"`
	Contact         string `gorm:"column:contact" json:"contact"`
	Phone           string `gorm:"column:phone" json:"phone"`
	Email           string `gorm:"column:email" json:"email"`
	Wechat          string `gorm:"column:wechat" json:"wechat"`
	Website         string `gorm:"column:website" json:"website"`
	Address         string `gorm:"column:address" json:"address"`
	PaymentTerm     string `gorm:"column:payment_term" json:"paymentTerm"`
	// LeadTimeDays 交货周期（天），0 = 未登记。
	LeadTimeDays int    `gorm:"column:lead_time_days" json:"leadTimeDays"`
	Grade        string `gorm:"column:grade" json:"grade"`
	Status       string `gorm:"column:status" json:"status"`
	Source       string `gorm:"column:source" json:"source"`
	Remark       string `gorm:"column:remark" json:"remark"`

	CreatedAt time.Time `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

// TableName 固定表名：Node 原库用的是复数 suppliers。
func (Supplier) TableName() string { return "suppliers" }
