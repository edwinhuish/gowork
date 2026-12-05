package model

import "time"

// DocumentLetterhead 映射 document_letterheads 表。
//
// 只做读模型：表由 Node 侧维护。可空列用指针，`|| ""` 兜底与 JSON 解析在 service 层。
// 库列名到线上字段的改名：asset_name → name、seller_contact → contact、tax_no → taxNo。
type DocumentLetterhead struct {
	ID          string  `gorm:"column:id;primaryKey" json:"id"`
	TeamID      string  `gorm:"column:team_id" json:"teamId"`
	AssetName   string  `gorm:"column:asset_name" json:"name"`
	CompanyName string  `gorm:"column:company_name" json:"companyName"`
	Address     *string `gorm:"column:address" json:"address"`
	Phone       *string `gorm:"column:phone" json:"phone"`
	Email       *string `gorm:"column:email" json:"email"`
	Website     *string `gorm:"column:website" json:"website"`
	BankInfo    *string `gorm:"column:bank_info" json:"bankInfo"`
	Contact     *string `gorm:"column:seller_contact" json:"contact"`
	TaxNo       *string `gorm:"column:tax_no" json:"taxNo"`
	LogoURL     *string `gorm:"column:logo_url" json:"logoUrl"`

	LogoPlacementJSON      *string `gorm:"column:logo_placement_json" json:"logoPlacementJson"`
	LogoPlacementsJSON     *string `gorm:"column:logo_placements_json" json:"logoPlacementsJson"`
	MatchCountriesJSON     *string `gorm:"column:match_countries_json" json:"matchCountriesJson"`
	MatchCurrenciesJSON    *string `gorm:"column:match_currencies_json" json:"matchCurrenciesJson"`
	MatchDocumentTypesJSON *string `gorm:"column:match_document_types_json" json:"matchDocumentTypesJson"`
	MatchPriority          int     `gorm:"column:match_priority" json:"matchPriority"`

	StampID     *string `gorm:"column:stamp_id" json:"stampId"`
	SignatureID *string `gorm:"column:signature_id" json:"signatureId"`

	IsDefault bool       `gorm:"column:is_default" json:"isDefault"`
	Enabled   bool       `gorm:"column:enabled" json:"enabled"`
	UpdatedBy *string    `gorm:"column:updated_by" json:"updatedBy"`
	UpdatedAt *time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

// TableName 固定表名。
func (DocumentLetterhead) TableName() string { return "document_letterheads" }

// DocumentStamp 映射 document_stamps 表。
//
// 改名：asset_name → name、placement_json → placement。
type DocumentStamp struct {
	ID            string     `gorm:"column:id;primaryKey" json:"id"`
	TeamID        string     `gorm:"column:team_id" json:"teamId"`
	AssetName     string     `gorm:"column:asset_name" json:"name"`
	ImageURL      string     `gorm:"column:image_url" json:"imageUrl"`
	PlacementJSON *string    `gorm:"column:placement_json" json:"placementJson"`
	IsDefault     bool       `gorm:"column:is_default" json:"isDefault"`
	Enabled       bool       `gorm:"column:enabled" json:"enabled"`
	UpdatedBy     *string    `gorm:"column:updated_by" json:"updatedBy"`
	UpdatedAt     *time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

// TableName 固定表名。
func (DocumentStamp) TableName() string { return "document_stamps" }

// DocumentSignature 映射 document_signatures 表。
//
// 改名：asset_name → name。
type DocumentSignature struct {
	ID          string     `gorm:"column:id;primaryKey" json:"id"`
	TeamID      string     `gorm:"column:team_id" json:"teamId"`
	AssetName   string     `gorm:"column:asset_name" json:"name"`
	SignerName  *string    `gorm:"column:signer_name" json:"signerName"`
	SignerTitle *string    `gorm:"column:signer_title" json:"signerTitle"`
	ImageURL    string     `gorm:"column:image_url" json:"imageUrl"`
	IsDefault   bool       `gorm:"column:is_default" json:"isDefault"`
	Enabled     bool       `gorm:"column:enabled" json:"enabled"`
	UpdatedBy   *string    `gorm:"column:updated_by" json:"updatedBy"`
	UpdatedAt   *time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

// TableName 固定表名。
func (DocumentSignature) TableName() string { return "document_signatures" }
