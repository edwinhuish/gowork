package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
)

// ImportExportJobRepository 是导入导出任务的数据访问接口。
type ImportExportJobRepository interface {
	// List 取全部任务，按 created_at DESC、id DESC 稳定排序。
	//
	// created_at 是 varchar（Node 写入的是「刚刚」这类展示文案），按字符串倒序
	// 对「刚刚 / 5 分钟前」这类值仍是新在前，与列表页预期一致。
	List(ctx context.Context) ([]model.ImportExportJob, error)

	// Create 写入一条导出任务记录（报关资料导出，Node 的
	// store.importExportJobs.unshift(job) 对应物）。ID 与展示字段由调用方生成。
	Create(ctx context.Context, job *model.ImportExportJob) error
}

type importExportJobRepository struct {
	db *gorm.DB
}

// NewImportExportJobRepository 构造导入导出任务仓储。
func NewImportExportJobRepository(db *gorm.DB) ImportExportJobRepository {
	return &importExportJobRepository{db: db}
}

func (r *importExportJobRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

func (r *importExportJobRepository) List(ctx context.Context) ([]model.ImportExportJob, error) {
	var list []model.ImportExportJob
	if err := r.conn(ctx).Order("created_at DESC, id DESC").Find(&list).Error; err != nil {
		return nil, fmt.Errorf("查询导入导出任务: %w", err)
	}
	return list, nil
}

func (r *importExportJobRepository) Create(ctx context.Context, job *model.ImportExportJob) error {
	if err := r.conn(ctx).Create(job).Error; err != nil {
		return fmt.Errorf("写入导入导出任务: %w", err)
	}
	return nil
}
