package dto

import "regexp"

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

// ---- 写端点入参与响应（契约 6e.1，Node routes/workspace.ts:80-139、609-755）----

// planTaskPriorityEnum / planTaskStatusEnum 是 priority / status 的合法值集合
// （Node z.enum；status 是执行态 planned|active，完成/取消走专用端点，终态 done|cancelled）。
var planTaskPriorityEnum = map[string]bool{"high": true, "medium": true, "normal": true}
var planTaskStatusEnum = map[string]bool{"planned": true, "active": true, "done": true, "cancelled": true}

// ValidatePlanTaskPriority 校验计划任务优先级。
func ValidatePlanTaskPriority(p string) bool { return planTaskPriorityEnum[p] }

// ValidatePlanTaskStatus 校验计划任务执行态。
func ValidatePlanTaskStatus(s string) bool { return planTaskStatusEnum[s] }

// planTaskDueAtRE 匹配 Node 的 planTaskDueAtSchema：可选，非空时必须是
// 「YYYY-MM-DDTHH:mm」（无秒无时区）。
var planTaskDueAtRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$`)

// ValidatePlanTaskDueAt 校验计划时间格式。
func ValidatePlanTaskDueAt(v string) bool { return v == "" || planTaskDueAtRE.MatchString(v) }

// PlanTaskCreateRequest 是 POST /api/plan-tasks 的入参，对齐 Node planTaskSchema
// （workspace.ts:85-97）：title 必填；phase/category 缺省「计划任务/客户开发」；
// priority 缺省 normal；status ∈ planned|active 缺省 planned；dueAt 可选且格式
// 「YYYY-MM-DDTHH:mm」；customerId/leadId/dealId 引用校验在 service 层。
type PlanTaskCreateRequest struct {
	Title       string  `json:"title" binding:"required,min=1"`
	Phase       *string `json:"phase,omitempty" binding:"omitempty,min=1"`
	Category    *string `json:"category,omitempty" binding:"omitempty,min=1"`
	Priority    *string `json:"priority,omitempty" binding:"omitempty,min=1"`
	Status      *string `json:"status,omitempty" binding:"omitempty,min=1"`
	DueAt       *string `json:"dueAt,omitempty"`
	Target      *string `json:"target,omitempty"`
	Description *string `json:"description,omitempty"`
	CustomerID  *string `json:"customerId,omitempty"`
	LeadID      *string `json:"leadId,omitempty"`
	DealID      *string `json:"dealId,omitempty"`
}

// PlanTaskUpdateRequest 是 PATCH /api/plan-tasks/{id} 的入参，与创建同形状但
// 全字段可选（Node planTaskSchema.partial()）。
type PlanTaskUpdateRequest struct {
	Title       *string `json:"title,omitempty" binding:"omitempty,min=1"`
	Phase       *string `json:"phase,omitempty" binding:"omitempty,min=1"`
	Category    *string `json:"category,omitempty" binding:"omitempty,min=1"`
	Priority    *string `json:"priority,omitempty" binding:"omitempty,min=1"`
	Status      *string `json:"status,omitempty" binding:"omitempty,min=1"`
	DueAt       *string `json:"dueAt,omitempty"`
	Target      *string `json:"target,omitempty"`
	Description *string `json:"description,omitempty"`
	CustomerID  *string `json:"customerId,omitempty"`
	LeadID      *string `json:"leadId,omitempty"`
	DealID      *string `json:"dealId,omitempty"`
}

// PlanTaskCompleteRequest 是 POST /api/plan-tasks/{id}/complete 的入参（Node L668）。
type PlanTaskCompleteRequest struct {
	Result string `json:"result" binding:"required,min=1,max=2000"`
}

// PlanTaskCancelRequest 是 POST /api/plan-tasks/{id}/cancel 的入参（Node L693）。
type PlanTaskCancelRequest struct {
	Reason string `json:"reason" binding:"required,min=1,max=1000"`
}

// PlanTaskRescheduleRequest 是 POST /api/plan-tasks/{id}/reschedule 的入参（Node L718）：
// dueAt 必填且格式合法（refine(Boolean)——空串也 400）；reason 缺省 ""，max 500。
type PlanTaskRescheduleRequest struct {
	DueAt  string `json:"dueAt" binding:"required,min=1"`
	Reason string `json:"reason"`
}

// PlanTaskCreateResponse 是 POST /api/plan-tasks 的响应体。
type PlanTaskCreateResponse struct {
	Task PlanTaskResponse `json:"task"`
}

// PlanTaskUpdateResponse 是 PATCH /api/plan-tasks/{id} 的响应体。
type PlanTaskUpdateResponse struct {
	Task PlanTaskResponse `json:"task"`
}

// PlanTaskDeleteResponse 是 DELETE /api/plan-tasks/{id} 的响应体。
type PlanTaskDeleteResponse struct {
	OK bool   `json:"ok"`
	ID string `json:"id"`
}
