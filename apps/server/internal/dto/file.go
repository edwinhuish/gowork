package dto

import "time"

// ---- 文件中心（TODO D3）线格式，对齐 Node fileClientView / uploadSessionView ----

// FileView 对应 Node 的 fileClientView。
type FileView struct {
	ID           string    `json:"id"`
	OriginalName string    `json:"originalName"`
	Size         int64     `json:"size"`
	Mime         string    `json:"mime"`
	SHA256       string    `json:"sha256"`
	CreatedAt    time.Time `json:"createdAt"`
	// Url 仅在下载场景由端点动态补（Node 同名做法：列表/元数据不落 url）。
	Url string `json:"url,omitempty"`
}

// UploadSessionView 对应 Node 的 uploadSessionView。
type UploadSessionView struct {
	ID           string    `json:"id"`
	ClientToken  string    `json:"clientToken"`
	OriginalName string    `json:"originalName"`
	Size         int64     `json:"size"`
	ChunkSize    int64     `json:"chunkSize"`
	TotalChunks  int       `json:"totalChunks"`
	Received     []int     `json:"received"`
	Status       string    `json:"status"`
	ExpiresAt    time.Time `json:"expiresAt"`
	FileID       string    `json:"fileId,omitempty"`
	SHA256       string    `json:"sha256,omitempty"`
}

// CreateUploadSessionReq POST /api/files/upload-sessions 请求体。
type CreateUploadSessionReq struct {
	ClientToken  string `json:"clientToken"`
	OriginalName string `json:"originalName"`
	Size         int64  `json:"size"`
	ChunkSize    int64  `json:"chunkSize"`
	SHA256       string `json:"sha256"`
}

// ChunkReceivedRes PUT /api/files/upload-sessions/:id/chunks/:index 响应体。
type ChunkReceivedRes struct {
	Received []int `json:"received"`
	// Missing 是还缺的分片序号（升序），全部到齐时为空数组。
	Missing []int `json:"missing"`
}

// CompleteUploadReq POST /api/files/upload-sessions/:id/complete 请求体。
type CompleteUploadReq struct {
	SHA256 string `json:"sha256"`
}
