package dto

// ProblemResponse 是问题列表里的一行，对齐前端 models.ts 的 ProblemItem。
//
// Node loadProblems 可空列不做兜底（NULL → null），resolvedAt 例外：
// `row.resolved_at instanceof Date ? toISOString() : row.resolved_at || ""`，无值是空串。
// 库列改名：related_customer → relatedCustomer、root_cause → rootCause、
// next_action → nextAction、due_at → dueAt（varchar，原样透出）。
type ProblemResponse struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Category *string `json:"category"`
	Severity *string `json:"severity"`
	Status   *string `json:"status"`

	RelatedCustomer *string `json:"relatedCustomer"`
	RootCause       *string `json:"rootCause"`
	Solution        *string `json:"solution"`
	NextAction      *string `json:"nextAction"`

	DueAt string `json:"dueAt"`

	CreatedAt  *string `json:"createdAt"`
	ResolvedAt string  `json:"resolvedAt"`
}

// ProblemListResponse 是 GET /api/problems 的响应体：{problems: [...]}。
type ProblemListResponse struct {
	Problems []ProblemResponse `json:"problems"`
}
