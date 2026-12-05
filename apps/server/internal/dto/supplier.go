package dto

// 本文件是供应商端点（契约 5c 节）的对外形状。
//
// 字段名对齐前端 apps/web/src/modules/models.ts 的 Supplier 接口与 Node 的
// Supplier（supplier-repository.ts:25-57）。时间字段为 UTC 毫秒 ISO 串。

// SupplierResponse 是供应商的对外形状。
type SupplierResponse struct {
	ID              string `json:"id"`
	OwnerID         string `json:"ownerId"`
	TeamID          string `json:"teamId"`
	Code            string `json:"code"`
	Company         string `json:"company"`
	CompanyFullName string `json:"companyFullName"`
	Country         string `json:"country"`
	Category        string `json:"category"`
	Contact         string `json:"contact"`
	Phone           string `json:"phone"`
	Email           string `json:"email"`
	Wechat          string `json:"wechat"`
	Website         string `json:"website"`
	Address         string `json:"address"`
	PaymentTerm     string `json:"paymentTerm"`
	LeadTimeDays    int    `json:"leadTimeDays"`
	Grade           string `json:"grade"`
	Status          string `json:"status"`
	Source          string `json:"source"`
	Remark          string `json:"remark"`
	CreatedAt       string `json:"createdAt"`
	UpdatedAt       string `json:"updatedAt"`
}

// SupplierListResponse 是 GET /api/suppliers 的响应体。
type SupplierListResponse struct {
	Suppliers []SupplierResponse `json:"suppliers"`
}

// SupplierCreateRequest 是 POST /api/suppliers 的入参。
//
// 校验规则照搬 Node 的 zod schema（routes/customers.ts:440-458）：
// company 必填、code 的字符集单独写自定义标签；清洗（大写、剔非法字符、grade/status
// 归一）与缺省值由 service 补，与客户域「binding 管长度、service 管语义」的分工一致。
type SupplierCreateRequest struct {
	Code            string `json:"code" binding:"omitempty,supplier_code,max=40"`
	Company         string `json:"company" binding:"required,min=1,max=200"`
	CompanyFullName string `json:"companyFullName" binding:"omitempty,max=200"`
	Country         string `json:"country" binding:"omitempty,max=80"`
	Category        string `json:"category" binding:"omitempty,max=300"`
	Contact         string `json:"contact" binding:"omitempty,max=120"`
	Phone           string `json:"phone" binding:"omitempty,max=80"`
	Email           string `json:"email" binding:"omitempty,max=160"`
	Wechat          string `json:"wechat" binding:"omitempty,max=80"`
	Website         string `json:"website" binding:"omitempty,max=255"`
	Address         string `json:"address" binding:"omitempty,max=500"`
	PaymentTerm     string `json:"paymentTerm" binding:"omitempty,max=200"`
	LeadTimeDays    *int   `json:"leadTimeDays" binding:"omitempty,min=0,max=3650"`
	Grade           string `json:"grade" binding:"omitempty,max=1"`
	Status          string `json:"status" binding:"omitempty,max=20"`
	Source          string `json:"source" binding:"omitempty,max=120"`
	Remark          string `json:"remark" binding:"omitempty,max=2000"`
}

// SupplierUpdateRequest 是 PATCH /api/suppliers/{id} 的入参：全部字段可选。
//
// 用指针区分「没传」与「传了零值」：未提交的字段保留原值（Node 的 .partial() 语义）。
type SupplierUpdateRequest struct {
	Code            *string `json:"code" binding:"omitempty,supplier_code,max=40"`
	Company         *string `json:"company" binding:"omitempty,min=1,max=200"`
	CompanyFullName *string `json:"companyFullName" binding:"omitempty,max=200"`
	Country         *string `json:"country" binding:"omitempty,max=80"`
	Category        *string `json:"category" binding:"omitempty,max=300"`
	Contact         *string `json:"contact" binding:"omitempty,max=120"`
	Phone           *string `json:"phone" binding:"omitempty,max=80"`
	Email           *string `json:"email" binding:"omitempty,max=160"`
	Wechat          *string `json:"wechat" binding:"omitempty,max=80"`
	Website         *string `json:"website" binding:"omitempty,max=255"`
	Address         *string `json:"address" binding:"omitempty,max=500"`
	PaymentTerm     *string `json:"paymentTerm" binding:"omitempty,max=200"`
	LeadTimeDays    *int    `json:"leadTimeDays" binding:"omitempty,min=0,max=3650"`
	Grade           *string `json:"grade" binding:"omitempty,max=1"`
	Status          *string `json:"status" binding:"omitempty,max=20"`
	Source          *string `json:"source" binding:"omitempty,max=120"`
	Remark          *string `json:"remark" binding:"omitempty,max=2000"`
}

// SupplierBulkDeleteRequest 是 POST /api/suppliers/bulk-delete 的入参。
type SupplierBulkDeleteRequest struct {
	IDs []string `json:"ids" binding:"required,min=1,max=200"`
}

// SupplierCreateResponse / SupplierUpdateResponse 是创建与更新的响应体。
// Node 两条端点都回 {supplier}，形状一致就共用结构体，只是 operationID 不同。
type (
	SupplierCreateResponse struct {
		Supplier SupplierResponse `json:"supplier"`
	}
	SupplierUpdateResponse = SupplierCreateResponse
)

// SupplierBulkDeleteResponse 是批量删除的响应体。
// 注意与客户域不同：deleted 是被删的 id 数组（前端 suppliers.ts 只消费它做本地清理）。
type SupplierBulkDeleteResponse struct {
	Deleted   []string           `json:"deleted"`
	Suppliers []SupplierResponse `json:"suppliers"`
}
