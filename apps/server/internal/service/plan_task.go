package service

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// PlanTaskService 负责计划任务列表：取团队全集 → 只看本人（canSeePersonalData）→ 映射 dto → 业务排序。
//
// 对齐 GoodJob GET /api/plan-tasks（routes/workspace.ts:962-966）：
//
//	const scoped = planTasks.filter((task) => canSeePersonalData(req.user!, task.ownerId));
//	res.json({ tasks: sortPlanTasks(scoped) });
//
// sortPlanTasks（routes/workspace.ts:123-138）：
//
//	status 权重 active(0) < planned(1) < done(2) < cancelled(3)
//	→ priority 权重 high(0) < medium(1) < normal(2)
//	→ updatedAt 倒序（字符串比较）
//
// 与待办/备忘一样是**个人数据**（canSeePersonalData = user.id === ownerId），不看角色/团队。
type PlanTaskService interface {
	// List 返回当前身份本人的计划任务。
	List(ctx context.Context, actor *ctxs.Principal) ([]dto.PlanTaskResponse, error)
}

type planTaskService struct {
	tasks repository.PlanTaskRepository
}

// NewPlanTaskService 构造计划任务服务。
func NewPlanTaskService(tasks repository.PlanTaskRepository) PlanTaskService {
	return &planTaskService{tasks: tasks}
}

// List 返回当前身份本人的计划任务。
//
// 未登录 / 平台身份 / 没挂团队都返回空列表：个人数据只按 ownerId 匹配，团队只用来缩小取数范围。
func (s *planTaskService) List(ctx context.Context, actor *ctxs.Principal) ([]dto.PlanTaskResponse, error) {
	if actor == nil || actor.UserID == "" || IsPlatformIdentity(actor) {
		return []dto.PlanTaskResponse{}, nil
	}
	teamID := actor.TeamID()
	if teamID == "" {
		return []dto.PlanTaskResponse{}, nil
	}

	all, err := s.tasks.ListByTeam(ctx, teamID)
	if err != nil {
		return nil, fmt.Errorf("读取计划任务列表: %w", err)
	}

	out := make([]dto.PlanTaskResponse, 0, len(all))
	for i := range all {
		task := &all[i]
		// canSeePersonalData：只有本人可见。
		if task.OwnerID != actor.UserID {
			continue
		}
		out = append(out, planTaskToResponse(task))
	}
	sortPlanTasks(out)
	return out, nil
}

// sortPlanTasks 复刻 Node 的业务排序：status → priority → updatedAt 倒序。
func sortPlanTasks(tasks []dto.PlanTaskResponse) {
	statusWeight := map[string]int{"active": 0, "planned": 1, "done": 2, "cancelled": 3}
	priorityWeight := map[string]int{"high": 0, "medium": 1, "normal": 2}
	sort.SliceStable(tasks, func(i, j int) bool {
		a, b := tasks[i], tasks[j]
		if statusWeight[a.Status] != statusWeight[b.Status] {
			return statusWeight[a.Status] < statusWeight[b.Status]
		}
		if priorityWeight[a.Priority] != priorityWeight[b.Priority] {
			return priorityWeight[a.Priority] < priorityWeight[b.Priority]
		}
		// updatedAt 倒序：Node 用 localeCompare(right, left) > 0，等价于字符串降序。
		return strings.Compare(b.UpdatedAt, a.UpdatedAt) < 0
	})
}

// planTaskToResponse 把库行映射成对外形状，复刻 Node loadPlanTasks 的兜底。
func planTaskToResponse(t *model.PlanTask) dto.PlanTaskResponse {
	phase := derefString(t.Phase)
	if phase == "" {
		phase = "计划任务"
	}
	category := derefString(t.Category)
	if category == "" {
		category = "客户开发"
	}
	priority := t.Priority
	if priority == "" {
		priority = "normal"
	}
	status := t.Status
	if status == "" {
		status = "planned"
	}
	return dto.PlanTaskResponse{
		ID:                 t.ID,
		Title:              t.Title,
		Phase:              phase,
		Category:           category,
		Priority:           priority,
		Status:             status,
		DueAt:              derefString(t.DueAt),
		Target:             derefString(t.Target),
		Description:        derefString(t.Description),
		CustomerID:         t.CustomerID,
		LeadID:             t.LeadID,
		DealID:             t.DealID,
		CompletionResult:   derefString(t.CompletionResult),
		CompletedAt:        formatOptionalTimeOrEmpty(t.CompletedAt),
		CancellationReason: derefString(t.CancellationReason),
		CancelledAt:        formatOptionalTimeOrEmpty(t.CancelledAt),
		RescheduledFrom:    t.RescheduledFrom,
		RescheduledAt:      formatOptionalTimeOrEmpty(t.RescheduledAt),
		RescheduleReason:   t.RescheduleReason,
		OwnerID:            t.OwnerID,
		TeamID:             t.TeamID,
		CreatedAt:          formatOptionalTimeOrEmpty(t.CreatedAt),
		UpdatedAt:          formatOptionalTimeOrEmpty(t.UpdatedAt),
	}
}
