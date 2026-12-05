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

	DeletedAt string `json:"deletedAt"`
	UpdatedAt string `json:"updatedAt"`
}

// MemoListResponse 是 GET /api/memos 的响应体：{memos: [...]}。
type MemoListResponse struct {
	Memos []MemoResponse `json:"memos"`
}
