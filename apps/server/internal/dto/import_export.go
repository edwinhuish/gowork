package dto

// ImportExportJobResponse 对应前端 models.ts 的 ImportExportJob。
//
// 库列 → JSON：rows_count→rows、operator_id 只用于可见性不返回。
type ImportExportJobResponse struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	Rows      int    `json:"rows"`
	Status    string `json:"status"`
	CreatedAt string `json:"createdAt"`
}

// JobsResponse 是 GET /api/import-export/jobs 的响应体：{jobs:[...]}。
type JobsResponse struct {
	Jobs []ImportExportJobResponse `json:"jobs"`
}
