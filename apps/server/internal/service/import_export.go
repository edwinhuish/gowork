package service

import (
	"context"
	"fmt"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/authz"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// ImportExportService 是导入导出任务列表的业务入口。
type ImportExportService interface {
	// Jobs 返回当前身份可见的导入导出任务。
	Jobs(ctx context.Context, actor *ctxs.Principal) ([]dto.ImportExportJobResponse, error)
}

type importExportService struct {
	jobs  repository.ImportExportJobRepository
	users repository.UserRepository
}

// NewImportExportService 构造导入导出任务服务。
func NewImportExportService(
	jobs repository.ImportExportJobRepository,
	users repository.UserRepository,
) ImportExportService {
	return &importExportService{jobs: jobs, users: users}
}

// Jobs 复刻 Node `GET /api/import-export/jobs`：先取本团队可见的操作人，再按 operator_id 过滤。
//
// 「可见操作人」用 canSeeOwner 判定——与客户等业务数据同一条规则，
// 这样主管能看到下属的任务、业务员只看到自己的，不会因为换了张表就放宽。
func (s *importExportService) Jobs(ctx context.Context, actor *ctxs.Principal) ([]dto.ImportExportJobResponse, error) {
	if actor == nil || actor.UserID == "" {
		return nil, errs.ErrUnauthorized
	}

	// 对齐 Node：用全量 users 过一遍 canSeeOwner——同团队规则已经在 canSeeOwner 里，
	// 这里不再先按 team 预筛，避免与「平台身份不可见」等规则分叉。
	users, err := s.users.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("读取导入导出任务的操作人: %w", err)
	}
	visible := make(map[string]struct{}, len(users))
	for i := range users {
		if authz.CanSeeOwner(actor, users[i].ID, users[i].TeamID) {
			visible[users[i].ID] = struct{}{}
		}
	}

	jobs, err := s.jobs.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("读取导入导出任务: %w", err)
	}

	out := make([]dto.ImportExportJobResponse, 0, len(jobs))
	for i := range jobs {
		job := jobs[i]
		operatorID := derefString(job.OperatorID)
		if _, ok := visible[operatorID]; !ok {
			continue
		}
		out = append(out, dto.ImportExportJobResponse{
			ID:        job.ID,
			Name:      job.Name,
			Type:      job.Type,
			Rows:      derefInt(job.RowsCount),
			Status:    derefString(job.Status),
			CreatedAt: derefString(job.CreatedAt),
		})
	}
	return out, nil
}
