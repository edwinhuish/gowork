package model

import "time"

// 本文件是审批域（TODO C4）的表模型：表名与列名对齐 Node 参考实现
// iam/approval-service.ts 的 ensureApprovalSchema。approval_tasks 在
// iam_mgmt.go 里原本只有影子列，这里按 Node 正本扩成全列模型。

// ApprovalWorkflowDefinition 映射 approval_workflow_definitions 表：审批流程主档。
// status 取值 draft / active；current_version_id 是已发布版本，draft_version_id 是待发布草稿。
type ApprovalWorkflowDefinition struct {
	ID               string    `gorm:"column:id;primaryKey" json:"id"`
	TenantID         string    `gorm:"column:tenant_id;uniqueIndex:uk_apwf_code,priority:1;index" json:"tenantId"`
	Code             string    `gorm:"column:code;uniqueIndex:uk_apwf_code,priority:2" json:"code"`
	Name             string    `gorm:"column:name" json:"name"`
	BusinessType     string    `gorm:"column:business_type" json:"businessType"`
	Status           string    `gorm:"column:status" json:"status"`
	CurrentVersionID string    `gorm:"column:current_version_id" json:"currentVersionId"`
	DraftVersionID   string    `gorm:"column:draft_version_id" json:"draftVersionId"`
	AllowParallel    bool      `gorm:"column:allow_parallel" json:"allowParallel"`
	Priority         int       `gorm:"column:priority" json:"priority"`
	IsDefault        bool      `gorm:"column:is_default" json:"isDefault"`
	CreatedBy        string    `gorm:"column:created_by" json:"createdBy"`
	UpdatedBy        string    `gorm:"column:updated_by" json:"updatedBy"`
	CreatedAt        time.Time `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt        time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

func (ApprovalWorkflowDefinition) TableName() string { return "approval_workflow_definitions" }

// ApprovalWorkflowVersion 映射 approval_workflow_versions 表：流程的每一个版本。
// snapshot_json 是发布时的图快照（nodes/edges/triggerConfig/formSchema），运行期以它为准。
type ApprovalWorkflowVersion struct {
	ID                string     `gorm:"column:id;primaryKey" json:"id"`
	TenantID          string     `gorm:"column:tenant_id;index" json:"tenantId"`
	DefinitionID      string     `gorm:"column:definition_id;index" json:"definitionId"`
	VersionNo         int        `gorm:"column:version_no" json:"versionNo"`
	TriggerConfigJSON string     `gorm:"column:trigger_config_json" json:"triggerConfig"`
	FormSchemaJSON    string     `gorm:"column:form_schema_json" json:"formSchema"`
	SnapshotJSON      string     `gorm:"column:snapshot_json" json:"snapshot"`
	Status            string     `gorm:"column:status" json:"status"`
	PublishedBy       *string    `gorm:"column:published_by" json:"publishedBy"`
	PublishedAt       *time.Time `gorm:"column:published_at" json:"publishedAt"`
	CreatedAt         time.Time  `gorm:"column:created_at" json:"createdAt"`
}

func (ApprovalWorkflowVersion) TableName() string { return "approval_workflow_versions" }

// ApprovalNode 映射 approval_nodes 表：某个版本下的全部图节点（含 start/end）。
type ApprovalNode struct {
	ID                 string    `gorm:"column:id;primaryKey" json:"id"`
	TenantID           string    `gorm:"column:tenant_id;index" json:"tenantId"`
	WorkflowVersionID  string    `gorm:"column:workflow_version_id;index" json:"workflowVersionId"`
	NodeType           string    `gorm:"column:node_type" json:"nodeType"`
	Name               string    `gorm:"column:name" json:"name"`
	ApproverStrategy   string    `gorm:"column:approver_strategy" json:"approverStrategy"`
	ApproverConfigJSON string    `gorm:"column:approver_config_json" json:"approverConfig"`
	ApprovalMode       string    `gorm:"column:approval_mode" json:"approvalMode"`
	TimeoutConfigJSON  string    `gorm:"column:timeout_config_json" json:"timeoutConfig"`
	SortOrder          int       `gorm:"column:sort_order" json:"sortOrder"`
	CreatedAt          time.Time `gorm:"column:created_at" json:"createdAt"`
}

func (ApprovalNode) TableName() string { return "approval_nodes" }

// ApprovalInstance 映射 approval_instances 表：一次审批申请。
// status 取值 draft / running / approved / rejected / withdrawn / cancelled / failed；
// uk(tenant_id, applicant_membership_id, idempotency_key) 支撑重复提交拦截。
type ApprovalInstance struct {
	ID                    string     `gorm:"column:id;primaryKey" json:"id"`
	TenantID              string     `gorm:"column:tenant_id;index:uk_apins_idem,priority:1;index" json:"tenantId"`
	WorkflowDefinitionID  string     `gorm:"column:workflow_definition_id;index" json:"workflowDefinitionId"`
	WorkflowVersionID     string     `gorm:"column:workflow_version_id" json:"workflowVersionId"`
	BusinessType          string     `gorm:"column:business_type" json:"businessType"`
	BusinessID            string     `gorm:"column:business_id" json:"businessId"`
	ApplicantMembershipID string     `gorm:"column:applicant_membership_id;uniqueIndex:uk_apins_idem,priority:2;index" json:"applicantMembershipId"`
	ApplicantOrgUnitID    *string    `gorm:"column:applicant_org_unit_id" json:"applicantOrgUnitId"`
	Title                 string     `gorm:"column:title" json:"title"`
	Summary               string     `gorm:"column:summary" json:"summary"`
	FormDataJSON          string     `gorm:"column:form_data_json" json:"formData"`
	BusinessSnapshotJSON  string     `gorm:"column:business_snapshot_json" json:"businessSnapshot"`
	Status                string     `gorm:"column:status;index:idx_apins_status,priority:2" json:"status"`
	CurrentNodeIDsJSON    string     `gorm:"column:current_node_ids_json" json:"currentNodeIds"`
	IdempotencyKey        string     `gorm:"column:idempotency_key;uniqueIndex:uk_apins_idem,priority:3" json:"idempotencyKey"`
	VersionNo             int64      `gorm:"column:version_no" json:"versionNo"`
	SubmittedAt           time.Time  `gorm:"column:submitted_at" json:"submittedAt"`
	CompletedAt           *time.Time `gorm:"column:completed_at" json:"completedAt"`
	UpdatedAt             time.Time  `gorm:"column:updated_at;index:idx_apins_status,priority:3" json:"updatedAt"`
	CreatedAt             time.Time  `gorm:"column:created_at" json:"createdAt"`
}

func (ApprovalInstance) TableName() string { return "approval_instances" }

// ApprovalTask 映射 approval_tasks 表：审批任务。
// status 取值 pending / approved / rejected / cancelled；version_no 是乐观锁版本。
type ApprovalTask struct {
	ID                   string     `gorm:"column:id;primaryKey" json:"id"`
	TenantID             string     `gorm:"column:tenant_id;index" json:"tenantId"`
	InstanceID           string     `gorm:"column:instance_id;index" json:"instanceId"`
	NodeID               string     `gorm:"column:node_id" json:"nodeId"`
	AssigneeMembershipID string     `gorm:"column:assignee_membership_id;index" json:"assigneeMembershipId"`
	DelegatedFrom        *string    `gorm:"column:delegated_from" json:"delegatedFrom"`
	Status               string     `gorm:"column:status" json:"status"`
	DueAt                *time.Time `gorm:"column:due_at" json:"dueAt"`
	ActedAt              *time.Time `gorm:"column:acted_at" json:"actedAt"`
	VersionNo            int64      `gorm:"column:version_no" json:"versionNo"`
	CreatedAt            time.Time  `gorm:"column:created_at" json:"createdAt"`
}

func (ApprovalTask) TableName() string { return "approval_tasks" }

// ApprovalAction 映射 approval_actions 表：审批动作留痕（submit/approve/reject/…）。
// uk(tenant_id, instance_id, action_type, idempotency_key) 支撑「请勿重复点击」。
type ApprovalAction struct {
	ID                 string    `gorm:"column:id;primaryKey" json:"id"`
	TenantID           string    `gorm:"column:tenant_id;index" json:"tenantId"`
	InstanceID         string    `gorm:"column:instance_id;index" json:"instanceId"`
	TaskID             *string   `gorm:"column:task_id" json:"taskId"`
	ActionType         string    `gorm:"column:action_type" json:"actionType"`
	ActorMembershipID  string    `gorm:"column:actor_membership_id" json:"actorMembershipId"`
	TargetMembershipID *string   `gorm:"column:target_membership_id" json:"targetMembershipId"`
	CommentText        string    `gorm:"column:comment_text" json:"commentText"`
	IdempotencyKey     string    `gorm:"column:idempotency_key" json:"idempotencyKey"`
	MetadataJSON       string    `gorm:"column:metadata_json" json:"metadata"`
	CreatedAt          time.Time `gorm:"column:created_at" json:"createdAt"`
}

func (ApprovalAction) TableName() string { return "approval_actions" }

// ApprovalOutboxEvent 映射 approval_outbox_events 表：审批完成事件出站表。
// Go 侧只负责在流程通过时写入一条 pending 事件，消费由后续集成完成。
type ApprovalOutboxEvent struct {
	ID            string     `gorm:"column:id;primaryKey" json:"id"`
	TenantID      string     `gorm:"column:tenant_id;index" json:"tenantId"`
	InstanceID    string     `gorm:"column:instance_id;uniqueIndex:uk_apout,priority:1" json:"instanceId"`
	EventType     string     `gorm:"column:event_type;uniqueIndex:uk_apout,priority:2" json:"eventType"`
	AggregateType string     `gorm:"column:aggregate_type" json:"aggregateType"`
	AggregateID   string     `gorm:"column:aggregate_id" json:"aggregateId"`
	PayloadJSON   string     `gorm:"column:payload_json" json:"payload"`
	Status        string     `gorm:"column:status" json:"status"`
	AttemptCount  int        `gorm:"column:attempt_count" json:"attemptCount"`
	AvailableAt   time.Time  `gorm:"column:available_at" json:"availableAt"`
	ProcessedAt   *time.Time `gorm:"column:processed_at" json:"processedAt"`
	LastError     string     `gorm:"column:last_error" json:"lastError"`
	CreatedAt     time.Time  `gorm:"column:created_at" json:"createdAt"`
}

func (ApprovalOutboxEvent) TableName() string { return "approval_outbox_events" }
