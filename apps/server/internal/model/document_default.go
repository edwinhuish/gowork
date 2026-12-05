package model

import "time"

// DocumentDefaultProfile 映射 document_default_profiles 表（主键 team_id）。
//
// 只做读模型：表由 Node 侧维护。可空列用指针，兜底口径（`|| ""` / 默认值）在 service 层。
// 库列名到线上字段的改名：brand_mark_text → brandMarkText（同名不同写法仍逐列映射）。
type DocumentDefaultProfile struct {
	TeamID               string     `gorm:"column:team_id;primaryKey" json:"teamId"`
	Seller               *string    `gorm:"column:seller" json:"seller"`
	BrandMarkText        *string    `gorm:"column:brand_mark_text" json:"brandMarkText"`
	SellerAddress        *string    `gorm:"column:seller_address" json:"sellerAddress"`
	SellerContact        *string    `gorm:"column:seller_contact" json:"sellerContact"`
	SellerPhone          *string    `gorm:"column:seller_phone" json:"sellerPhone"`
	SellerEmail          *string    `gorm:"column:seller_email" json:"sellerEmail"`
	SellerWebsite        *string    `gorm:"column:seller_website" json:"sellerWebsite"`
	SellerTaxNo          *string    `gorm:"column:seller_tax_no" json:"sellerTaxNo"`
	BankInfo             *string    `gorm:"column:bank_info" json:"bankInfo"`
	Currency             *string    `gorm:"column:currency" json:"currency"`
	Incoterm             *string    `gorm:"column:incoterm" json:"incoterm"`
	PaymentTerm          *string    `gorm:"column:payment_term" json:"paymentTerm"`
	ShippingMethod       *string    `gorm:"column:shipping_method" json:"shippingMethod"`
	PortLoading          *string    `gorm:"column:port_loading" json:"portLoading"`
	ValidityDays         int        `gorm:"column:validity_days" json:"validityDays"`
	Notes                *string    `gorm:"column:notes" json:"notes"`
	Language             *string    `gorm:"column:language" json:"language"`
	TemplateStyle        *string    `gorm:"column:template_style" json:"templateStyle"`
	LetterheadID         *string    `gorm:"column:letterhead_id" json:"letterheadId"`
	StampID              *string    `gorm:"column:stamp_id" json:"stampId"`
	SignatureID          *string    `gorm:"column:signature_id" json:"signatureId"`
	IncludeProductImages bool       `gorm:"column:include_product_images" json:"includeProductImages"`
	UpdatedBy            *string    `gorm:"column:updated_by" json:"updatedBy"`
	UpdatedAt            *time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

// TableName 固定表名。
func (DocumentDefaultProfile) TableName() string { return "document_default_profiles" }

// CompanyProfile 映射 company_profiles 表（主键 team_id），用于默认抬头回落到公司档案。
//
// 只做读模型。Node loadCompanyProfiles 对字符串列做 `|| ""` 兜底，updated_at 无值取当前时间。
type CompanyProfile struct {
	TeamID         string     `gorm:"column:team_id;primaryKey" json:"teamId"`
	CompanyName    *string    `gorm:"column:company_name" json:"companyName"`
	Website        *string    `gorm:"column:website" json:"website"`
	ProductSummary *string    `gorm:"column:product_summary" json:"productSummary"`
	Address        *string    `gorm:"column:address" json:"address"`
	Phone          *string    `gorm:"column:phone" json:"phone"`
	Email          *string    `gorm:"column:email" json:"email"`
	UpdatedBy      *string    `gorm:"column:updated_by" json:"updatedBy"`
	UpdatedAt      *time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

// TableName 固定表名。
func (CompanyProfile) TableName() string { return "company_profiles" }
