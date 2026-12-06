package dto

// MemoResponse 是备忘列表里的一行，形状对齐 GoodJob 的 Memo（前端 models.ts 的 Memo）。
//
// 对齐 Node loadMemos 的序列化约定：
//   - content / category / tags / customerId / dealId 恒为字符串（库中 NULL 用 "" 兜底）；
//   - pinned / archived 恒为布尔（tinyint NULL → false）；
//   - deletedAt / updatedAt 恒有该键；deletedAt 无值是 **空串**（Node 口径），不是 null、也不是省略。
type MemoResponse struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Content  string `json:"content"`
	Category string `json:"category"`
	Tags     string `json:"tags"`

	CustomerID string `json:"customerId"`
	DealID     string `json:"dealId"`

	Pinned   bool `json:"pinned"`
	Archived bool `json:"archived"`

	OwnerID   string `json:"ownerId"`
	TeamID    string `json:"teamId"`
	DeletedAt string `json:"deletedAt"`
	UpdatedAt string `json:"updatedAt"`
}

// MemoListResponse 是 GET /api/memos 的响应体：{memos: [...]}。
type MemoListResponse struct {
	Memos []MemoResponse `json:"memos"`
}

// ---- 写端点入参与响应（契约 6i.1，Node routes/workspace.ts:1089-1233）----

// MemoCreateRequest 是 POST /api/memos 的入参（Node workspace.ts:1086-1094）：
// title 1+ 必填；content/category/tags 缺省 ""；category min1 缺省「客户备忘」；
// customerId/dealId trim 后引用校验在 service 层；pinned 缺省 false。
type MemoCreateRequest struct {
	Title      string  `json:"title" binding:"required,min=1"`
	Content    *string `json:"content,omitempty"`
	Category   *string `json:"category,omitempty" binding:"omitempty,min=1"`
	Tags       *string `json:"tags,omitempty"`
	CustomerID *string `json:"customerId,omitempty"`
	DealID     *string `json:"dealId,omitempty"`
	Pinned     *bool   `json:"pinned,omitempty"`
}

// MemoUpdateRequest 是 PATCH /api/memos/{id} 的入参（Node L1130-1139）：全可选；
// archived 也在这里（归档/恢复走普通 PATCH）；引用字段传了才校验。
type MemoUpdateRequest struct {
	Title      *string `json:"title,omitempty" binding:"omitempty,min=1"`
	Content    *string `json:"content,omitempty"`
	Category   *string `json:"category,omitempty" binding:"omitempty,min=1"`
	Tags       *string `json:"tags,omitempty"`
	CustomerID *string `json:"customerId,omitempty"`
	DealID     *string `json:"dealId,omitempty"`
	Pinned     *bool   `json:"pinned,omitempty"`
	Archived   *bool   `json:"archived,omitempty"`
}

// MemoCreateResponse 是 POST /api/memos 的响应体。
type MemoCreateResponse struct {
	Memo MemoResponse `json:"memo"`
}

// MemoUpdateResponse 是 PATCH /api/memos/{id} 的响应体。
type MemoUpdateResponse struct {
	Memo MemoResponse `json:"memo"`
}

// MemoDeleteResponse 是 DELETE /api/memos/{id} 的响应体。
type MemoDeleteResponse struct {
	OK bool   `json:"ok"`
	ID string `json:"id"`
}
