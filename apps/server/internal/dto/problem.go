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

	OwnerID    string  `json:"ownerId"`
	TeamID     string  `json:"teamId"`
	CreatedAt  *string `json:"createdAt"`
	ResolvedAt string  `json:"resolvedAt"`
}

// ProblemListResponse 是 GET /api/problems 的响应体：{problems: [...]}。
type ProblemListResponse struct {
	Problems []ProblemResponse `json:"problems"`
}

// ---- 写端点入参与响应（契约 6g.1，Node routes/workspace.ts:997-1076）----

// problemSeverityEnum / problemStatusEnum 是 severity / status 的合法值集合
// （Node z.enum(["high","medium","low"]) / z.enum(["open","solving","resolved"])）。
var problemSeverityEnum = map[string]bool{"high": true, "medium": true, "low": true}
var problemStatusEnum = map[string]bool{"open": true, "solving": true, "resolved": true}

// ValidateProblemSeverity 校验问题严重度。
func ValidateProblemSeverity(s string) bool { return problemSeverityEnum[s] }

// ValidateProblemStatus 校验问题状态。
func ValidateProblemStatus(s string) bool { return problemStatusEnum[s] }

// ProblemCreateRequest 是 POST /api/problems 的入参：title 必填；category 缺省「其它」；
// severity 缺省 medium；status 缺省 open；其余缺省 ""（Node z.string().default）。
type ProblemCreateRequest struct {
	Title           string  `json:"title" binding:"required,min=1"`
	Category        *string `json:"category,omitempty" binding:"omitempty,min=1"`
	Severity        *string `json:"severity,omitempty"`
	Status          *string `json:"status,omitempty"`
	RelatedCustomer *string `json:"relatedCustomer,omitempty"`
	RootCause       *string `json:"rootCause,omitempty"`
	Solution        *string `json:"solution,omitempty"`
	NextAction      *string `json:"nextAction,omitempty"`
	DueAt           *string `json:"dueAt,omitempty"`
}

// ProblemUpdateRequest 是 PATCH /api/problems/{id} 的入参：全可选，但至少改一个字段
// （Node refine「至少需要修改一个字段」→ 400）。
type ProblemUpdateRequest struct {
	Title           *string `json:"title,omitempty" binding:"omitempty,min=1"`
	Category        *string `json:"category,omitempty" binding:"omitempty,min=1"`
	Severity        *string `json:"severity,omitempty"`
	Status          *string `json:"status,omitempty"`
	RelatedCustomer *string `json:"relatedCustomer,omitempty"`
	RootCause       *string `json:"rootCause,omitempty"`
	Solution        *string `json:"solution,omitempty"`
	NextAction      *string `json:"nextAction,omitempty"`
	DueAt           *string `json:"dueAt,omitempty"`
}

// HasChanges 报告是否至少修改了一个字段。
func (r *ProblemUpdateRequest) HasChanges() bool {
	return r.Title != nil || r.Category != nil || r.Severity != nil || r.Status != nil ||
		r.RelatedCustomer != nil || r.RootCause != nil || r.Solution != nil ||
		r.NextAction != nil || r.DueAt != nil
}

// ProblemStatusRequest 是 PATCH /api/problems/{id}/status 的入参：status 必填。
type ProblemStatusRequest struct {
	Status string `json:"status" binding:"required,min=1"`
}

// ProblemCreateResponse 是 POST /api/problems 的响应体。
type ProblemCreateResponse struct {
	Problem ProblemResponse `json:"problem"`
}

// ProblemUpdateResponse 是 PATCH 系端点的响应体。
type ProblemUpdateResponse struct {
	Problem ProblemResponse `json:"problem"`
}

// ProblemDeleteResponse 是 DELETE /api/problems/{id} 的响应体。
type ProblemDeleteResponse struct {
	OK bool   `json:"ok"`
	ID string `json:"id"`
}
