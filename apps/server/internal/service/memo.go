package service

import (
	"context"
	"fmt"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/authz"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// MemoService 负责备忘列表：取团队全集 → 只看本人（canSeePersonalData）→ 按 trash 二选一 → 映射 dto。
//
// 对齐 GoodJob GET /api/memos（packages/backend/src/routes/workspace.ts:1527-1536）：
//
//	const trash = req.query.trash === "true";
//	const scoped = memos.filter(
//	  (memo) => canSeePersonalData(req.user!, memo.ownerId) &&
//	            (trash ? Boolean(memo.deletedAt) : !memo.deletedAt),
//	);
//	res.json({ memos: scoped });
//
// 注意：与待办一样是**个人数据**（canSeePersonalData = user.id === ownerId），不看角色/团队。
// 排序由仓储给出（pinned DESC, archived ASC, updated_at DESC）。
type MemoService interface {
	// List 返回当前身份本人的备忘；trash=true 取回收站。
	List(ctx context.Context, actor *ctxs.Principal, trash bool) ([]dto.MemoResponse, error)

	// Create 新建备忘（契约 6i.1）。
	Create(ctx context.Context, actor *ctxs.Principal, req dto.MemoCreateRequest) (*dto.MemoCreateResponse, error)

	// Update 编辑备忘（契约 6i.1）。
	Update(ctx context.Context, actor *ctxs.Principal, id string, req dto.MemoUpdateRequest) (*dto.MemoUpdateResponse, error)

	// Delete 软删除（进回收站，契约 6i.1）。
	Delete(ctx context.Context, actor *ctxs.Principal, id string) (*dto.MemoDeleteResponse, error)

	// Restore 从回收站恢复（契约 6i.1）。
	Restore(ctx context.Context, actor *ctxs.Principal, id string) (*dto.MemoUpdateResponse, error)

	// DeletePermanent 物理删除（契约 6i.1）。
	DeletePermanent(ctx context.Context, actor *ctxs.Principal, id string) (*dto.MemoDeleteResponse, error)
}

type memoService struct {
	memos     repository.MemoRepository
	txs       repository.TxManager
	customers repository.CustomerRepository
	deals     repository.DealRepository
}

// NewMemoService 构造备忘服务（写端点需引用校验，注入 customers/deals）。
func NewMemoService(memos repository.MemoRepository, txs repository.TxManager,
	customers repository.CustomerRepository, deals repository.DealRepository) MemoService {
	return &memoService{memos: memos, txs: txs, customers: customers, deals: deals}
}

// List 返回当前身份本人的备忘。
//
// 未登录 / 平台身份 / 没挂团队都返回空列表：个人数据只按 ownerId 匹配，
// 团队只用来缩小取数范围。
func (s *memoService) List(ctx context.Context, actor *ctxs.Principal, trash bool) ([]dto.MemoResponse, error) {
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return nil, err
	}
	teamID := actor.TeamID()
	if teamID == "" {
		return []dto.MemoResponse{}, nil
	}

	all, err := s.memos.ListByTeam(ctx, teamID)
	if err != nil {
		return nil, fmt.Errorf("读取备忘列表: %w", err)
	}

	out := make([]dto.MemoResponse, 0, len(all))
	for i := range all {
		memo := &all[i]
		// canSeePersonalData：只有本人可见。
		if memo.OwnerID != actor.UserID {
			continue
		}
		if memo.IsDeleted() != trash {
			continue
		}
		out = append(out, memoToResponse(memo))
	}
	return out, nil
}

// memoToResponse 把库行映射成对外形状，复刻 Node loadMemos 的兜底。
//
// 关键点：deleted_at 为空时 Node 给的是空串（不是 undefined），所以这里用 "" 而不是 nil。
func memoToResponse(m *model.Memo) dto.MemoResponse {
	return dto.MemoResponse{
		ID:         m.ID,
		Title:      m.Title,
		Content:    derefString(m.Content),
		Category:   derefString(m.Category),
		Tags:       derefString(m.Tags),
		CustomerID: m.CustomerID,
		DealID:     m.DealID,
		Pinned:     m.Pinned != nil && *m.Pinned != 0,
		Archived:   m.Archived != nil && *m.Archived != 0,
		OwnerID:    m.OwnerID,
		TeamID:     m.TeamID,
		DeletedAt:  formatOptionalTimeOrEmpty(m.DeletedAt),
		UpdatedAt:  formatOptionalTimeOrEmpty(m.UpdatedAt),
	}
}

// derefString 把可空列转成字符串（nil → ""），对齐 Node 的 `row.x || ""`。
func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// formatOptionalTimeOrEmpty 与 formatOptionalTime 的区别：无值时给空串而不是 nil。
// 备忘的 deletedAt / updatedAt 在 Node 里恒有键，空值是 ""。
func formatOptionalTimeOrEmpty(t *time.Time) string {
	if t == nil {
		return ""
	}
	return formatJSONTime(*t)
}
