package model

import "time"

// TradeDocument 映射 trade_documents 表（迁移自 GoodJob，表名与列名沿用 Node 原库）。
//
// 只做读模型：表由 Node 侧维护，这里不建表。
// 与 Node loadTradeDocuments（packages/backend/src/mysql-store.ts）对齐的要点：
//   - 可空列统一用 *string / *int，是否输出 null 由 service 层按 Node 的 `||` 口径决定；
//   - doc_type 对外叫 type，doc_number 对外叫 number；
//   - *_json 列是 JSON 文本，service 层解析后输出对象/数组；
//   - updated_at 是 TIMESTAMP，service 层转 ISO；issue_date / validity_date / approved_at
//     是字符列，原样透传。
type TradeDocument struct {
	ID         string  `gorm:"column:id;primaryKey" json:"id"`
	CustomerID *string `gorm:"column:customer_id" json:"customerId"`
	DealID     *string `gorm:"column:deal_id" json:"dealId"`
	Revision   int     `gorm:"column:revision" json:"revision"`

	DerivedFromDocumentID *string `gorm:"column:derived_from_document_id" json:"derivedFromDocumentId"`
	DerivedFromType       *string `gorm:"column:derived_from_type" json:"derivedFromType"`
	ImportAnalysisID      *string `gorm:"column:import_analysis_id" json:"importAnalysisId"`
	ImportSourceFileName  *string `gorm:"column:import_source_file_name" json:"importSourceFileName"`
	ImportSourceSHA256    *string `gorm:"column:import_source_sha256" json:"importSourceSha256"`

	DocType   string `gorm:"column:doc_type" json:"type"`
	Title     string `gorm:"column:title" json:"title"`
	DocNumber string `gorm:"column:doc_number" json:"number"`

	IssueDate    *string `gorm:"column:issue_date" json:"issueDate"`
	Buyer        *string `gorm:"column:buyer" json:"buyer"`
	BuyerAddress *string `gorm:"column:buyer_address" json:"buyerAddress"`
	BuyerContact *string `gorm:"column:buyer_contact" json:"buyerContact"`

	Seller        *string `gorm:"column:seller" json:"seller"`
	BrandMarkText *string `gorm:"column:brand_mark_text" json:"brandMarkText"`
	SellerAddress *string `gorm:"column:seller_address" json:"sellerAddress"`
	SellerContact *string `gorm:"column:seller_contact" json:"sellerContact"`
	SellerPhone   *string `gorm:"column:seller_phone" json:"sellerPhone"`
	SellerEmail   *string `gorm:"column:seller_email" json:"sellerEmail"`
	SellerWebsite *string `gorm:"column:seller_website" json:"sellerWebsite"`
	SellerTaxNo   *string `gorm:"column:seller_tax_no" json:"sellerTaxNo"`

	Currency       *string `gorm:"column:currency" json:"currency"`
	Incoterm       *string `gorm:"column:incoterm" json:"incoterm"`
	PaymentTerm    *string `gorm:"column:payment_term" json:"paymentTerm"`
	ShippingMethod *string `gorm:"column:shipping_method" json:"shippingMethod"`
	PortLoading    *string `gorm:"column:port_loading" json:"portLoading"`
	PortDischarge  *string `gorm:"column:port_discharge" json:"portDischarge"`
	ValidityDate   *string `gorm:"column:validity_date" json:"validityDate"`

	BankInfo      *string `gorm:"column:bank_info" json:"bankInfo"`
	Notes         *string `gorm:"column:notes" json:"notes"`
	Language      *string `gorm:"column:language" json:"language"`
	TemplateStyle *string `gorm:"column:template_style" json:"templateStyle"`
	Status        *string `gorm:"column:status" json:"status"`

	ApprovalNote    *string `gorm:"column:approval_note" json:"approvalNote"`
	ApprovedAt      *string `gorm:"column:approved_at" json:"approvedAt"`
	ApprovedBy      *string `gorm:"column:approved_by" json:"approvedBy"`
	AuditsJSON      *string `gorm:"column:audits_json" json:"auditsJson"`
	SendRecordsJSON *string `gorm:"column:send_records_json" json:"sendRecordsJson"`

	LetterheadID *string `gorm:"column:letterhead_id" json:"letterheadId"`
	StampID      *string `gorm:"column:stamp_id" json:"stampId"`
	SignatureID  *string `gorm:"column:signature_id" json:"signatureId"`

	IncludeProductImages bool `gorm:"column:include_product_images" json:"includeProductImages"`

	LetterheadSnapshotJSON *string `gorm:"column:letterhead_snapshot_json" json:"letterheadSnapshotJson"`
	StampSnapshotJSON      *string `gorm:"column:stamp_snapshot_json" json:"stampSnapshotJson"`
	SignatureSnapshotJSON  *string `gorm:"column:signature_snapshot_json" json:"signatureSnapshotJson"`
	TemplateDataJSON       *string `gorm:"column:template_data_json" json:"templateDataJson"`

	ItemsJSON *string `gorm:"column:items_json" json:"itemsJson"`

	OrderID *string `gorm:"column:order_id" json:"orderId"`

	OwnerID string `gorm:"column:owner_id" json:"ownerId"`
	TeamID  string `gorm:"column:team_id" json:"teamId"`

	UpdatedAt *time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

// TableName 固定表名。
func (TradeDocument) TableName() string { return "trade_documents" }
