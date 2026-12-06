package dto

import "encoding/json"

// 本文件是审批域（TODO C4）的对外形状，对齐 Node 参考实现
// iam/approval-service.ts 与 routes/iam.ts 的审批段：
// workflow / instance / task 的返回体是裸 JSON（无 IAM mutation 信封）。

// ---- 工作流请求 ----

// ApprovalWorkflowRequest 是创建 / 更新审批流程的入参（Node 的
// approvalWorkflowInputSchema：PUT 全量替换，POST 创建草稿）。
type ApprovalWorkflowRequest struct {
	Code          string                   `json:"code"`
	Name          string                   `json:"name"`
	BusinessType  string                   `json:"businessType"`
	AllowParallel bool                     `json:"allowParallel"`
	TriggerConfig json.RawMessage          `json:"triggerConfig"`
	FormSchema    json.RawMessage          `json:"formSchema"`
	Priority      int                      `json:"priority"`
	IsDefault     bool                     `json:"isDefault"`
	Nodes         []ApprovalGraphNodeInput `json:"nodes"`
	Edges         []ApprovalGraphEdgeInput `json:"edges"`
}

// ApprovalGraphNodeInput 是流程图节点入参。
type ApprovalGraphNodeInput struct {
	ID               string          `json:"id"`
	Type             string          `json:"type"`
	Name             string          `json:"name"`
	PositionX        float64         `json:"x"`
	PositionY        float64         `json:"y"`
	ApproverStrategy string          `json:"approverStrategy"`
	ApproverConfig   json.RawMessage `json:"approverConfig"`
	ApprovalMode     string          `json:"approvalMode"`
	Config           json.RawMessage `json:"config"`
	SortOrder        *int            `json:"sortOrder"`
}

// ApprovalGraphEdgeInput 是流程图连线入参（condition 承载条件分支）。
type ApprovalGraphEdgeInput struct {
	ID        string                  `json:"id"`
	Source    string                  `json:"source"`
	Target    string                  `json:"target"`
	Label     string                  `json:"label"`
	Priority  int                     `json:"priority"`
	Condition *ApprovalConditionInput `json:"condition"`
}

// ApprovalConditionInput 是连线 / 触发条件：field + operator(+value)。
type ApprovalConditionInput struct {
	Field    string          `json:"field"`
	Operator string          `json:"operator"`
	Value    json.RawMessage `json:"value"`
}

// ApprovalResolveRequest 是 POST /api/v1/approval-workflows/resolve 的入参。
type ApprovalResolveRequest struct {
	BusinessType string          `json:"businessType"`
	Context      json.RawMessage `json:"context"`
}

// ApprovalActionRequest 是审批动作的公共入参（Node 的 approvalActionSchema）。
type ApprovalActionRequest struct {
	Version        int    `json:"version"`
	Comment        string `json:"comment"`
	IdempotencyKey string `json:"idempotencyKey"`
}

// ApprovalTaskActionRequest 是转办 / 加签：动作入参 + 接收成员。
type ApprovalTaskActionRequest struct {
	ApprovalActionRequest
	MembershipID string `json:"membershipId"`
}

// ApprovalInstanceCreateRequest 是发起审批的入参。
type ApprovalInstanceCreateRequest struct {
	WorkflowID       string          `json:"workflowId"`
	BusinessType     string          `json:"businessType"`
	BusinessID       string          `json:"businessId"`
	Title            string          `json:"title"`
	Summary          string          `json:"summary"`
	FormData         json.RawMessage `json:"formData"`
	BusinessSnapshot json.RawMessage `json:"businessSnapshot"`
	Comment          string          `json:"comment"`
	IdempotencyKey   string          `json:"idempotencyKey"`
}

// ---- 工作流响应 ----

// ApprovalWorkflow 是流程详情 / 列表元素的返回体（Node 的 publicWorkflow）。
type ApprovalWorkflow struct {
	ID               string          `json:"id"`
	Code             string          `json:"code"`
	Name             string          `json:"name"`
	BusinessType     string          `json:"businessType"`
	Status           string          `json:"status"`
	CurrentVersionID string          `json:"currentVersionId"`
	DraftVersionID   string          `json:"draftVersionId"`
	VersionNo        int             `json:"versionNo"`
	NodeCount        int             `json:"nodeCount"`
	AllowParallel    bool            `json:"allowParallel"`
	CreatedAt        string          `json:"createdAt"`
	UpdatedAt        string          `json:"updatedAt"`
	Priority         int             `json:"priority"`
	IsDefault        bool            `json:"isDefault"`
	TriggerConfig    json.RawMessage `json:"triggerConfig"`
	FormSchema       json.RawMessage `json:"formSchema"`
	Nodes            []ApprovalNode  `json:"nodes"`
	Edges            []ApprovalEdge  `json:"edges"`
}

// ApprovalNode 是流程图节点的返回体。
type ApprovalNode struct {
	ID               string             `json:"id"`
	Type             string             `json:"type"`
	Name             string             `json:"name"`
	Position         map[string]float64 `json:"position"`
	ApproverStrategy string             `json:"approverStrategy"`
	ApproverConfig   json.RawMessage    `json:"approverConfig"`
	ApprovalMode     string             `json:"approvalMode"`
	Config           json.RawMessage    `json:"config"`
	SortOrder        int                `json:"sortOrder"`
}

// ApprovalEdge 是流程图连线的返回体。
type ApprovalEdge struct {
	ID        string                `json:"id"`
	Source    string                `json:"source"`
	Target    string                `json:"target"`
	Label     string                `json:"label"`
	Priority  int                   `json:"priority"`
	Condition *ApprovalConditionOut `json:"condition"`
}

// ApprovalConditionOut 是连线条件的返回体。
type ApprovalConditionOut struct {
	Field    string          `json:"field"`
	Operator string          `json:"operator"`
	Value    json.RawMessage `json:"value,omitempty"`
}

// ApprovalWorkflowListResponse 是 GET /api/v1/approval-workflows 的响应体。
type ApprovalWorkflowListResponse struct {
	Workflows []ApprovalWorkflow `json:"workflows"`
}

// ApprovalWorkflowResponse 是单条流程端点的响应体。
type ApprovalWorkflowResponse struct {
	Workflow ApprovalWorkflow `json:"workflow"`
}

// ApprovalValidateResponse 是 POST …/validate 的响应体。
type ApprovalValidateResponse struct {
	Valid    bool             `json:"valid"`
	Issues   []string         `json:"issues"`
	Workflow ApprovalWorkflow `json:"workflow"`
}

// ApprovalResolveResponse 是 POST …/resolve 的响应体。
type ApprovalResolveResponse struct {
	Matched  bool              `json:"matched"`
	Workflow *ApprovalWorkflow `json:"workflow"`
}

// ---- 实例响应 ----

// ApprovalInstance 是审批实例的返回体（Node 的 publicInstance）。
type ApprovalInstance struct {
	ID                    string   `json:"id"`
	WorkflowID            string   `json:"workflowId"`
	WorkflowName          string   `json:"workflowName"`
	BusinessType          string   `json:"businessType"`
	BusinessID            string   `json:"businessId"`
	Title                 string   `json:"title"`
	Summary               string   `json:"summary"`
	Status                string   `json:"status"`
	Version               int64    `json:"version"`
	ApplicantName         string   `json:"applicantName"`
	ApplicantMembershipID string   `json:"applicantMembershipId"`
	CurrentNodeIDs        []string `json:"currentNodeIds"`
	SubmittedAt           string   `json:"submittedAt"`
	CompletedAt           string   `json:"completedAt"`
	UpdatedAt             string   `json:"updatedAt"`
}

// ApprovalTask 是审批任务的返回体（getInstance / listTasks 共用）。
type ApprovalTask struct {
	ID                   string `json:"id"`
	InstanceID           string `json:"instanceId"`
	NodeID               string `json:"nodeId"`
	NodeName             string `json:"nodeName"`
	AssigneeMembershipID string `json:"assigneeMembershipId"`
	AssigneeName         string `json:"assigneeName"`
	DelegatedFrom        string `json:"delegatedFrom"`
	Status               string `json:"status"`
	Title                string `json:"title"`
	Summary              string `json:"summary"`
	BusinessType         string `json:"businessType"`
	BusinessID           string `json:"businessId"`
	ApplicantName        string `json:"applicantName"`
	Version              int64  `json:"versionNo"`
	CreatedAt            string `json:"createdAt"`
	ActedAt              string `json:"actedAt"`
}

// ApprovalAction 是审批动作留痕的返回体。
type ApprovalAction struct {
	ID                 string `json:"id"`
	InstanceID         string `json:"instanceId"`
	TaskID             string `json:"taskId"`
	ActionType         string `json:"actionType"`
	ActorMembershipID  string `json:"actorMembershipId"`
	ActorName          string `json:"actorName"`
	TargetMembershipID string `json:"targetMembershipId"`
	CommentText        string `json:"commentText"`
	IdempotencyKey     string `json:"idempotencyKey"`
	CreatedAt          string `json:"createdAt"`
}

// ApprovalInstanceResponse 是 GET /api/v1/approval-instances/{id} 及
// 发起 / 撤回 / 审批后的响应体。
type ApprovalInstanceResponse struct {
	Instance ApprovalInstance `json:"instance"`
	Tasks    []ApprovalTask   `json:"tasks"`
	Actions  []ApprovalAction `json:"actions"`
}

// ApprovalInstanceListResponse 是 GET /api/v1/approval-instances 的响应体。
type ApprovalInstanceListResponse struct {
	Instances []ApprovalInstance `json:"instances"`
}

// ApprovalTaskListResponse 是 GET /api/v1/approval-tasks 的响应体。
type ApprovalTaskListResponse struct {
	Tasks []ApprovalTask `json:"tasks"`
}

// ApprovalOKResponse 是催办 / 转办 / 加签 / 评论的响应体。
type ApprovalOKResponse struct {
	OK bool `json:"ok"`
}
