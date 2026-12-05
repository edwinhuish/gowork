package model

import "time"

// Product 映射 products 表（迁移自 GoodJob），只做读模型。
//
// 数值列 DECIMAL/INT 在 loadProducts 里经 Number() 转成 number；「未填」与「填 0」要能区分，
// 所以重量/外箱尺寸/装箱数用指针。price 恒给数字（NULL→0），不用指针。
// tags 是 JSON 列，原样读成字符串再解析。
type Product struct {
	ID       string  `gorm:"column:id;primaryKey" json:"id"`
	NameZh   string  `gorm:"column:name_zh" json:"nameZh"`
	NameEn   string  `gorm:"column:name_en" json:"nameEn"`
	Model    string  `gorm:"column:model" json:"model"`
	Category string  `gorm:"column:category" json:"category"`
	Unit     string  `gorm:"column:unit" json:"unit"`
	Price    float64 `gorm:"column:price" json:"price"`
	Currency string  `gorm:"column:currency" json:"currency"`
	HsCode   string  `gorm:"column:hs_code" json:"hsCode"`

	DescriptionZh string  `gorm:"column:description_zh" json:"descriptionZh"`
	DescriptionEn string  `gorm:"column:description_en" json:"descriptionEn"`
	TagsJSON      *string `gorm:"column:tags" json:"tags"`
	ImageURL      string  `gorm:"column:image_url" json:"imageUrl"`
	SKU           string  `gorm:"column:sku" json:"sku"`
	Material      string  `gorm:"column:material" json:"material"`
	Color         string  `gorm:"column:color" json:"color"`
	SizeSpec      string  `gorm:"column:size_spec" json:"sizeSpec"`

	NetWeight      *float64 `gorm:"column:net_weight" json:"netWeight"`
	PackWeight     *float64 `gorm:"column:pack_weight" json:"packWeight"`
	PackLength     *float64 `gorm:"column:pack_length" json:"packLength"`
	PackWidth      *float64 `gorm:"column:pack_width" json:"packWidth"`
	PackHeight     *float64 `gorm:"column:pack_height" json:"packHeight"`
	UnitsPerCarton *int     `gorm:"column:units_per_carton" json:"unitsPerCarton"`
	HasBattery     int      `gorm:"column:has_battery" json:"hasBattery"`

	OwnerID   string     `gorm:"column:owner_id" json:"ownerId"`
	TeamID    string     `gorm:"column:team_id" json:"teamId"`
	UpdatedAt *time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

// TableName 固定表名。
func (Product) TableName() string { return "products" }
