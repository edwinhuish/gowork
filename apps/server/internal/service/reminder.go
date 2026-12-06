package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/authz"
	"example.com/app/internal/pkg/role"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// ReminderService 负责提醒列表：取团队全集 → canSeeOwner 过滤 → 映射 dto。
//
// 对齐 GoodJob GET /api/reminders（packages/backend/src/routes/workspace.ts:2182-2188）：
//
//	const scoped = reminders.filter((reminder) =>
//	  authz.CanSeeOwner(req.user!, reminder.ownerId, reminder.teamId),
//	);
//	res.json({ reminders: scoped });
//
// 注意：提醒规则是**业务数据**（canSeeOwner），与待办/备忘那类个人数据不同——
// admin/manager 能看到同团队他人的规则，super_admin 全量，平台身份不可见。
type ReminderService interface {
	// List 返回当前身份可见的提醒规则。
	List(ctx context.Context, actor *ctxs.Principal) ([]dto.ReminderResponse, error)
}

type reminderService struct {
	reminders repository.ReminderRepository
}

// NewReminderService 构造提醒服务。
func NewReminderService(reminders repository.ReminderRepository) ReminderService {
	return &reminderService{reminders: reminders}
}

// List 返回当前身份可见的提醒规则。
//
// 未登录 / 平台身份 / 没挂团队都返回空列表：平台身份不属于任何公司业务数据，
// 团队为空时仓储取不到全集，直接短路。
func (s *reminderService) List(ctx context.Context, actor *ctxs.Principal) ([]dto.ReminderResponse, error) {
	if actor == nil || actor.UserID == "" || authz.IsPlatformIdentity(actor) {
		return []dto.ReminderResponse{}, nil
	}
	teamID := actor.TeamID()

	// super_admin 不受团队限制（canSeeOwner 对其恒真），Node 里也是拿全量再过滤；
	// 其余身份只取本人团队。
	var all []model.Reminder
	var err error
	if actor.Role == role.SuperAdmin {
		all, err = s.reminders.ListAll(ctx)
	} else if teamID == "" {
		return []dto.ReminderResponse{}, nil
	} else {
		all, err = s.reminders.ListByTeam(ctx, teamID)
	}
	if err != nil {
		return nil, fmt.Errorf("读取提醒列表: %w", err)
	}

	out := make([]dto.ReminderResponse, 0, len(all))
	for i := range all {
		reminder := &all[i]
		if !authz.CanSeeOwner(actor, reminder.OwnerID, reminder.TeamID) {
			continue
		}
		out = append(out, reminderToResponse(reminder))
	}
	return out, nil
}

// reminderToResponse 把库行映射成对外形状，复刻 Node loadReminders 的兜底。
func reminderToResponse(r *model.Reminder) dto.ReminderResponse {
	enabled := r.Enabled == nil || *r.Enabled != 0
	status := "disabled"
	if enabled {
		status = "enabled"
	}
	timeUnit := derefString(r.TimeUnit)
	if timeUnit != "minute" && timeUnit != "hour" && timeUnit != "week" {
		timeUnit = "day"
	}
	priority := derefString(r.Priority)
	if priority == "" {
		priority = "normal"
	}
	targetOwnerID := derefString(r.TargetOwnerID)
	if targetOwnerID == "" {
		targetOwnerID = r.OwnerID
	}
	generateTodo := r.GenerateTodo == nil || *r.GenerateTodo != 0

	return dto.ReminderResponse{
		ID:      r.ID,
		Title:   r.Title,
		Rule:    derefString(r.RuleText),
		DueAt:   derefString(r.DueAt),
		Channel: "站内",
		Status:  status,

		OwnerID: r.OwnerID,
		TeamID:  r.TeamID,

		RuleType:    derefString(r.RuleType),
		TargetStage: derefString(r.TargetStage),
		Days:        r.DaysCount,
		TimeUnit:    timeUnit,

		TargetCustomerIDs: parseStringArray(r.TargetCustomerIDsJSON),

		GenerateTodo: generateTodo,
		Priority:     priority,
		Enabled:      enabled,

		GeneratedCount:   r.GeneratedCount,
		TargetOwnerID:    targetOwnerID,
		LastRunBy:        derefString(r.LastRunBy),
		LastRunAt:        formatOptionalTimeOrEmpty(r.LastRunAt),
		LastMatchedCount: r.LastMatchedCount,
		LastCreatedCount: r.LastCreatedCount,
		LastSkippedCount: r.LastSkippedCount,
		LastFailedCount:  r.LastFailedCount,
		LastError:        derefString(r.LastError),
		LastSkipReasons:  parseJSONArray(r.LastSkipReasons),
	}
}

// parseStringArray 解析 target_customer_ids_json：空值或非法 JSON 都回空数组（对齐 Node 的 []）。
func parseStringArray(raw *string) []string {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return []string{}
	}
	var ids []string
	if err := json.Unmarshal([]byte(*raw), &ids); err != nil {
		return []string{}
	}
	return ids
}

// parseJSONArray 解析 last_skip_reasons：空值回空数组，非法 JSON 也回空数组（对拍口径）。
func parseJSONArray(raw *string) []any {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return []any{}
	}
	var items []any
	if err := json.Unmarshal([]byte(*raw), &items); err != nil {
		return []any{}
	}
	return items
}
