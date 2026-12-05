package dto

// OcrJobFields 是名片识别字段：9 个固定键**恒存在**，缺值一律 ""。
//
// 用结构体而不是 map，保证键不会被省略；前端按固定键名读取。
type OcrJobFields struct {
	Company  string `json:"company"`
	Contact  string `json:"contact"`
	Title    string `json:"title"`
	Email    string `json:"email"`
	Whatsapp string `json:"whatsapp"`
	Wechat   string `json:"wechat"`
	Phone    string `json:"phone"`
	Country  string `json:"country"`
	City     string `json:"city"`
}

// OcrJobResponse 是 GET /api/tools/ocr/jobs/current 的任务形状。
type OcrJobResponse struct {
	ID             string       `json:"id"`
	Status         string       `json:"status"`
	Confidence     float64      `json:"confidence"`
	Fields         OcrJobFields `json:"fields"`
	BatchID        string       `json:"batchId"`
	SourceFileName string       `json:"sourceFileName"`
	ErrorMessage   string       `json:"errorMessage"`
	CreatedAt      string       `json:"createdAt"`
	OwnerID        string       `json:"ownerId"`
	TeamID         string       `json:"teamId"`
	HasImage       bool         `json:"hasImage"`
	ImageURL       string       `json:"imageUrl"`
}

// OcrJobEnvelope 是 GET /api/tools/ocr/jobs/current 的响应体：无记录时 job 为 null。
type OcrJobEnvelope struct {
	Job *OcrJobResponse `json:"job"`
}
