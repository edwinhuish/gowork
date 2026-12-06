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

// ---- 写端点入参与响应（契约 6g.2，Node routes/workspace.ts:1575-1612）----

// caseStudyStatusEnum 是案例状态的合法值集合（Node z.enum(["draft","published"])）。
var caseStudyStatusEnum = map[string]bool{"draft": true, "published": true}

// ValidateCaseStudyStatus 校验案例状态。
func ValidateCaseStudyStatus(s string) bool { return caseStudyStatusEnum[s] }

// CaseStudyCreateRequest 是 POST /api/case-studies 的入参：title 必填，其余缺省 ""；
// status ∈ draft/published 缺省 draft。
type CaseStudyCreateRequest struct {
	Title          string  `json:"title" binding:"required,min=1"`
	Customer       *string `json:"customer,omitempty"`
	Country        *string `json:"country,omitempty"`
	Product        *string `json:"product,omitempty"`
	Industry       *string `json:"industry,omitempty"`
	Result         *string `json:"result,omitempty"`
	Story          *string `json:"story,omitempty"`
	ReusablePoints *string `json:"reusablePoints,omitempty"`
	Status         *string `json:"status,omitempty"`
}

// CaseStudyCreateResponse 是 POST /api/case-studies 的响应体。
type CaseStudyCreateResponse struct {
	CaseStudy CaseStudyResponse `json:"caseStudy"`
}

// CaseStudyPublishResponse 是 PATCH /api/case-studies/{id}/publish 的响应体。
type CaseStudyPublishResponse struct {
	CaseStudy CaseStudyResponse `json:"caseStudy"`
}
