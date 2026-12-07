package model

import "encoding/json"

// CustomsDocumentExportInput 是 POST /api/customs-documents/export 的请求体报关资料。
//
// 它不是一张表：Node 的报关资料由前端组装后整包 POST 给导出端点
// （routes/trade-documents.ts:2186），字段对齐 Node 的 CustomsDocument 类型里
// 导出用得到的键。数值列用 json.Number 承接 JSON 弱类型（对齐 JS Number() 的容错）。
type CustomsDocumentExportInput struct {
	DealID     string `json:"dealId"`
	CustomerID string `json:"customerId"`

	Number             string              `json:"number"`
	IssueDate          string              `json:"issueDate"`
	Shipper            string              `json:"shipper"`
	ShipperAddress     string              `json:"shipperAddress"`
	ShipperTaxNo       string              `json:"shipperTaxNo"`
	Consignee          string              `json:"consignee"`
	ConsigneeAddress   string              `json:"consigneeAddress"`
	Manufacturer       string              `json:"manufacturer"`
	ManufacturerTaxNo  string              `json:"manufacturerTaxNo"`
	TransportMode      string              `json:"transportMode"`
	VesselName         string              `json:"vesselName"`
	ExitPort           string              `json:"exitPort"`
	ExitDate           string              `json:"exitDate"`
	TradeMode          string              `json:"tradeMode"`
	SupervisionMode    string              `json:"supervisionMode"`
	TradeCountry       string              `json:"tradeCountry"`
	DestinationCountry string              `json:"destinationCountry"`
	PackageType        string              `json:"packageType"`
	PackageCount       json.Number         `json:"packageCount"`
	GrossWeight        json.Number         `json:"grossWeight"`
	NetWeight          json.Number         `json:"netWeight"`
	TradeMethod        string              `json:"tradeMethod"`
	ContractNo         string              `json:"contractNo"`
	Currency           string              `json:"currency"`
	Incoterm           string              `json:"incoterm"`
	PaymentTerm        string              `json:"paymentTerm"`
	Items              []CustomsExportItem `json:"items"`
}

// CustomsExportItem 是请求体里的报关明细行（对齐 Node TradeDocumentItem 的导出键）。
type CustomsExportItem struct {
	Product        string      `json:"product"`
	ProductEnglish string      `json:"productEnglish"`
	Model          string      `json:"model"`
	HsCode         string      `json:"hsCode"`
	InspectionCode string      `json:"inspectionCode"`
	Brand          string      `json:"brand"`
	BrandType      string      `json:"brandType"`
	ExportBenefit  string      `json:"exportBenefit"`
	Quantity       json.Number `json:"quantity"`
	Unit           string      `json:"unit"`
	UnitPrice      json.Number `json:"unitPrice"`
	OriginCountry  string      `json:"originCountry"`
	WeightKg       json.Number `json:"weightKg"`
	PackageCount   json.Number `json:"packageCount"`
}

// CustomsDocumentExportRequest 是导出端点的请求体。
type CustomsDocumentExportRequest struct {
	CustomsDocument *CustomsDocumentExportInput `json:"customsDocument"`
}
