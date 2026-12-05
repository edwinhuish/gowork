package dto

// CaseStudyResponse 是案例列表里的一行，对齐前端 models.ts 的 CaseStudy。
//
// Node loadCaseStudies 对可空列不做 `|| ""` 兜底，NULL 原样输出，
// 因此除 title / ownerId / teamId 外统一用指针，空值序列化为 null。
// 库列名与线上字段不同：result_text → result、reusable_points → reusablePoints。
type CaseStudyResponse struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Customer *string `json:"customer"`
	Country  *string `json:"country"`
	Product  *string `json:"product"`
	Industry *string `json:"industry"`

	Result         *string `json:"result"`
	Story          *string `json:"story"`
	ReusablePoints *string `json:"reusablePoints"`
	Status         *string `json:"status"`

	OwnerID string `json:"ownerId"`
	TeamID  string `json:"teamId"`

	UpdatedAt *string `json:"updatedAt"`
}

// CaseStudyListResponse 是 GET /api/case-studies 的响应体：{caseStudies: [...]}。
type CaseStudyListResponse struct {
	CaseStudies []CaseStudyResponse `json:"caseStudies"`
}
