package service

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// TodoService 负责待办：列表（只看本人）与写端点（契约 6c.1）。
//
// 可见性对齐 GoodJob 的 canSeePersonalData（server-core.ts）：
//
//	export const canSeePersonalData = (user, ownerId) => user.id === ownerId;
//
// 注意与客户 / 线索 / 商机的区别：待办是**个人数据**，canSeePersonalData 就是
// `user.id === ownerId` 一句，不看角色、不看团队——管理员也只看自己的。
//
// Node 的 GET /api/todos 在同一请求里先跑 archiveExpiredTodos（把过期未处理的待办
// 标 historyAt/status/pinState 再返回），List 同步复刻；午夜定时归档
// （scheduleMidnightTodoArchive）由本批次未实现的调度器承担，暂只靠请求触发。
type TodoService interface {
	// List 返回当前身份本人的待办（先内联归档过期项，对齐 Node 同请求副作用）。
	List(ctx context.Context, actor *ctxs.Principal) ([]dto.TodoResponse, error)

	// Create 新建待办；triggerKey 命中本人已有待办时返回已有那条并标幂等。
	Create(ctx context.Context, actor *ctxs.Principal, req dto.TodoCreateRequest) (*dto.TodoCreateResponse, error)

	// Update 编辑待办（PATCH），全字段可选。
	Update(ctx context.Context, actor *ctxs.Principal, id string, req dto.TodoUpdateRequest) (*dto.TodoUpdateResponse, error)

	// Complete 完成待办；挂提醒规则的必须填处理结果。
	Complete(ctx context.Context, actor *ctxs.Principal, id string, req dto.TodoCompleteRequest) (*dto.TodoUpdateResponse, error)

	// ArchiveDue 把本人过期未处理的待办归档，返回归档的整条列表。
	ArchiveDue(ctx context.Context, actor *ctxs.Principal) (*dto.TodoArchiveDueResponse, error)

	// Restore 从历史列表恢复待办（dueAt 回到当前分钟）。
	Restore(ctx context.Context, actor *ctxs.Principal, id string) (*dto.TodoUpdateResponse, error)

	// Reorder 按给定顺序重排（manual 清置顶；top/bottom 给 targetId 打置顶标记）。
	Reorder(ctx context.Context, actor *ctxs.Principal, req dto.TodoReorderRequest) (*dto.TodoReorderResponse, error)

	// Delete 删除待办；挂提醒规则的必须走完成 / 无需处理。
	Delete(ctx context.Context, actor *ctxs.Principal, id string) (*dto.TodoDeleteResponse, error)
}

type todoService struct {
	todos repository.TodoRepository
	txs   repository.TxManager
}

// NewTodoService 构造待办服务。
func NewTodoService(todos repository.TodoRepository, txs repository.TxManager) TodoService {
	return &todoService{todos: todos, txs: txs}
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

	// Node 的 GET /api/todos 先跑 archiveExpiredTodos（写路径），再返回列表。
	// 这里包事务复刻同一副作用：没有过期项时零写入，行为不变。
	if err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		all, err := s.todos.ListByTeam(ctx, teamID)
		if err != nil {
			return err
		}
		return archiveExpiredTodos(ctx, s.todos, all, time.Now().UTC(), actor.UserID)
	}); err != nil {
		return nil, fmt.Errorf("归档过期待办: %w", err)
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

// Create 新建待办（契约 6c.1，Node routes/workspace.ts:563-601）。
//
// triggerKey 幂等：本人已有同键待办时原样返回（deduplicated=true），不新建。
// 字段缺省 type=other、priority=normal、dueAt/related=""；sortOrder 沿用
// Node 的 nextTodoSortOrder（Math.min(0,...)-1，恒为负数递减）。新建后立即
// 判 shouldArchiveTodo：过期项直接进历史（status 保持 pending）。
//
// 已知差异：Node 创建后同步企微跟进（synchronizeWhatsAppFollowup），Go 侧无
// 企微域，登记不实现（透传忽略），不影响响应形状。
func (s *todoService) Create(ctx context.Context, actor *ctxs.Principal, req dto.TodoCreateRequest) (*dto.TodoCreateResponse, error) {
	if actor == nil || actor.UserID == "" || IsPlatformIdentity(actor) {
		return nil, errs.ErrForbidden
	}
	teamID := actor.TeamID()
	if teamID == "" {
		return nil, errs.ErrForbidden
	}

	// 校验顺序对齐 Node zod：type / priority 枚举非法 → 400。
	todoType := strings.TrimSpace(req.Type)
	if todoType == "" {
		todoType = "other"
	}
	if !dto.ValidateTodoType(todoType) {
		return nil, errs.BadRequest("待办类型无效")
	}
	priority := strings.TrimSpace(req.Priority)
	if priority == "" {
		priority = "normal"
	}
	if !dto.ValidateTodoPriority(priority) {
		return nil, errs.BadRequest("优先级无效")
	}
	dueAt := ""
	if req.DueAt != nil {
		dueAt = *req.DueAt
	}
	related := ""
	if req.Related != nil {
		related = *req.Related
	}
	customerID := ""
	if req.CustomerID != nil {
		customerID = strings.TrimSpace(*req.CustomerID)
	}
	triggerKey := ""
	if req.TriggerKey != nil {
		triggerKey = strings.TrimSpace(*req.TriggerKey)
	}

	var out *dto.TodoCreateResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		// triggerKey 幂等：只对本人生效（Node 同口径）。
		if triggerKey != "" {
			existing, err := s.todos.ListByTeam(ctx, teamID)
			if err != nil {
				return err
			}
			for i := range existing {
				if existing[i].OwnerID == actor.UserID && existing[i].TriggerKey == triggerKey {
					out = &dto.TodoCreateResponse{Todo: todoToResponse(&existing[i]), Deduplicated: true}
					return nil
				}
			}
		}

		now := time.Now().UTC()
		sortOrder, err := s.nextTodoSortOrder(ctx, actor.UserID)
		if err != nil {
			return err
		}
		todo := &model.Todo{
			ID:         fmt.Sprintf("t_%d", now.UnixMilli()),
			Title:      req.Title,
			Type:       todoType,
			Priority:   priority,
			Status:     "pending",
			PinState:   "",
			SortOrder:  sortOrder,
			DueAt:      dueAt,
			OwnerID:    actor.UserID,
			TeamID:     teamID,
			Related:    related,
			Done:       false,
			CreatedAt:  now,
			CustomerID: customerID,
			TriggerKey: triggerKey,
		}
		if shouldArchiveTodo(todo, now) {
			todo.HistoryAt = &now
		}
		if err := s.todos.Create(ctx, todo); err != nil {
			return err
		}
		out = &dto.TodoCreateResponse{Todo: todoToResponse(todo)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Update 编辑待办（PATCH，契约 6c.1，Node routes/workspace.ts:859-945）。
//
// 分支顺序对齐 Node：404 → 已取消守卫（done=false 或 historyAt="" 时 409）→
// done 分支（挂提醒必须填处理结果）→ status（done 时恒 pending）→
// title/type/priority 真值才更新 → dueAt（挂提醒且变更需 snoozeReason）→
// related/pinState/sortOrder 传了才改 → historyAt → 未显式传 historyAt 时
// 跑 shouldArchiveTodo 自动归档。
func (s *todoService) Update(ctx context.Context, actor *ctxs.Principal, id string, req dto.TodoUpdateRequest) (*dto.TodoUpdateResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}

	var out *dto.TodoUpdateResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		todo, err := s.ownTodo(ctx, actor, id)
		if err != nil {
			return err
		}

		// 已取消的待办不能重新启用（done=false 表示要恢复未完成）或拉回当前列表。
		if todo.CancelledAt != nil &&
			((req.Done != nil && !*req.Done) || (req.HistoryAt != nil && *req.HistoryAt == "")) {
			return cancelledTodoError(todo)
		}

		if req.Done != nil {
			if *req.Done && todo.ReminderRuleID != "" &&
				(req.CompletionResult == nil || strings.TrimSpace(*req.CompletionResult) == "") {
				return errs.BadRequest("请填写本次跟进处理结果")
			}
			todo.Done = *req.Done
			now := time.Now().UTC()
			if *req.Done {
				todo.Status = "pending"
				todo.CompletedAt = &now
				todo.CompletedBy = actor.UserID
				completionResult := ""
				if req.CompletionResult != nil {
					completionResult = strings.TrimSpace(*req.CompletionResult)
				}
				todo.CompletionResult = completionResult
			} else {
				todo.CompletedAt = nil
				todo.CompletedBy = ""
				todo.CompletionResult = ""
			}
		}
		// status：done 时恒 pending（Node 同语义）。
		if req.Status != nil {
			if todo.Done {
				todo.Status = "pending"
			} else {
				todo.Status = strings.TrimSpace(*req.Status)
			}
		}
		if req.Title != nil && *req.Title != "" {
			todo.Title = *req.Title
		}
		if req.Type != nil && *req.Type != "" {
			if !dto.ValidateTodoType(strings.TrimSpace(*req.Type)) {
				return errs.BadRequest("待办类型无效")
			}
			todo.Type = strings.TrimSpace(*req.Type)
		}
		if req.Priority != nil && *req.Priority != "" {
			if !dto.ValidateTodoPriority(strings.TrimSpace(*req.Priority)) {
				return errs.BadRequest("优先级无效")
			}
			todo.Priority = strings.TrimSpace(*req.Priority)
		}
		if req.DueAt != nil {
			newDueAt := *req.DueAt
			if todo.ReminderRuleID != "" && newDueAt != todo.DueAt {
				if req.SnoozeReason == nil || strings.TrimSpace(*req.SnoozeReason) == "" {
					return errs.BadRequest("延期提醒请填写原因")
				}
				todo.SnoozedFrom = todo.DueAt
				todo.SnoozeReason = strings.TrimSpace(*req.SnoozeReason)
				todo.SnoozeCount++
				todo.SnoozedBy = actor.UserID
			}
			todo.DueAt = newDueAt
		}
		if req.Related != nil {
			todo.Related = *req.Related
		}
		if req.PinState != nil {
			todo.PinState = *req.PinState
		}
		if req.SortOrder != nil {
			todo.SortOrder = *req.SortOrder
		}
		if req.HistoryAt != nil {
			if *req.HistoryAt == "" {
				todo.HistoryAt = nil
			} else {
				parsed, err := parseFlexibleTime(*req.HistoryAt)
				if err != nil {
					return errs.BadRequest("historyAt 格式无效")
				}
				todo.HistoryAt = &parsed
			}
		}
		// 没显式传 historyAt 时跑自动归档（Node 同分支）。
		if req.HistoryAt == nil && shouldArchiveTodo(todo, time.Now().UTC()) {
			now := time.Now().UTC()
			todo.HistoryAt = &now
			todo.Status = "pending"
			todo.PinState = ""
		}
		if err := s.todos.Update(ctx, todo); err != nil {
			return err
		}
		out = &dto.TodoUpdateResponse{Todo: todoToResponse(todo)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Complete 完成待办（Node routes/workspace.ts:803-824）。
//
// 挂提醒规则的必须填处理结果；completionResult 未传时保留旧值。
func (s *todoService) Complete(ctx context.Context, actor *ctxs.Principal, id string, req dto.TodoCompleteRequest) (*dto.TodoUpdateResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}

	var out *dto.TodoUpdateResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		todo, err := s.ownTodo(ctx, actor, id)
		if err != nil {
			return err
		}
		if todo.ReminderRuleID != "" &&
			(req.CompletionResult == nil || strings.TrimSpace(*req.CompletionResult) == "") {
			return errs.BadRequest("请填写本次跟进处理结果")
		}
		now := time.Now().UTC()
		todo.Done = true
		todo.Status = "pending"
		todo.CompletedAt = &now
		todo.CompletedBy = actor.UserID
		if req.CompletionResult != nil && strings.TrimSpace(*req.CompletionResult) != "" {
			todo.CompletionResult = strings.TrimSpace(*req.CompletionResult)
		}
		if err := s.todos.Update(ctx, todo); err != nil {
			return err
		}
		out = &dto.TodoUpdateResponse{Todo: todoToResponse(todo)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ArchiveDue 把本人过期未处理的待办归档（Node routes/workspace.ts:826-832）。
// 返回归档的整条列表（Node 返回数组，不是计数）。
func (s *todoService) ArchiveDue(ctx context.Context, actor *ctxs.Principal) (*dto.TodoArchiveDueResponse, error) {
	if actor == nil || actor.UserID == "" || IsPlatformIdentity(actor) {
		return &dto.TodoArchiveDueResponse{Archived: []dto.TodoResponse{}}, nil
	}
	teamID := actor.TeamID()
	if teamID == "" {
		return &dto.TodoArchiveDueResponse{Archived: []dto.TodoResponse{}}, nil
	}

	var out *dto.TodoArchiveDueResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		all, err := s.todos.ListByTeam(ctx, teamID)
		if err != nil {
			return err
		}
		archived := make([]dto.TodoResponse, 0)
		now := time.Now().UTC()
		for i := range all {
			todo := &all[i]
			if todo.OwnerID != actor.UserID || !shouldArchiveTodo(todo, now) {
				continue
			}
			todo.HistoryAt = &now
			todo.Status = "pending"
			todo.PinState = ""
			if err := s.todos.Update(ctx, todo); err != nil {
				return err
			}
			archived = append(archived, todoToResponse(todo))
		}
		out = &dto.TodoArchiveDueResponse{Archived: archived}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Restore 从历史列表恢复待办（Node routes/workspace.ts:834-857）：
// historyAt 清空、dueAt 回到当前分钟、sortOrder 取新的最小-1、pinState 清空；
// status 为 in_progress 且已完成时回 pending。
func (s *todoService) Restore(ctx context.Context, actor *ctxs.Principal, id string) (*dto.TodoUpdateResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}

	var out *dto.TodoUpdateResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		todo, err := s.ownTodo(ctx, actor, id)
		if err != nil {
			return err
		}
		if todo.CancelledAt != nil {
			return cancelledTodoErrorWithFallback(todo, "该待办已取消，不能恢复")
		}
		sortOrder, err := s.nextTodoSortOrder(ctx, actor.UserID)
		if err != nil {
			return err
		}
		todo.HistoryAt = nil
		todo.DueAt = currentMinuteText(time.Now())
		todo.SortOrder = sortOrder
		todo.PinState = ""
		if todo.Status == "in_progress" && todo.Done {
			todo.Status = "pending"
		}
		if err := s.todos.Update(ctx, todo); err != nil {
			return err
		}
		out = &dto.TodoUpdateResponse{Todo: todoToResponse(todo)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Reorder 按给定顺序重排（Node routes/workspace.ts:947-972）：
// 逐个按 ids 顺序写 sortOrder=index+1；manual 清全部置顶，top/bottom 给 targetId 打标。
func (s *todoService) Reorder(ctx context.Context, actor *ctxs.Principal, req dto.TodoReorderRequest) (*dto.TodoReorderResponse, error) {
	if actor == nil || actor.UserID == "" || IsPlatformIdentity(actor) {
		return nil, errs.ErrForbidden
	}
	teamID := actor.TeamID()
	if teamID == "" {
		return nil, errs.ErrForbidden
	}
	mode := "manual"
	if req.Mode != nil && *req.Mode != "" {
		mode = *req.Mode
	}
	if mode != "manual" && mode != "top" && mode != "bottom" {
		return nil, errs.BadRequest("mode 无效")
	}

	var out *dto.TodoReorderResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		all, err := s.todos.ListByTeam(ctx, teamID)
		if err != nil {
			return err
		}
		// 可见集：只有本人；ids 逐个在可见集里找，任一缺失 → 404。
		byID := make(map[string]*model.Todo)
		for i := range all {
			if all[i].OwnerID == actor.UserID {
				byID[all[i].ID] = &all[i]
			}
		}
		selected := make([]*model.Todo, 0, len(req.IDs))
		for _, id := range req.IDs {
			todo, ok := byID[id]
			if !ok {
				return errs.ErrNotFound.WithMsg(todoNotFoundMsg)
			}
			selected = append(selected, todo)
		}
		for i, todo := range selected {
			todo.SortOrder = i + 1
			if mode == "manual" {
				todo.PinState = ""
			} else if todo.ID == strings.TrimSpace(ptrValue(req.TargetID)) {
				todo.PinState = mode
			}
			if err := s.todos.Update(ctx, todo); err != nil {
				return err
			}
		}
		resp := make([]dto.TodoResponse, 0, len(selected))
		for _, todo := range selected {
			resp = append(resp, todoToResponse(todo))
		}
		out = &dto.TodoReorderResponse{Todos: resp}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Delete 删除待办（Node routes/workspace.ts:974-989）：物理删除；
// 挂提醒规则的必须先完成或标记无需处理。
func (s *todoService) Delete(ctx context.Context, actor *ctxs.Principal, id string) (*dto.TodoDeleteResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}

	var out *dto.TodoDeleteResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		todo, err := s.ownTodo(ctx, actor, id)
		if err != nil {
			return err
		}
		if todo.ReminderRuleID != "" {
			return errs.BadRequest("跟进提醒需完成或标记无需处理，不能直接删除")
		}
		if err := s.todos.Delete(ctx, todo.ID); err != nil {
			return err
		}
		out = &dto.TodoDeleteResponse{OK: true, ID: todo.ID}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ---- 写端点内部工具 ----

// todoNotFoundMsg 与 Node 的 404 文案一致。
const todoNotFoundMsg = "待办不存在"

// ownTodo 取一条本人待办：查不到或不是本人的都按 404（canSeePersonalData）。
func (s *todoService) ownTodo(ctx context.Context, actor *ctxs.Principal, id string) (*model.Todo, error) {
	todo, err := s.todos.GetByID(ctx, id)
	if err != nil {
		return nil, errs.ErrNotFound.WithMsg(todoNotFoundMsg)
	}
	if todo.OwnerID != actor.UserID {
		return nil, errs.ErrNotFound.WithMsg(todoNotFoundMsg)
	}
	return todo, nil
}

// cancelledTodoError 按是否有取消原因给 409 文案（恢复场景的兜底文案由调用方传）。
func cancelledTodoError(todo *model.Todo) error {
	return cancelledTodoErrorWithFallback(todo, "该待办已取消，不能重新启用")
}

func cancelledTodoErrorWithFallback(todo *model.Todo, fallback string) error {
	if todo.CancellationReason != "" {
		return errs.ErrConflict.WithMsg(fmt.Sprintf("该待办已取消：%s", todo.CancellationReason))
	}
	return errs.ErrConflict.WithMsg(fallback)
}

// nextTodoSortOrder 对齐 Node（server-core.ts:6585-6588）：
// Math.min(0, ...本主人所有 sort_order) - 1——恒为负数递减，不是 max+1。
func (s *todoService) nextTodoSortOrder(ctx context.Context, ownerID string) (int, error) {
	min, ok, err := s.todos.MinSortOrder(ctx, ownerID)
	if err != nil {
		return 0, err
	}
	if !ok || min > 0 {
		min = 0
	}
	return min - 1, nil
}

// shouldArchiveTodo 对齐 Node（server-core.ts:6528-6535）：
// 已归档 → false；挂提醒且未完成 → false；dueAt 解析出的日期早于本地今天 → true。
func shouldArchiveTodo(todo *model.Todo, now time.Time) bool {
	if todo.HistoryAt != nil {
		return false
	}
	if todo.ReminderRuleID != "" && !todo.Done {
		return false
	}
	parsed := parseDueDate(todo.DueAt, todo.CreatedAt)
	if parsed == nil {
		return false
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	return parsed.Before(today)
}

// archiveExpiredTodos 把给定集合里应归档的待办写 historyAt/status/pinState，
// 对齐 Node archiveExpiredTodos（server-core.ts:6537-6546）。返回是否有写入。
func archiveExpiredTodos(ctx context.Context, todos repository.TodoRepository, all []model.Todo, now time.Time, ownerID string) error {
	for i := range all {
		todo := &all[i]
		if ownerID != "" && todo.OwnerID != ownerID {
			continue
		}
		if !shouldArchiveTodo(todo, now) {
			continue
		}
		todo.HistoryAt = &now
		todo.Status = "pending"
		todo.PinState = ""
		if err := todos.Update(ctx, todo); err != nil {
			return err
		}
	}
	return nil
}

// parseDueDate 对齐 Node parseDueDate（server-core.ts:6548-6560）：
// 「YYYY-M-D」前缀按本地日期解析（月日越界交给构造）；「昨天/前天/今天/明天」
// 与 HH:mm 相对 fallback（created_at）计算；空串回今天；其余可解析 fallback 时
// 也回今天，不可解析回 nil。年份/月日取前缀数字，无法解析时返回 nil。
func parseDueDate(value string, fallbackCreatedAt time.Time) *time.Time {
	text := strings.TrimSpace(value)
	// 精确日期前缀：^YYYY-M-D。
	if len(text) >= 8 {
		dash1 := strings.IndexByte(text, '-')
		if dash1 > 0 && dash1+2 < len(text) {
			dash2 := strings.IndexByte(text[dash1+1:], '-')
			if dash2 > 0 {
				year, errY := strconv.Atoi(text[:dash1])
				month, errM := strconv.Atoi(text[dash1+1 : dash1+1+dash2])
				rest := text[dash1+1+dash2+1:]
				dayEnd := 0
				for dayEnd < len(rest) && rest[dayEnd] >= '0' && rest[dayEnd] <= '9' {
					dayEnd++
				}
				day, errD := strconv.Atoi(rest[:dayEnd])
				if errY == nil && errM == nil && errD == nil && dayEnd > 0 && len(text[:dash1]) == 4 {
					d := time.Date(year, time.Month(month), day, 0, 0, 0, 0, fallbackCreatedAt.Location())
					return &d
				}
			}
		}
	}
	var today time.Time
	if !fallbackCreatedAt.IsZero() {
		today = time.Date(fallbackCreatedAt.Year(), fallbackCreatedAt.Month(), fallbackCreatedAt.Day(), 0, 0, 0, 0, fallbackCreatedAt.Location())
	} else {
		n := time.Now()
		today = time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, n.Location())
	}
	switch {
	case strings.Contains(text, "昨天"):
		d := today.AddDate(0, 0, -1)
		return &d
	case strings.Contains(text, "前天"):
		d := today.AddDate(0, 0, -2)
		return &d
	case text == "":
		d := today
		return &d
	case strings.Contains(text, "今天") || todoTimeOnlyRE.MatchString(text):
		d := today
		return &d
	case strings.Contains(text, "明天"):
		d := today.AddDate(0, 0, 1)
		return &d
	}
	if !fallbackCreatedAt.IsZero() {
		d := today
		return &d
	}
	return nil
}

// todoTimeOnlyRE 匹配 Node 的 /^(\d{1,2}):(\d{2})$/（「10:30」这类纯时间）。
var todoTimeOnlyRE = regexp.MustCompile(`^\d{1,2}:\d{2}$`)

// currentMinuteText 对齐 Node currentMinuteText（server-core.ts:6859-6866）：
// 「YYYY-MM-DD HH:mm」本地当前分钟。
func currentMinuteText(now time.Time) string {
	return now.Format("2006-01-02 15:04")
}

// parseFlexibleTime 解析请求里的 historyAt（ISO 字符串）；空串由调用方先行处理。
func parseFlexibleTime(value string) (time.Time, error) {
	return time.Parse(time.RFC3339, strings.TrimSpace(value))
}

// ptrValue 取指针字符串的安全值。
func ptrValue(p *string) string {
	if p == nil {
		return ""
	}
	return *p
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
