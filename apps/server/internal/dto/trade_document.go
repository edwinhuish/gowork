package dto

// ---------------------------------------------------------------------------
// 单证列表（GET /api/trade-documents）
// ---------------------------------------------------------------------------

// TradeDocumentSnapshot 是单证内嵌的抬头/印章/签名快照，Node 侧是任意 JSON 对象。
type TradeDocumentSnapshot map[string]any

// TradeDocumentResponse 对齐前端 models.ts 的 TradeDocument。
//
// 序列化口径复刻 Node loadTradeDocuments：哪些字段空值为 ""、哪些为 null、
// 哪些键在无值时缺失（omitempty），逐字段见 model/trade_document.go 与 service/trade_document.go。
// 库列改名：doc_type → type、doc_number → number；四个 JSON 文本列解析后输出对象/数组。
type TradeDocumentResponse struct {
	ID         string `json:"id"`
	CustomerID string `json:"customerId"`
	DealID     string `json:"dealId"`
	Revision   int    `json:"revision"`

	DerivedFromDocumentID *string `json:"derivedFromDocumentId,omitempty"`
	DerivedFromType       *string `json:"derivedFromType,omitempty"`
	ImportAnalysisID      *string `json:"importAnalysisId,omitempty"`
	ImportSourceFileName  *string `json:"importSourceFileName,omitempty"`
	ImportSourceSHA256    *string `json:"importSourceSha256,omitempty"`

	Type   string `json:"type"`
	Title  string `json:"title"`
	Number string `json:"number"`

	IssueDate    *string `json:"issueDate"`
	Buyer        *string `json:"buyer"`
	BuyerAddress *string `json:"buyerAddress"`
	BuyerContact *string `json:"buyerContact"`

	Seller        *string `json:"seller"`
	BrandMarkText string  `json:"brandMarkText"`
	SellerAddress *string `json:"sellerAddress"`
	SellerContact string  `json:"sellerContact"`
	SellerPhone   string  `json:"sellerPhone"`
	SellerEmail   string  `json:"sellerEmail"`
	SellerWebsite string  `json:"sellerWebsite"`
	SellerTaxNo   string  `json:"sellerTaxNo"`

	Currency       *string `json:"currency"`
	Incoterm       *string `json:"incoterm"`
	PaymentTerm    *string `json:"paymentTerm"`
	ShippingMethod *string `json:"shippingMethod"`
	PortLoading    *string `json:"portLoading"`
	PortDischarge  *string `json:"portDischarge"`
	ValidityDate   *string `json:"validityDate"`

	BankInfo      *string `json:"bankInfo"`
	Notes         *string `json:"notes"`
	Language      string  `json:"language"`
	TemplateStyle string  `json:"templateStyle"`
	Status        string  `json:"status"`

	ApprovalNote *string `json:"approvalNote,omitempty"`
	ApprovedAt   *string `json:"approvedAt"`
	ApprovedBy   *string `json:"approvedBy,omitempty"`

	Audits      []any `json:"audits"`
	SendRecords []any `json:"sendRecords"`

	LetterheadID         *string `json:"letterheadId,omitempty"`
	StampID              *string `json:"stampId,omitempty"`
	SignatureID          *string `json:"signatureId,omitempty"`
	IncludeProductImages *bool   `json:"includeProductImages,omitempty"`

	LetterheadSnapshot *TradeDocumentSnapshot `json:"letterheadSnapshot,omitempty"`
	StampSnapshot      *TradeDocumentSnapshot `json:"stampSnapshot,omitempty"`
	SignatureSnapshot  *TradeDocumentSnapshot `json:"signatureSnapshot,omitempty"`
	TemplateData       *TradeDocumentSnapshot `json:"templateData,omitempty"`

	OwnerID   *string `json:"ownerId,omitempty"`
	TeamID    *string `json:"teamId,omitempty"`
	UpdatedAt *string `json:"updatedAt"`

	Items []any `json:"items"`

	OrderID *string `json:"orderId,omitempty"`
}

// TradeDocumentsListResponse 是 GET /api/trade-documents 的响应体：{documents: [...]}。
type TradeDocumentsListResponse struct {
	Documents []TradeDocumentResponse `json:"documents"`
}

// ---------------------------------------------------------------------------
// 单证默认抬头（GET /api/document-defaults）
// ---------------------------------------------------------------------------

// DocumentDefaultProfile 对齐前端 models.ts 的 DocumentDefaultProfile。
//
// 与兼容层旧版本的差异：补齐 currency / incoterm / paymentTerm / shippingMethod / portLoading
// 五个字段（前端直接读它们）。字段全部恒存在，空值为 ""，默认值见 service/document_asset.go。
type DocumentDefaultProfile struct {
	TeamID               string `json:"teamId"`
	Seller               string `json:"seller"`
	BrandMarkText        string `json:"brandMarkText"`
	SellerAddress        string `json:"sellerAddress"`
	SellerContact        string `json:"sellerContact"`
	SellerPhone          string `json:"sellerPhone"`
	SellerEmail          string `json:"sellerEmail"`
	SellerWebsite        string `json:"sellerWebsite"`
	SellerTaxNo          string `json:"sellerTaxNo"`
	BankInfo             string `json:"bankInfo"`
	Currency             string `json:"currency"`
	Incoterm             string `json:"incoterm"`
	PaymentTerm          string `json:"paymentTerm"`
	ShippingMethod       string `json:"shippingMethod"`
	PortLoading          string `json:"portLoading"`
	ValidityDays         int    `json:"validityDays"`
	Notes                string `json:"notes"`
	Language             string `json:"language"`
	TemplateStyle        string `json:"templateStyle"`
	LetterheadID         string `json:"letterheadId"`
	StampID              string `json:"stampId"`
	SignatureID          string `json:"signatureId"`
	IncludeProductImages bool   `json:"includeProductImages"`
	UpdatedBy            string `json:"updatedBy"`
	UpdatedAt            string `json:"updatedAt"`
}

// DocumentDefaultsResponse 是 GET /api/document-defaults 的响应体：{profile, canManage}。
type DocumentDefaultsResponse struct {
	Profile   DocumentDefaultProfile `json:"profile"`
	CanManage bool                   `json:"canManage"`
}

// ---------------------------------------------------------------------------
// 单证素材（GET /api/document-assets）
// ---------------------------------------------------------------------------

// DocumentAssetPlacement 是素材的摆放参数，与前端 DocumentAssetPlacement 一致。
// 值来自 *json 列，service 层做非法值回落。
type DocumentAssetPlacement struct {
	Horizontal string  `json:"horizontal"`
	Vertical   string  `json:"vertical"`
	OffsetX    float64 `json:"offsetX"`
	OffsetY    float64 `json:"offsetY"`
	Scale      float64 `json:"scale"`
}

// DocumentLetterheadResponse 对齐前端 models.ts 的 DocumentLetterhead。
type DocumentLetterheadResponse struct {
	ID          string `json:"id"`
	TeamID      string `json:"teamId"`
	Name        string `json:"name"`
	CompanyName string `json:"companyName"`
	Address     string `json:"address"`
	Phone       string `json:"phone"`
	Email       string `json:"email"`
	Website     string `json:"website"`
	BankInfo    string `json:"bankInfo"`
	Contact     string `json:"contact"`
	TaxNo       string `json:"taxNo"`
	LogoURL     string `json:"logoUrl"`

	LogoPlacement      *DocumentAssetPlacement           `json:"logoPlacement,omitempty"`
	LogoPlacements     map[string]DocumentAssetPlacement `json:"logoPlacements,omitempty"`
	MatchCountries     []string                          `json:"matchCountries"`
	MatchCurrencies    []string                          `json:"matchCurrencies"`
	MatchDocumentTypes []string                          `json:"matchDocumentTypes"`
	MatchPriority      int                               `json:"matchPriority"`

	StampID     string `json:"stampId"`
	SignatureID string `json:"signatureId"`

	IsDefault bool   `json:"isDefault"`
	Enabled   bool   `json:"enabled"`
	UpdatedBy string `json:"updatedBy"`
	UpdatedAt string `json:"updatedAt"`
}

// DocumentStampResponse 对齐前端 models.ts 的 DocumentStamp。
type DocumentStampResponse struct {
	ID        string                  `json:"id"`
	TeamID    string                  `json:"teamId"`
	Name      string                  `json:"name"`
	ImageURL  string                  `json:"imageUrl"`
	Placement *DocumentAssetPlacement `json:"placement,omitempty"`

	IsDefault bool   `json:"isDefault"`
	Enabled   bool   `json:"enabled"`
	UpdatedBy string `json:"updatedBy"`
	UpdatedAt string `json:"updatedAt"`
}

// DocumentSignatureResponse 对齐前端 models.ts 的 DocumentSignature。
type DocumentSignatureResponse struct {
	ID          string `json:"id"`
	TeamID      string `json:"teamId"`
	Name        string `json:"name"`
	SignerName  string `json:"signerName"`
	SignerTitle string `json:"signerTitle"`
	ImageURL    string `json:"imageUrl"`

	IsDefault bool   `json:"isDefault"`
	Enabled   bool   `json:"enabled"`
	UpdatedBy string `json:"updatedBy"`
	UpdatedAt string `json:"updatedAt"`
}

// DocumentAssetsResponse 是 GET /api/document-assets 的响应体：四个平铺键。
type DocumentAssetsResponse struct {
	Letterheads []DocumentLetterheadResponse `json:"letterheads"`
	Stamps      []DocumentStampResponse      `json:"stamps"`
	Signatures  []DocumentSignatureResponse  `json:"signatures"`
	CanManage   bool                         `json:"canManage"`
}
