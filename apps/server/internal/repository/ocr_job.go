package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
)

// OcrJobRepository 是 OCR 任务的只读数据访问接口。
//
// 归属校验不放在 SQL 里：Node 先按 id 取行、再用 `owner_id || created_by` 判定可见性，
// 老数据的 owner_id 可能为空，直接在 WHERE 里过滤会漏掉这些行。
type OcrJobRepository interface {
	// FindByID 按 id 取一条，不存在返回 nil, nil。
	FindByID(ctx context.Context, id string) (*model.OcrJob, error)
}

type ocrJobRepository struct {
	db *gorm.DB
}

// NewOcrJobRepository 构造 OCR 任务仓储。
func NewOcrJobRepository(db *gorm.DB) OcrJobRepository {
	return &ocrJobRepository{db: db}
}

func (r *ocrJobRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

func (r *ocrJobRepository) FindByID(ctx context.Context, id string) (*model.OcrJob, error) {
	var job model.OcrJob
	err := r.conn(ctx).Where("id = ?", id).Take(&job).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("查询 OCR 任务 %s: %w", id, err)
	}
	return &job, nil
}
