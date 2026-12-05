package dto

// ProductResponse 是产品列表里的一行，对齐前端 models.ts 的 Product 与 Node loadProducts。
//
// 序列化口径：
//   - 字符串列大多 `|| ""`，恒为字符串；unit/currency 有默认值 "pcs"/"USD"；
//   - price 恒为数字（NULL→0）；
//   - 重量/外箱尺寸/装箱数是 `number | undefined`：未填时键缺失，故用指针 + omitempty；
//   - hasBattery 恒为 bool；tags 恒为数组；updatedAt 恒为字符串（Date→ISO，否则原值）。
type ProductResponse struct {
	ID       string  `json:"id"`
	NameZh   string  `json:"nameZh"`
	NameEn   string  `json:"nameEn"`
	Model    string  `json:"model"`
	Category string  `json:"category"`
	Unit     string  `json:"unit"`
	Price    float64 `json:"price"`
	Currency string  `json:"currency"`
	HsCode   string  `json:"hsCode"`

	DescriptionZh string   `json:"descriptionZh"`
	DescriptionEn string   `json:"descriptionEn"`
	Tags          []string `json:"tags"`
	ImageURL      string   `json:"imageUrl"`
	SKU           string   `json:"sku"`
	Material      string   `json:"material"`
	Color         string   `json:"color"`
	SizeSpec      string   `json:"sizeSpec"`

	NetWeight      *float64 `json:"netWeight,omitempty"`
	PackWeight     *float64 `json:"packWeight,omitempty"`
	PackLength     *float64 `json:"packLength,omitempty"`
	PackWidth      *float64 `json:"packWidth,omitempty"`
	PackHeight     *float64 `json:"packHeight,omitempty"`
	UnitsPerCarton *int     `json:"unitsPerCarton,omitempty"`
	HasBattery     bool     `json:"hasBattery"`

	OwnerID   string `json:"ownerId"`
	TeamID    string `json:"teamId"`
	UpdatedAt string `json:"updatedAt"`
}

// ProductListResponse 是 GET /api/tools/products 的响应体：
// products 为可见产品，categories 为团队配置 ∪ 可见产品的分类去重排序结果。
type ProductListResponse struct {
	Products   []ProductResponse `json:"products"`
	Categories []string          `json:"categories"`
}
