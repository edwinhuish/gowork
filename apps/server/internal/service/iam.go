package service

import (
	"context"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/repository"
)

// IamService 是 auth/login 路径用的能力快照门面：把 user（含 role / teamId /
// authVersion）映射成三态快照（platform / iam / legacy_compatibility）。真正的
// 三分支判定与降级在 iam_snapshot.go；实现内部把「表缺失」这类错误吃掉，
// 永远返回一个快照（最多是 legacy 分支），调用方不需要再兜底 5xx。
type IamService interface {
	// Snapshot 按 user 计算能力快照。
	Snapshot(ctx context.Context, user *dto.UserResponse) repository.IamCapabilitySnapshotView
}

type iamService struct {
	loader IamSnapshotLoader
}

// NewIamService 构造快照门面。loader 为 nil 时（bootstrap 组装顺序里
// iamMgmtSvc 尚未建好）回 legacy 分支，之后由 bootstrap 用真实 loader 覆盖。
func NewIamService(loader IamSnapshotLoader) IamService {
	return &iamService{loader: loader}
}

func (s *iamService) Snapshot(ctx context.Context, user *dto.UserResponse) repository.IamCapabilitySnapshotView {
	if s.loader == nil {
		return buildLegacySnapshot(user.Role, user.TeamID, user.ID, user.AuthVersion, time.Now().UTC())
	}
	return s.loader.LoadIamCapabilitySnapshot(ctx, user)
}
