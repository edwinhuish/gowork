package dto

// TodoResponse 是待办列表里的一行，形状对齐 GoodJob 的 Todo（前端 models.ts 的 Todo）。
//
// Node 的 GET /api/todos 直接原样返回整条 Todo（loadTodos），不做字段裁剪、不补姓名。
// 序列化约定必须与 Node 一致：
//   - status / pinState / sortOrder / snoozeCount 恒有值（Node 读库逐列兜底）；
//   - 字符串外键（customerId 等）空串在 Node 里是 undefined，这里用 omitempty；
//   - historyAt / completedAt / cancelledAt 为空时不出现该键；
//   - impactAmount 为 NULL 时不出现该键；
//   - 必填字符串列（title/type/priority/related 等）空串照常输出。
type TodoResponse struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Type     string `json:"type"`
	Priority string `json:"priority"`

	Status    string `json:"status"`
	PinState  string `json:"pinState"`
	SortOrder int    `json:"sortOrder"`

	DueAt   string `json:"dueAt"`
	OwnerID string `json:"ownerId"`
	TeamID  string `json:"teamId"`
	Related string `json:"related"`
	Done    bool   `json:"done"`

	ImpactAmount *float64 `json:"impactAmount,omitempty"`

	CreatedAt string  `json:"createdAt"`
	HistoryAt *string `json:"historyAt,omitempty"`

	CustomerID          string `json:"customerId,omitempty"`
	DealID              string `json:"dealId,omitempty"`
	ReminderRuleID      string `json:"reminderRuleId,omitempty"`
	TriggerKey          string `json:"triggerKey,omitempty"`
	SnoozedFrom         string `json:"snoozedFrom,omitempty"`
	SnoozeReason        string `json:"snoozeReason,omitempty"`
	SnoozeCount         int    `json:"snoozeCount"`
	SnoozedBy           string `json:"snoozedBy,omitempty"`
	CompletedBy         string `json:"completedBy,omitempty"`
	CompletionResult    string `json:"completionResult,omitempty"`
	LeadID              string `json:"leadId,omitempty"`
	ProspectCandidateID string `json:"prospectCandidateId,omitempty"`
	TenantProspectID    string `json:"tenantProspectId,omitempty"`
	OutreachChannel     string `json:"outreachChannel,omitempty"`
	TouchpointID        string `json:"touchpointId,omitempty"`
	CancellationReason  string `json:"cancellationReason,omitempty"`

	CompletedAt *string `json:"completedAt,omitempty"`
	CancelledAt *string `json:"cancelledAt,omitempty"`
}

// TodoListResponse 是 GET /api/todos 的响应体：{todos: [...]}。
type TodoListResponse struct {
	Todos []TodoResponse `json:"todos"`
}

// ---- 写端点入参与响应（契约 6c.1，Node routes/workspace.ts:563-989）----

// todoTypeEnum / todoPriorityEnum 是 type / priority 的合法值集合（Node z.enum）。
// 空 type / priority 走缺省值（other / normal），所以绑定标签用 omitempty。
var todoTypeEnum = map[string]bool{
	"customer": true, "knowledge": true, "exam": true, "ocr": true, "other": true,
}

var todoPriorityEnum = map[string]bool{"high": true, "medium": true, "normal": true}

// ValidateTodoType 校验待办类型（service 层调用；空值在 service 里补缺省）。
func ValidateTodoType(t string) bool { return todoTypeEnum[t] }

// ValidateTodoPriority 校验待办优先级。
func ValidateTodoPriority(p string) bool { return todoPriorityEnum[p] }

// TodoCreateRequest 是 POST /api/todos 的入参，对齐 Node 的 createTodoBodySchema：
// title 必填；type/priority 缺省 other/normal；dueAt/related 缺省 ""；
// triggerKey 幂等键 1..256 可选。
type TodoCreateRequest struct {
	Title      string  `json:"title" binding:"required,min=1"`
	Type       string  `json:"type,omitempty" binding:"omitempty,min=1"`
	Priority   string  `json:"priority,omitempty" binding:"omitempty,min=1"`
	DueAt      *string `json:"dueAt,omitempty"`
	Related    *string `json:"related,omitempty"`
	CustomerID *string `json:"customerId,omitempty"`
	TriggerKey *string `json:"triggerKey,omitempty" binding:"omitempty,min=1,max=256"`
}

// TodoUpdateRequest 是 PATCH /api/todos/{id} 的入参，全字段可选（指针/nil 区分未传）。
// 与 Node 一致：done 是 *bool（false 也是有效输入）；status ∈ pending|in_progress；
// pinState ∈ top|bottom|""；snoozeReason/completionResult trim 后 max 255。
type TodoUpdateRequest struct {
	Title            *string `json:"title,omitempty" binding:"omitempty,min=1"`
	Type             *string `json:"type,omitempty" binding:"omitempty,min=1"`
	Priority         *string `json:"priority,omitempty" binding:"omitempty,min=1"`
	DueAt            *string `json:"dueAt,omitempty"`
	Related          *string `json:"related,omitempty"`
	Done             *bool   `json:"done,omitempty"`
	Status           *string `json:"status,omitempty" binding:"omitempty,min=1"`
	PinState         *string `json:"pinState,omitempty"`
	SortOrder        *int    `json:"sortOrder,omitempty"`
	HistoryAt        *string `json:"historyAt,omitempty"`
	SnoozeReason     *string `json:"snoozeReason,omitempty"`
	CompletionResult *string `json:"completionResult,omitempty"`
}

// TodoCompleteRequest 是 POST /api/todos/{id}/complete 的入参。
type TodoCompleteRequest struct {
	CompletionResult *string `json:"completionResult,omitempty"`
}

// TodoReorderRequest 是 POST /api/todos/reorder 的入参，对齐 Node：
// ids 至少 1 个；mode 缺省 manual；targetId 仅 top/bottom 时有意义。
type TodoReorderRequest struct {
	IDs      []string `json:"ids" binding:"required,min=1,dive,min=1"`
	Mode     *string  `json:"mode,omitempty" binding:"omitempty,min=1"`
	TargetID *string  `json:"targetId,omitempty"`
}

// TodoCreateResponse 是 POST /api/todos 的响应体。triggerKey 命中已有待办时
// Deduplicated 为 true 且 Todo 是已有那条（Node 同形状）。
type TodoCreateResponse struct {
	Todo         TodoResponse `json:"todo"`
	Deduplicated bool         `json:"deduplicated,omitempty"`
}

// TodoUpdateResponse 是 PATCH /api/todos/{id} 的响应体。
type TodoUpdateResponse struct {
	Todo TodoResponse `json:"todo"`
}

// TodoArchiveDueResponse 是 POST /api/todos/archive-due 的响应体：
// Archived 是本次归档的整条待办（Node 返回数组而非计数）。
type TodoArchiveDueResponse struct {
	Archived []TodoResponse `json:"archived"`
}

// TodoReorderResponse 是 POST /api/todos/reorder 的响应体。
type TodoReorderResponse struct {
	Todos []TodoResponse `json:"todos"`
}

// TodoDeleteResponse 是 DELETE /api/todos/{id} 的响应体。
type TodoDeleteResponse struct {
	OK bool   `json:"ok"`
	ID string `json:"id"`
}
