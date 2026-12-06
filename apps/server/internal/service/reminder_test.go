package service

import (
	"context"
	"testing"

	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/pkg/role"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// fakeReminderRepo 用内存切片替代真实仓储，便于断言 service 的过滤与映射。
type fakeReminderRepo struct {
	rows []model.Reminder
}

func (f *fakeReminderRepo) ListByTeam(_ context.Context, teamID string) ([]model.Reminder, error) {
	out := make([]model.Reminder, 0, len(f.rows))
	for _, r := range f.rows {
		if r.TeamID == teamID {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *fakeReminderRepo) ListAll(context.Context) ([]model.Reminder, error) {
	return append([]model.Reminder(nil), f.rows...), nil
}

func (f *fakeReminderRepo) GetByID(_ context.Context, id string) (*model.Reminder, error) {
	for i := range f.rows {
		if f.rows[i].ID == id {
			return &f.rows[i], nil
		}
	}
	return nil, errs.ErrNotFound
}

func (f *fakeReminderRepo) Create(_ context.Context, r *model.Reminder) error {
	f.rows = append(f.rows, *r)
	return nil
}

func (f *fakeReminderRepo) Update(_ context.Context, r *model.Reminder) error {
	for i := range f.rows {
		if f.rows[i].ID == r.ID {
			f.rows[i] = *r
			return nil
		}
	}
	return errs.ErrNotFound
}

func intPtr(v int) *int { return &v }

func TestReminderList_VisibilityByRole(t *testing.T) {
	cols := []model.Reminder{
		{ID: "own", Title: "我的提醒", OwnerID: "u1", TeamID: "t1"},
		{ID: "peer", Title: "同事提醒", OwnerID: "u2", TeamID: "t1"},
		{ID: "other-team", Title: "他组提醒", OwnerID: "u9", TeamID: "t2"},
	}
	svc := NewReminderService(&fakeReminderRepo{rows: cols})

	cases := []struct {
		name   string
		actor  *ctxs.Principal
		expect []string
	}{
		{"sales 只看本人", scopeActor("u1", "t1", role.Sales, ""), []string{"own"}},
		{"manager 看同团队", scopeActor("u2", "t1", role.Manager, ""), []string{"own", "peer"}},
		{"admin 看同团队", scopeActor("u3", "t1", role.Admin, ""), []string{"own", "peer"}},
		{"super_admin(带 IAM) 全量", scopeActor("u4", "", role.SuperAdmin, "iam"), []string{"own", "peer", "other-team"}},
		{"super_admin(无 IAM) 视为平台，不可见", scopeActor("u4", "", role.SuperAdmin, ""), []string{}},
		{"平台身份不可见", scopeActor("ops", "", role.SuperAdmin, "platform"), []string{}},
		{"未登录", nil, []string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := svc.List(context.Background(), tc.actor)
			if err != nil {
				t.Fatalf("List 出错: %v", err)
			}
			ids := make([]string, 0, len(got))
			for _, r := range got {
				ids = append(ids, r.ID)
			}
			if len(ids) != len(tc.expect) {
				t.Fatalf("数量不符: 期望 %v, 实际 %v", tc.expect, ids)
			}
			for i := range ids {
				if ids[i] != tc.expect[i] {
					t.Fatalf("顺序不符: 期望 %v, 实际 %v", tc.expect, ids)
				}
			}
		})
	}
}

func TestReminderResponse_Defaults(t *testing.T) {
	r := &model.Reminder{
		ID:      "r1",
		Title:   "空字段规则",
		OwnerID: "u1",
		TeamID:  "t1",
	}
	got := reminderToResponse(r)

	if got.Channel != "站内" {
		t.Errorf("channel 应恒为 站内, 实际 %q", got.Channel)
	}
	if got.TimeUnit != "day" {
		t.Errorf("timeUnit 空值应回 day, 实际 %q", got.TimeUnit)
	}
	if got.Priority != "normal" {
		t.Errorf("priority 空值应回 normal, 实际 %q", got.Priority)
	}
	if got.TargetOwnerID != "u1" {
		t.Errorf("targetOwnerId 空值应回 ownerId, 实际 %q", got.TargetOwnerID)
	}
	if !got.Enabled || !got.GenerateTodo {
		t.Errorf("enabled/generateTodo 空值应视为启用, 实际 %v/%v", got.Enabled, got.GenerateTodo)
	}
	if got.Status != "enabled" {
		t.Errorf("status 应为 enabled, 实际 %q", got.Status)
	}
	if got.Days != nil {
		t.Errorf("days 空值应为 nil, 实际 %v", *got.Days)
	}
	if got.TargetCustomerIDs == nil || len(got.TargetCustomerIDs) != 0 {
		t.Errorf("targetCustomerIds 空值应为空数组, 实际 %v", got.TargetCustomerIDs)
	}
	if got.LastSkipReasons == nil || len(got.LastSkipReasons) != 0 {
		t.Errorf("lastSkipReasons 空值应为空数组, 实际 %v", got.LastSkipReasons)
	}
}

func TestReminderResponse_ExplicitValues(t *testing.T) {
	r := &model.Reminder{
		ID: "r2", Title: "显式值", OwnerID: "u1", TeamID: "t1",
		Enabled: intPtr(0), GenerateTodo: intPtr(0), DaysCount: intPtr(7),
		TimeUnit: strPtr("week"), Priority: strPtr("high"),
		TargetCustomerIDsJSON: strPtr(`["c1","c2"]`),
		LastSkipReasons:       strPtr(`[{"reason":"无联系人"}]`),
	}
	got := reminderToResponse(r)

	if got.Enabled || got.GenerateTodo {
		t.Errorf("enabled/generateTodo 为 0 时应为 false, 实际 %v/%v", got.Enabled, got.GenerateTodo)
	}
	if got.Status != "disabled" {
		t.Errorf("status 应为 disabled, 实际 %q", got.Status)
	}
	if got.Days == nil || *got.Days != 7 || got.TimeUnit != "week" {
		t.Errorf("days/timeUnit 不符: %v/%q", got.Days, got.TimeUnit)
	}
	if len(got.TargetCustomerIDs) != 2 || got.TargetCustomerIDs[0] != "c1" {
		t.Errorf("targetCustomerIds 解析不符: %v", got.TargetCustomerIDs)
	}
	if len(got.LastSkipReasons) != 1 {
		t.Errorf("lastSkipReasons 解析不符: %v", got.LastSkipReasons)
	}
}

// 编译期断言：fakeReminderRepo 满足仓储接口。
var _ repository.ReminderRepository = (*fakeReminderRepo)(nil)
