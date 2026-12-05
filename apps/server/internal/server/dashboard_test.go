package server_test

import (
	"net/http"
	"testing"
	"time"

	"example.com/app/internal/model"
)

// TestDashboardSummaryEndpoint 走真实 HTTP 链路验证仪表盘摘要：字段齐全、作用域过滤、派生指标。
//
// 语义对齐 Node reports.ts：管理员看同团队，业务员只看本人；待办则永远只有本人。
func TestDashboardSummaryEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-dash"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}

	if err := app.DB.Create(&model.Customer{
		ID: "cust-1", Company: "客户一", Country: "德国", Contact: "张三",
		OwnerID: userID, TeamID: teamID, Stage: "谈判", Amount: 10000,
		Health: 50, NextReminder: "已逾期 3 天",
	}).Error; err != nil {
		t.Fatalf("写入客户: %v", err)
	}
	if err := app.DB.Create(&model.Deal{
		ID: "deal-1", CustomerID: "cust-1", Title: "大单", Stage: "谈判",
		Amount: 50000, Currency: "USD", OwnerID: userID, TeamID: teamID,
		NextAction: "确认价格", ExpectedCloseAt: "2026-12-05",
	}).Error; err != nil {
		t.Fatalf("写入商机: %v", err)
	}
	if err := app.DB.Create(&model.Todo{
		ID: "todo-1", Title: "跟进大单", Type: "customer", Priority: "high",
		Status: "pending", OwnerID: userID, TeamID: teamID,
		ImpactAmount: func() *float64 { v := 500.0; return &v }(),
		CreatedAt:    time.Now().UTC(),
	}).Error; err != nil {
		t.Fatalf("写入待办: %v", err)
	}
	// 他人待办：不进摘要。
	if err := app.DB.Create(&model.Todo{
		ID: "todo-other", Title: "别人的待办", Type: "customer", Priority: "high",
		Status: "pending", OwnerID: "someone-else", TeamID: teamID,
		CreatedAt: time.Now().UTC(),
	}).Error; err != nil {
		t.Fatalf("写入他人待办: %v", err)
	}
	if err := app.DB.Create(&model.KnowledgeAsset{
		ID: "ka-1", Title: "报价模板", Status: func() *string { v := "draft"; return &v }(),
		OwnerID: userID, TeamID: func() *string { v := teamID; return &v }(),
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}).Error; err != nil {
		t.Fatalf("写入知识库: %v", err)
	}
	if err := app.DB.Create(&model.WecomMessage{
		ID: "msg-1", OwnerID: userID, TeamID: teamID,
		Status: func() *string { v := "pending"; return &v }(), CreatedAt: time.Now().UTC(),
	}).Error; err != nil {
		t.Fatalf("写入企微消息: %v", err)
	}

	status, _, doc := call(t, srv, http.MethodGet, "/api/dashboard/summary", "", token)
	if status != http.StatusOK {
		t.Fatalf("状态码 = %d，响应 %v", status, doc)
	}

	// 顶层形状：前端 refreshAll 逐字段直接渲染，缺一个就报错。
	for _, key := range []string{
		"scope", "scopeLabels", "updatedAt", "periods", "briefing", "metrics",
		"schedule", "quality", "leadFunnel", "pipelineHealth", "todoInsights", "priorityTasks",
	} {
		if _, ok := doc[key]; !ok {
			t.Errorf("响应缺少字段 %s: %v", key, doc)
		}
	}
	if periods, _ := doc["periods"].(map[string]any); len(periods) != 3 {
		t.Errorf("periods 应有 today/week/month 三键，实际 %v", doc["periods"])
	}

	metrics, _ := doc["metrics"].(map[string]any)
	if metrics["customers"] != float64(1) {
		t.Errorf("customers = %v，期望 1", metrics["customers"])
	}
	if metrics["riskCustomers"] != float64(1) {
		t.Errorf("riskCustomers = %v，期望 1", metrics["riskCustomers"])
	}
	if metrics["todos"] != float64(1) || metrics["overdueTodos"] != float64(1) {
		t.Errorf("待办指标应为 1/1，实际 %v/%v", metrics["todos"], metrics["overdueTodos"])
	}
	if metrics["forecastAmount"] != float64(50000) {
		t.Errorf("forecastAmount = %v，期望 50000", metrics["forecastAmount"])
	}
	if metrics["pendingKnowledge"] != float64(1) {
		t.Errorf("pendingKnowledge = %v，期望 1", metrics["pendingKnowledge"])
	}

	tasks, _ := doc["priorityTasks"].([]any)
	if len(tasks) != 1 {
		t.Fatalf("priorityTasks 应有 1 条，实际 %v", doc["priorityTasks"])
	}
	first, _ := tasks[0].(map[string]any)
	if first["customerId"] != "cust-1" || first["badge"] != "逾期" {
		t.Errorf("优先商机字段有误: %v", first)
	}

	stages, _ := doc["pipelineHealth"].([]any)
	if len(stages) != 5 {
		t.Errorf("pipelineHealth 应有 5 个阶段，实际 %v", doc["pipelineHealth"])
	}
	funnel, _ := doc["leadFunnel"].(map[string]any)
	funnelStages, _ := funnel["stages"].([]any)
	if len(funnelStages) != 5 {
		t.Errorf("leadFunnel.stages 应有 5 段，实际 %v", funnel["stages"])
	}

	// 未登录 401。
	status, _, _ = call(t, srv, http.MethodGet, "/api/dashboard/summary", "", "")
	if status != http.StatusUnauthorized {
		t.Errorf("未登录状态码 = %d，期望 401", status)
	}
}

// TestImportExportJobsEndpoint 验证导入导出任务按操作人可见性过滤，且字段映射正确。
func TestImportExportJobsEndpoint(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")

	teamID := "team-jobs"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	rows, state := 12, "done"
	if err := app.DB.Create(&model.ImportExportJob{
		ID: "job-mine", Name: "客户导出", Type: "export", RowsCount: &rows,
		Status: &state, OperatorID: &userID, CreatedAt: func() *string { v := "刚刚"; return &v }(),
	}).Error; err != nil {
		t.Fatalf("写入本人任务: %v", err)
	}
	// 他人任务：操作人与当前身份不同团队，不可见。
	other := "someone-else"
	if err := app.DB.Create(&model.ImportExportJob{
		ID: "job-other", Name: "他人导出", Type: "export", RowsCount: &rows,
		Status: &state, OperatorID: &other, CreatedAt: func() *string { v := "昨天"; return &v }(),
	}).Error; err != nil {
		t.Fatalf("写入他人任务: %v", err)
	}

	status, _, doc := call(t, srv, http.MethodGet, "/api/import-export/jobs", "", token)
	if status != http.StatusOK {
		t.Fatalf("状态码 = %d，响应 %v", status, doc)
	}
	jobs, _ := doc["jobs"].([]any)
	if len(jobs) != 1 {
		t.Fatalf("只应返回本人 1 条任务，实际 %v", doc["jobs"])
	}
	job, _ := jobs[0].(map[string]any)
	if job["id"] != "job-mine" || job["rows"] != float64(12) {
		t.Errorf("字段映射有误: %v", job)
	}
	if job["status"] != "done" || job["createdAt"] != "刚刚" {
		t.Errorf("status/createdAt 映射有误: %v", job)
	}
	if _, ok := job["operatorId"]; ok {
		t.Errorf("operatorId 不应出现在响应里: %v", job)
	}

	// 空表时必须是 []，不能是 null：前端直接 .map。
	app2srv, app2 := newTestApp(t, devConfigYAML(t))
	token2, _ := login(t, app2srv, "admin@example.com", "admin123")
	_ = app2
	status, _, doc = call(t, app2srv, http.MethodGet, "/api/import-export/jobs", "", token2)
	if status != http.StatusOK {
		t.Fatalf("空表状态码 = %d，响应 %v", status, doc)
	}
	if jobs, ok := doc["jobs"].([]any); !ok || len(jobs) != 0 {
		t.Errorf("空表 jobs 应为 []，实际 %v", doc["jobs"])
	}

	status, _, _ = call(t, srv, http.MethodGet, "/api/import-export/jobs", "", "")
	if status != http.StatusUnauthorized {
		t.Errorf("未登录状态码 = %d，期望 401", status)
	}
}
