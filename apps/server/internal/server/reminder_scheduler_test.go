package server_test

import (
	"testing"
	"time"

	"example.com/app/internal/infra/scheduler"
	"example.com/app/internal/model"
	"example.com/app/internal/repository"
	"example.com/app/internal/service"
)

// TestReminderRuleSchedulerCreatesTodo 端到端验证提醒规则调度器（TODO D6）：
// 库里造一条已启用的 inactive_customer 规则 + 一个从未跟进过的客户，
// 调度器短间隔触发后应自动生成站内待办（对齐 Node startReminderRuleScheduler）。
func TestReminderRuleSchedulerCreatesTodo(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")
	_ = token

	teamID := "team-sched"
	customer := &model.Customer{
		ID: "c_sched", Company: "调度测试公司", OwnerID: userID, TeamID: teamID,
		Stage: "初步接触", Health: 50, Amount: 1000,
	}
	if err := app.DB.Create(customer).Error; err != nil {
		t.Fatalf("造客户: %v", err)
	}
	rule := &model.Reminder{
		ID: "r_sched", Title: "调度规则", OwnerID: userID, TeamID: teamID,
		Enabled:      schedIntPtr(1),
		RuleType:     schedStrPtr("inactive_customer"),
		DaysCount:    intPtr(0),
		TimeUnit:     schedStrPtr("day"),
		GenerateTodo: schedIntPtr(1),
		Priority:     schedStrPtr("medium"),
	}
	if err := app.DB.Create(rule).Error; err != nil {
		t.Fatalf("造规则: %v", err)
	}

	// 用与生产一致的装配方式构造写服务（repo + txs），再注册到调度器。
	write := service.NewReminderWriteService(
		service.NewReminderService(repository.NewReminderRepository(app.DB)),
		repository.NewCustomerRepository(app.DB),
		repository.NewDealRepository(app.DB),
		repository.NewTodoRepository(app.DB),
		repository.NewTxManager(app.DB),
		nil,
	)
	s := scheduler.New(nil)
	s.Register(service.ReminderRuleTask(write, 20*time.Millisecond))
	s.Start()
	t.Cleanup(s.Stop)

	// 等待待办出现：从未跟进过的客户视为已逾期，首轮就该命中。
	var todos []model.Todo
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if err := app.DB.Where("trigger_key LIKE ?", "r_sched:%").Find(&todos).Error; err != nil {
			t.Fatalf("查待办: %v", err)
		}
		if len(todos) > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(todos) == 0 {
		t.Fatal("调度器未生成待办")
	}
	if todos[0].TriggerKey != "r_sched:c_sched:never:0day" {
		t.Fatalf("trigger_key = %q，期望规则前缀 + never 键", todos[0].TriggerKey)
	}

	var updated model.Reminder
	if err := app.DB.First(&updated, "id = ?", rule.ID).Error; err != nil {
		t.Fatalf("查规则: %v", err)
	}
	if updated.LastMatchedCount != 1 || updated.LastCreatedCount != 1 {
		t.Fatalf("规则统计未回写 matched=%d created=%d", updated.LastMatchedCount, updated.LastCreatedCount)
	}
}

func schedIntPtr(v int) *int       { return &v }
func schedStrPtr(v string) *string { return &v }
