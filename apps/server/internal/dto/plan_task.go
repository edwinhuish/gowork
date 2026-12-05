package dto

// PlanTaskResponse 是计划任务列表里的一行，形状对齐 GoodJob 的 PlanTask（前端 models.ts 的 PlanTask）。
//
// 对齐 Node loadPlanTasks 的序列化约定——每个键恒存在，无值用空串兜底：
//   - phase 空 → "计划任务"、category 空 → "客户开发"、priority 空 → "normal"、status 空 → "planned"（见 service）；
//   - dueAt / target / description / customerId / leadId / dealId / completionResult 等字符串列空值为 ""；
//   - completedAt / cancelledAt / rescheduledAt 无值为 ""（Node 的 `|| ""`，不是 null、也不省略）；
//   - createdAt / updatedAt 恒有键。
type PlanTaskResponse struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Phase       string `json:"phase"`
	Category    string `json:"category"`
	Priority    string `json:"priority"`
	Status      string `json:"status"`
	DueAt       string `json:"dueAt"`
	Target      string `json:"target"`
	Description string `json:"description"`

	CustomerID string `json:"customerId"`
	LeadID     string `json:"leadId"`
	DealID     string `json:"dealId"`

	CompletionResult   string `json:"completionResult"`
	CompletedAt        string `json:"completedAt"`
	CancellationReason string `json:"cancellationReason"`
	CancelledAt        string `json:"cancelledAt"`
	RescheduledFrom    string `json:"rescheduledFrom"`
	RescheduledAt      string `json:"rescheduledAt"`
	RescheduleReason   string `json:"rescheduleReason"`

	OwnerID   string `json:"ownerId"`
	TeamID    string `json:"teamId"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

// PlanTaskListResponse 是 GET /api/plan-tasks 的响应体：{tasks: [...]}。
type PlanTaskListResponse struct {
	Tasks []PlanTaskResponse `json:"tasks"`
}
