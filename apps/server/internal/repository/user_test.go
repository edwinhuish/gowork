package repository_test

// 守住 ListActiveByTeam 的两条口径：只要本团队、只要在职账号。
// 对齐 Node prospectAssigneesFor：users.filter(status==="active" && teamId===user.teamId)。

import (
	"context"
	"testing"

	"example.com/app/internal/model"
)

func TestUserRepositoryListActiveByTeam(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	seed := []model.User{
		{ID: "u_a", Name: "A", Email: "a@example.com", Role: "sales", TeamID: "t1", Status: model.UserStatusActive},
		{ID: "u_b", Name: "B", Email: "b@example.com", Role: "manager", TeamID: "t1", Status: model.UserStatusActive},
		{ID: "u_c", Name: "C", Email: "c@example.com", Role: "sales", TeamID: "t1", Status: model.UserStatusDisabled},
		{ID: "u_d", Name: "D", Email: "d@example.com", Role: "sales", TeamID: "t2", Status: model.UserStatusActive},
	}
	for i := range seed {
		if err := f.db.Create(&seed[i]).Error; err != nil {
			t.Fatalf("造账号 %s: %v", seed[i].ID, err)
		}
	}

	got, err := f.users.ListActiveByTeam(ctx, "t1")
	if err != nil {
		t.Fatalf("ListActiveByTeam: %v", err)
	}

	ids := make(map[string]bool, len(got))
	for i := range got {
		ids[got[i].ID] = true
	}
	if len(got) != 2 || !ids["u_a"] || !ids["u_b"] {
		t.Fatalf("期望仅 t1 在职账号 u_a/u_b，实际 %v", ids)
	}
}
