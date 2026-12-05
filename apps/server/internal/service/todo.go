package service

import (
	"context"
	"fmt"
	"strings"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// TodoService 负责待办列表：取团队全集 → 只看本人（canSeePersonalData）→ 映射 dto。
//
// 对齐 GoodJob GET /api/todos（packages/backend/src/routes/workspace.ts:907-914）：
//
//	const { todos } = store;
//	const scoped = todos.filter((todo) => canSeePersonalData(req.user!, todo.ownerId));
//	res.json({ todos: scoped });
//
// 注意与客户 / 线索 / 商机的区别：待办是**个人数据**，canSeePersonalData 就是
// `user.id === ownerId` 一句，不看角色、不看团队——管理员也只看自己的。
//
// Node 在同一请求里还会跑 archiveExpiredTodos（把过期未处理的待办标 historyAt/status/pinState）；
// 那是写路径，本次只做读端点，不在这里复刻，见 03-execution-log 的已知差异。
type TodoService interface {
	// List 返回当前身份本人的待办。
	List(ctx context.Context, actor *ctxs.Principal) ([]dto.TodoResponse, error)
}

type todoService struct {
	todos repository.TodoRepository
}

// NewTodoService 构造待办服务。
func NewTodoService(todos repository.TodoRepository) TodoService {
	return &todoService{todos: todos}
}

// List 返回当前身份本人的待办。
//
// 未登录 / 平台身份 / 没挂团队都返回空列表：个人数据只按 ownerId 匹配，
// 团队只用来缩小取数范围。
func (s *todoService) List(ctx context.Context, actor *ctxs.Principal) ([]dto.TodoResponse, error) {
	if actor == nil || actor.UserID == "" || IsPlatformIdentity(actor) {
		return []dto.TodoResponse{}, nil
	}
	teamID := actor.TeamID()
	if teamID == "" {
		return []dto.TodoResponse{}, nil
	}

	all, err := s.todos.ListByTeam(ctx, teamID)
	if err != nil {
		return nil, fmt.Errorf("读取待办列表: %w", err)
	}

	out := make([]dto.TodoResponse, 0, len(all))
	for i := range all {
		todo := &all[i]
		// canSeePersonalData：只有本人可见。
		if todo.OwnerID != actor.UserID {
			continue
		}
		out = append(out, todoToResponse(todo))
	}
	return out, nil
}

// todoToResponse 把库行映射成对外形状，复刻 Node loadTodos 的逐列兜底。
//
// 空串兜底必须与 Node 一致：status 空→"pending"、pin_state 空→""（字段照常输出）、
// sort_order / snooze_count 空→0；其余字符串外键为空时该键不出现（omitempty 对齐 memo）。
func todoToResponse(t *model.Todo) dto.TodoResponse {
	return dto.TodoResponse{
		ID:       t.ID,
		Title:    t.Title,
		Type:     t.Type,
		Priority: t.Priority,

		Status:    firstNonEmpty(t.Status, "pending"),
		PinState:  t.PinState,
		SortOrder: t.SortOrder,

		DueAt:   t.DueAt,
		OwnerID: t.OwnerID,
		TeamID:  t.TeamID,
		Related: t.Related,
		Done:    t.Done,

		ImpactAmount: t.ImpactAmount,

		CreatedAt: formatJSONTime(t.CreatedAt),
		HistoryAt: formatOptionalTime(t.HistoryAt),

		CustomerID:          strings.TrimSpace(t.CustomerID),
		DealID:              strings.TrimSpace(t.DealID),
		ReminderRuleID:      strings.TrimSpace(t.ReminderRuleID),
		TriggerKey:          strings.TrimSpace(t.TriggerKey),
		SnoozedFrom:         strings.TrimSpace(t.SnoozedFrom),
		SnoozeReason:        strings.TrimSpace(t.SnoozeReason),
		SnoozeCount:         t.SnoozeCount,
		SnoozedBy:           strings.TrimSpace(t.SnoozedBy),
		CompletedBy:         strings.TrimSpace(t.CompletedBy),
		CompletionResult:    strings.TrimSpace(t.CompletionResult),
		LeadID:              strings.TrimSpace(t.LeadID),
		ProspectCandidateID: strings.TrimSpace(t.ProspectCandidateID),
		TenantProspectID:    strings.TrimSpace(t.TenantProspectID),
		OutreachChannel:     strings.TrimSpace(t.OutreachChannel),
		TouchpointID:        strings.TrimSpace(t.TouchpointID),
		CancellationReason:  strings.TrimSpace(t.CancellationReason),

		CompletedAt: formatOptionalTime(t.CompletedAt),
		CancelledAt: formatOptionalTime(t.CancelledAt),
	}
}
