package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/authz"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// OcrJobService 负责 OCR 当前任务的只读查询。
//
// 对齐 Node tools.ts 的 GET /api/tools/ocr/jobs/:id + resolveOcrJob
// （packages/backend/src/routes/tools.ts:55-77、421-429）：
//
//	按 id 找：ocr_<userId> → ocr1（旧版个人任务）→ 缺失。
//	Node 在 createIfMissing 下会新建并落库；本服务 **GET 只读**，缺失即返回 null。
type OcrJobService interface {
	// Current 返回当前账号的 OCR 任务，无记录返回 nil。
	Current(ctx context.Context, actor *ctxs.Principal) (*dto.OcrJobResponse, error)
}

type ocrJobService struct {
	jobs repository.OcrJobRepository
}

// NewOcrJobService 构造 OCR 任务服务。
func NewOcrJobService(jobs repository.OcrJobRepository) OcrJobService {
	return &ocrJobService{jobs: jobs}
}

// Current 按个人 id 与旧版 id 依次查找；平台身份或空用户返回 nil。
func (s *ocrJobService) Current(ctx context.Context, actor *ctxs.Principal) (*dto.OcrJobResponse, error) {
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return nil, err
	}

	for _, id := range []string{"ocr_" + actor.UserID, "ocr1"} {
		job, err := s.jobs.FindByID(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("读取 OCR 当前任务: %w", err)
		}
		// 个人数据：仅本人可见（owner_id 为空时回退 created_by，与 Node loadOcrJobs 一致）。
		if job != nil && ocrJobOwner(job) == actor.UserID {
			out := ocrJobToResponse(job)
			return &out, nil
		}
	}
	return nil, nil
}

// ocrJobOwner 取任务归属：owner_id 优先，空时回退 created_by。
func ocrJobOwner(j *model.OcrJob) string {
	if j.OwnerID != "" {
		return j.OwnerID
	}
	return derefString(j.CreatedBy)
}

// ocrJobToResponse 映射成对外形状，补齐 9 个固定字段键。
//
// hasImage / imageUrl 恒为空值：本服务没有名片图片存储（契约 6p 已登记差异）。
// ownerId 空时回退 created_by，对齐 Node loadOcrJobs。
func ocrJobToResponse(j *model.OcrJob) dto.OcrJobResponse {
	return dto.OcrJobResponse{
		ID:             j.ID,
		Status:         withDefaultString(j.Status, "waiting"),
		Confidence:     withDefaultFloat(j.Confidence, 0),
		Fields:         parseOcrFields(j.FieldsJSON),
		BatchID:        j.BatchID,
		SourceFileName: j.SourceFileName,
		ErrorMessage:   j.ErrorMessage,
		CreatedAt:      formatOptionalTimeOrEmpty(j.CreatedAt),
		OwnerID:        ocrJobOwner(j),
		TeamID:         j.TeamID,
		HasImage:       false,
		ImageURL:       "",
	}
}

// ocrFieldDefaults 是 9 个固定键的空值兜底。
var ocrFieldDefaults = map[string]string{
	"company": "", "contact": "", "title": "", "email": "", "whatsapp": "",
	"wechat": "", "phone": "", "country": "", "city": "",
}

// parseOcrFields 解析 fields_json 并补齐 9 个固定键：缺键、非字符串、空值都落成 ""。
//
// 空 JSON 或非法 JSON 一律返回全空结构，保证响应里 fields 恒有 9 个键。
func parseOcrFields(raw *string) dto.OcrJobFields {
	out := dto.OcrJobFields{}
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return out
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(*raw), &m); err != nil {
		return out
	}
	pick := func(key string) string {
		v, ok := m[key]
		if !ok {
			return ocrFieldDefaults[key]
		}
		if s, ok := v.(string); ok {
			return s
		}
		return ""
	}
	out.Company = pick("company")
	out.Contact = pick("contact")
	out.Title = pick("title")
	out.Email = pick("email")
	out.Whatsapp = pick("whatsapp")
	out.Wechat = pick("wechat")
	out.Phone = pick("phone")
	out.Country = pick("country")
	out.City = pick("city")
	return out
}
