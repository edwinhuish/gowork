package server_test

import (
	"net/http"
	"testing"
	"time"

	"example.com/app/internal/model"
)

// TestOcrJobCurrentEndpoint 走真实 HTTP 链路验证 OCR 当前任务只读端点：
// 无记录 job=null 且不写库、9 个固定字段键、可空列兜底、owner 回退 created_by、未登录 401。
func TestOcrJobCurrentEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	// 无记录：job 为 null。
	status, _, doc := call(t, srv, http.MethodGet, "/api/tools/ocr/jobs/current", "", token)
	if status != http.StatusOK {
		t.Fatalf("无记录状态码 = %d，响应 %v", status, doc)
	}
	if doc["job"] != nil {
		t.Fatalf("无记录 job 应为 null，实际 %v", doc["job"])
	}
	// 不写库：表里应当仍然是 0 行。
	var count int64
	app.DB.Model(&model.OcrJob{}).Count(&count)
	if count != 0 {
		t.Fatalf("GET 不应写库，实际落库 %d 行", count)
	}

	created := time.Date(2026, 6, 1, 9, 30, 0, 0, time.UTC)
	job := model.OcrJob{
		ID:         "ocr_" + userID,
		Status:     strPtr("done"),
		Confidence: floatPtr(0.87),
		FieldsJSON: strPtr(`{"company":"Acme","contact":"Tom","email":"tom@acme.com","extra":"ignored"}`),
		BatchID:    "batch-1",
		// SourceFileName / ErrorMessage 留空验证 ""
		CreatedAt: timePtr(created),
		// OwnerID 留空，验证回退 created_by。
		CreatedBy: strPtr(userID),
		TeamID:    "team-ocr",
	}
	if err := app.DB.Create(&job).Error; err != nil {
		t.Fatalf("写入 OCR 任务: %v", err)
	}

	status, _, doc = call(t, srv, http.MethodGet, "/api/tools/ocr/jobs/current", "", token)
	if status != http.StatusOK {
		t.Fatalf("状态码 = %d，响应 %v", status, doc)
	}
	got, _ := doc["job"].(map[string]any)
	if got == nil {
		t.Fatalf("应返回 job，实际 %v", doc["job"])
	}
	if got["id"] != job.ID {
		t.Errorf("id = %v", got["id"])
	}
	if got["status"] != "done" {
		t.Errorf("status = %v", got["status"])
	}
	if got["confidence"] != 0.87 {
		t.Errorf("confidence = %v", got["confidence"])
	}
	if got["ownerId"] != userID {
		t.Errorf("ownerId 应回退 created_by=%s，实际 %v", userID, got["ownerId"])
	}
	if got["teamId"] != "team-ocr" {
		t.Errorf("teamId = %v", got["teamId"])
	}
	if got["sourceFileName"] != "" || got["errorMessage"] != "" || got["imageUrl"] != "" {
		t.Errorf("空字符串兜底失败: %v/%v/%v", got["sourceFileName"], got["errorMessage"], got["imageUrl"])
	}
	if got["hasImage"] != false {
		t.Errorf("hasImage 应恒为 false，实际 %v", got["hasImage"])
	}
	if got["createdAt"] != "2026-06-01T09:30:00.000Z" {
		t.Errorf("createdAt = %v", got["createdAt"])
	}

	// fields 恒为 9 个固定键，缺键落 ""。
	fields, ok := got["fields"].(map[string]any)
	if !ok {
		t.Fatalf("fields 应为对象，实际 %T", got["fields"])
	}
	if len(fields) != 9 {
		t.Errorf("fields 应有 9 个键，实际 %d：%v", len(fields), fields)
	}
	for _, key := range []string{"company", "contact", "title", "email", "whatsapp", "wechat", "phone", "country", "city"} {
		if _, ok := fields[key]; !ok {
			t.Errorf("fields 缺键 %s", key)
		}
	}
	if fields["company"] != "Acme" || fields["contact"] != "Tom" || fields["email"] != "tom@acme.com" {
		t.Errorf("fields 解析不符: %v", fields)
	}
	if fields["title"] != "" || fields["country"] != "" {
		t.Errorf("缺键应兜底为空串: %v", fields)
	}
	if _, exists := fields["extra"]; exists {
		t.Errorf("fields 不应透出未知键 extra")
	}

	// status/confidence 为空时兜底 waiting/0。
	emptyJob := model.OcrJob{ID: "ocr1", OwnerID: "someone-else", FieldsJSON: strPtr("not-json")}
	if err := app.DB.Create(&emptyJob).Error; err != nil {
		t.Fatalf("写入旧版 OCR 任务: %v", err)
	}

	// 未登录 401。
	status, _, _ = call(t, srv, http.MethodGet, "/api/tools/ocr/jobs/current", "", "")
	if status != http.StatusUnauthorized {
		t.Errorf("未登录状态码 = %d，期望 401", status)
	}
}

// TestOcrJobFallsBackToLegacyID 覆盖 ocr_<userId> 缺失时回退 ocr1 的顺序，以及非法 JSON 兜底。
func TestOcrJobFallsBackToLegacyID(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	// 只写旧版 id ocr1，且 fields_json 非法。
	legacy := model.OcrJob{ID: "ocr1", OwnerID: userID, FieldsJSON: strPtr("not-json")}
	if err := app.DB.Create(&legacy).Error; err != nil {
		t.Fatalf("写入旧版 OCR 任务: %v", err)
	}

	_, _, doc := call(t, srv, http.MethodGet, "/api/tools/ocr/jobs/current", "", token)
	got, _ := doc["job"].(map[string]any)
	if got == nil || got["id"] != "ocr1" {
		t.Fatalf("应回退到 ocr1，实际 %v", doc["job"])
	}
	if got["status"] != "waiting" {
		t.Errorf("空 status 应兜底 waiting，实际 %v", got["status"])
	}
	if got["confidence"] != float64(0) {
		t.Errorf("空 confidence 应兜底 0，实际 %v", got["confidence"])
	}
	fields, _ := got["fields"].(map[string]any)
	if len(fields) != 9 {
		t.Fatalf("非法 JSON 也应返回 9 个空键，实际 %v", fields)
	}
}

func floatPtr(f float64) *float64 { return &f }
