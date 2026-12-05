package service

import (
	"testing"
	"time"

	"example.com/app/internal/model"
)

// 本文件是 customerWithPipeline 的纯函数测试：不建库，只构造客户与关联数据，
// 断言派生字段与 Node 的 customerWithPipeline 逐项一致。

func at(y int, m time.Month, d, h int) time.Time {
	return time.Date(y, m, d, h, 0, 0, 0, time.UTC)
}

func ptrTime(t time.Time) *time.Time { return &t }

func TestCustomerGradeFromHealth(t *testing.T) {
	cases := []struct {
		health int
		want   string
	}{
		{100, "A"}, {85, "A"},
		{84, "B"}, {70, "B"},
		{69, "C"}, {55, "C"},
		{54, "D"}, {0, "D"},
	}
	for _, tc := range cases {
		if got := CustomerGradeFromHealth(tc.health); got != tc.want {
			t.Fatalf("CustomerGradeFromHealth(%d) = %s, want %s", tc.health, got, tc.want)
		}
	}
}

func TestBuildCustomerViewsDerivedFields(t *testing.T) {
	rel := NewCustomerRelations(
		[]model.User{
			{ID: "u-owner", Name: "张三"},
			{ID: "u-prev", Name: "李四"},
			{ID: "u-releaser", Name: "王五"},
			{ID: "u-op", Name: "赵六"},
		},
		[]model.CustomerActivity{
			{ID: "a-old", CustomerID: "c1", Type: "call", OperatorID: "u-op", CreatedAt: at(2026, 1, 1, 9)},
			{ID: "a-new", CustomerID: "c1", OperatorID: "u-ghost", CreatedAt: at(2026, 2, 1, 9)},
		},
		[]model.Deal{
			{ID: "d-active", CustomerID: "c1", Stage: "谈判", Amount: 100},
			{ID: "d-won", CustomerID: "c1", Stage: "成交", Amount: 500, ClosedAt: ptrTime(at(2026, 3, 1, 0))},
			{ID: "d-won2", CustomerID: "c1", Stage: "成交", Amount: 250, ClosedAt: ptrTime(at(2026, 4, 1, 0))},
			{ID: "d-lost", CustomerID: "c1", Stage: "丢单", Amount: 999},
			{ID: "d-archived", CustomerID: "c1", Stage: "询盘", Amount: 777, ArchivedAt: ptrTime(at(2026, 1, 5, 0))},
		},
		nil,
		[]model.CustomerIntelligenceSuggestion{
			{ID: "s-ok", TeamID: "t1", OwnerID: "u-owner", CustomerID: "c1", Status: "pending", CreatedAt: at(2026, 5, 1, 0)},
			{ID: "s-old", TeamID: "t1", OwnerID: "u-owner", CustomerID: "c1", Status: "pending", CreatedAt: at(2026, 5, 2, 0)},
			// 归属人已变更：旧建议不应挂到新归属人身上。
			{ID: "s-wrong-owner", TeamID: "t1", OwnerID: "u-prev", CustomerID: "c1", Status: "pending", CreatedAt: at(2026, 5, 3, 0)},
		},
	)

	customers := []model.Customer{{
		ID:              "c1",
		Company:         "ACME",
		TeamID:          "t1",
		OwnerID:         "u-owner",
		PreviousOwnerID: "u-prev",
		ReleasedBy:      "u-releaser",
		Health:          72,
		Grade:           "",
		Lifecycle:       "",
		CreatedAt:       at(2026, 1, 1, 0),
	}}

	views := BuildCustomerViews(customers, rel)
	if len(views) != 1 {
		t.Fatalf("期望 1 条，实际 %d", len(views))
	}
	view := views[0]

	if view.OwnerName != "张三" || view.PreviousOwnerName != "李四" || view.ReleasedByName != "王五" {
		t.Fatalf("归属人姓名不符: %q / %q / %q", view.OwnerName, view.PreviousOwnerName, view.ReleasedByName)
	}
	if view.Grade != "B" {
		t.Fatalf("grade 为空时应按 health=72 推算为 B，实际 %q", view.Grade)
	}
	if view.LifecycleStatus != "open" {
		t.Fatalf("lifecycle 为空时应为 open，实际 %q", view.LifecycleStatus)
	}
	if view.HasWonDeal {
		t.Fatalf("lifecycle 不是 won 时 hasWonDeal 应为 false")
	}

	if view.WonDealCount != 2 || view.WonDealAmount != 750 {
		t.Fatalf("成交商机统计错误: count=%d amount=%v", view.WonDealCount, view.WonDealAmount)
	}
	if view.LastWonAt != "2026-04-01T00:00:00.000Z" {
		t.Fatalf("lastWonAt 应取最晚的 closedAt，实际 %q", view.LastWonAt)
	}
	if view.ActiveDealCount != 1 || view.PipelineAmount != 100 || view.PipelineStage != "谈判" {
		t.Fatalf("活跃商机统计错误: count=%d amount=%v stage=%q", view.ActiveDealCount, view.PipelineAmount, view.PipelineStage)
	}

	if len(view.Activities) != 2 {
		t.Fatalf("期望 2 条跟进记录，实际 %d", len(view.Activities))
	}
	// 最新在前。
	if view.Activities[0].ID != "a-new" {
		t.Fatalf("跟进记录应按时间倒序，首条为 %q", view.Activities[0].ID)
	}
	if view.Activities[0].Type != "note" {
		t.Fatalf("空 type 应兜底为 note，实际 %q", view.Activities[0].Type)
	}
	if view.Activities[0].OperatorName != "未知操作人" {
		t.Fatalf("查不到的操作人应为「未知操作人」，实际 %q", view.Activities[0].OperatorName)
	}
	if view.Activities[0].EditedBy != nil || view.Activities[0].UpdatedAt != nil {
		t.Fatalf("未编辑过的记录 updatedAt/editedBy 应为 nil")
	}
	if view.LastActivityAt != "2026-02-01T09:00:00.000Z" {
		t.Fatalf("lastActivityAt 应取最新一条，实际 %q", view.LastActivityAt)
	}

	if view.PendingIntelligenceCount != 2 {
		t.Fatalf("待采纳建议应为 2 条（排除归属人不符的那条），实际 %d", view.PendingIntelligenceCount)
	}
	if view.PendingIntelligence[0].ID != "s-old" {
		t.Fatalf("待采纳建议应按时间倒序，首条为 %q", view.PendingIntelligence[0].ID)
	}
}

func TestBuildCustomerViewKeepsStoredGrade(t *testing.T) {
	rel := NewCustomerRelations(nil, nil, nil, nil, nil)
	views := BuildCustomerViews([]model.Customer{{ID: "c1", Health: 10, Grade: "A"}}, rel)
	if views[0].Grade != "A" {
		t.Fatalf("库里已有等级时应原样返回，实际 %q", views[0].Grade)
	}
}

func TestBuildCustomerViewWonAtPrecedence(t *testing.T) {
	customerWonAt := at(2026, 6, 1, 0)
	rel := NewCustomerRelations(nil, nil, []model.Deal{
		{ID: "d1", CustomerID: "c1", Stage: "成交", Amount: 1, ClosedAt: ptrTime(at(2026, 7, 1, 0))},
	}, nil, nil)

	views := BuildCustomerViews([]model.Customer{{
		ID:        "c1",
		WonAt:     ptrTime(customerWonAt),
		Grade:     "A",
		Lifecycle: "won",
	}}, rel)

	if views[0].LastWonAt != "2026-06-01T00:00:00.000Z" {
		t.Fatalf("客户自身 wonAt 应优先于商机时间，实际 %q", views[0].LastWonAt)
	}
	if !views[0].HasWonDeal {
		t.Fatalf("lifecycle=won 时 hasWonDeal 应为 true")
	}
}

func TestBuildCustomerViewWhatsappPhone(t *testing.T) {
	cases := []struct {
		name     string
		customer string
		binding  string
		want     string
	}{
		{"客户号码优先", "+8613800000000", "+8613911111111", "+8613800000000"},
		{"客户无号码时用绑定号码", "", "+8613911111111", "+8613911111111"},
		{"都没有时为空", "", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rel := NewCustomerRelations(nil, nil, nil, []model.WhatsAppBinding{
				{ID: "b1", CustomerID: "c1", PhoneNumber: tc.binding},
			}, nil)
			views := BuildCustomerViews([]model.Customer{{ID: "c1", Whatsapp: tc.customer, Grade: "A"}}, rel)
			if views[0].WhatsappPhone != tc.want {
				t.Fatalf("whatsappPhone = %q, want %q", views[0].WhatsappPhone, tc.want)
			}
		})
	}
}

func TestBuildCustomerViewNoActiveDeal(t *testing.T) {
	rel := NewCustomerRelations(nil, nil, []model.Deal{
		{ID: "d1", CustomerID: "c1", Stage: "丢单", Amount: 10},
		{ID: "d2", CustomerID: "c1", Stage: "归档", Amount: 10, ArchivedAt: ptrTime(at(2026, 1, 1, 0))},
	}, nil, nil)
	views := BuildCustomerViews([]model.Customer{{ID: "c1", Grade: "A"}}, rel)
	if views[0].PipelineStage != "暂无活跃商机" {
		t.Fatalf("无活跃商机时应给固定文案，实际 %q", views[0].PipelineStage)
	}
	if views[0].ActiveDealCount != 0 || views[0].PipelineAmount != 0 {
		t.Fatalf("无活跃商机时统计应为 0，实际 count=%d amount=%v", views[0].ActiveDealCount, views[0].PipelineAmount)
	}
}

func TestBuildCustomerViewEmptyRelations(t *testing.T) {
	rel := NewCustomerRelations(nil, nil, nil, nil, nil)
	views := BuildCustomerViews([]model.Customer{{ID: "c1", OwnerID: "u-x", Health: 90}}, rel)
	view := views[0]
	if view.OwnerName != "未分配" {
		t.Fatalf("查不到归属人时应显示「未分配」，实际 %q", view.OwnerName)
	}
	if len(view.Activities) != 0 || view.PendingIntelligenceCount != 0 {
		t.Fatalf("无关联数据时集合应为空")
	}
	if view.LastActivityAt != "" || view.LastWonAt != "" {
		t.Fatalf("无时间时两个时间为空串")
	}
	if view.Grade != "A" || view.LifecycleStatus != "open" {
		t.Fatalf("派生默认值错误: grade=%q lifecycle=%q", view.Grade, view.LifecycleStatus)
	}
}

func TestFormatJSONTime(t *testing.T) {
	shanghai := time.FixedZone("CST", 8*3600)
	got := formatJSONTime(time.Date(2026, 12, 5, 20, 30, 15, 123456789, shanghai))
	// 20:30 CST = 12:30 UTC，毫秒截断。
	if got != "2026-12-05T12:30:15.123Z" {
		t.Fatalf("formatJSONTime = %q", got)
	}
}
