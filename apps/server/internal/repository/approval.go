package repository

import (
	"context"
	"time"

	"gorm.io/gorm"

	"example.com/app/internal/model"
)

// ApprovalRepository 是审批域（TODO C4）的数据访问接口。
// 全部写路径都要求在事务里调用（service 通过 TxManager 开启）。
type ApprovalRepository interface {
	// ---- 工作流 ----
	ListWorkflowDefinitions(ctx context.Context, tenantID string) ([]model.ApprovalWorkflowDefinition, error)
	FindWorkflowDefinition(ctx context.Context, tenantID, workflowID string) (*model.ApprovalWorkflowDefinition, error)
	FindWorkflowDefinitionByCode(ctx context.Context, tenantID, code string) (*model.ApprovalWorkflowDefinition, error)
	FindWorkflowVersion(ctx context.Context, tenantID, versionID string) (*model.ApprovalWorkflowVersion, error)
	MaxWorkflowVersionNo(ctx context.Context, tenantID, definitionID string) (int, error)
	ListWorkflowNodes(ctx context.Context, tenantID, versionID string) ([]model.ApprovalNode, error)
	// ListActiveWorkflowDefinitions 取 status='active' 的流程定义（resolve 用）。
	ListActiveWorkflowDefinitions(ctx context.Context, tenantID string) ([]model.ApprovalWorkflowDefinition, error)
	// ListDefaultWorkflowDefinitions 取 is_default=1 的流程定义（resolve 的 default 池）。
	ListDefaultWorkflowDefinitions(ctx context.Context, tenantID string) ([]model.ApprovalWorkflowDefinition, error)
	// ClearDefaultWorkflows 清掉同 businessType 的其它默认流程。
	ClearDefaultWorkflows(ctx context.Context, tenantID, businessType, keepID string) error
	CreateWorkflowDefinition(ctx context.Context, d *model.ApprovalWorkflowDefinition) error
	UpdateWorkflowDefinition(ctx context.Context, tenantID, workflowID string, cols map[string]any) error
	CreateWorkflowVersion(ctx context.Context, v *model.ApprovalWorkflowVersion) error
	// UpdateWorkflowVersionDraft 更新草稿版本的配置与快照。
	UpdateWorkflowVersionDraft(ctx context.Context, tenantID, versionID, triggerConfig, formSchema, snapshot string) error
	// PublishWorkflowVersion 把版本置 published 并写发布人 / 时间。
	PublishWorkflowVersion(ctx context.Context, tenantID, versionID string, publishedBy *string, publishedAt *time.Time) error
	ReplaceWorkflowNodes(ctx context.Context, tenantID, versionID string, nodes []model.ApprovalNode) error
	DeleteWorkflowNodes(ctx context.Context, tenantID, versionID string) error

	// ---- 成员 ----
	ListTenantMemberships(ctx context.Context, tenantID string) ([]model.TenantMembership, error)
	FindMembershipActive(ctx context.Context, tenantID, userID string) (*model.TenantMembership, error)
	FindMembershipByID(ctx context.Context, tenantID, membershipID string) (*model.TenantMembership, error)
	FindUserByID(ctx context.Context, userID string) (*model.User, error)
	// FindOrgLeader 取某组织节点的 leader（is_leader=TRUE），供 requester_manager。
	FindOrgLeader(ctx context.Context, tenantID, orgUnitID string) (*model.OrganizationMembership, error)
	// ListMembershipsForRoleCode 取挂在某角色码下的 active 成员身份（role_in_tenant）。
	ListMembershipsForRoleCode(ctx context.Context, tenantID, roleCode string) ([]string, error)

	// ---- 实例 ----
	ListInstancesVisible(ctx context.Context, tenantID, membershipID string, limit int) ([]model.ApprovalInstance, error)
	FindInstance(ctx context.Context, tenantID, instanceID string) (*model.ApprovalInstance, error)
	FindInstanceByIdempotency(ctx context.Context, tenantID, membershipID, key string) (*model.ApprovalInstance, error)
	ListInstanceTasks(ctx context.Context, tenantID, instanceID string) ([]model.ApprovalTask, error)
	ListInstanceActions(ctx context.Context, tenantID, instanceID string) ([]model.ApprovalAction, error)
	ListTasksForAssignee(ctx context.Context, tenantID, membershipID string, limit int) ([]model.ApprovalTask, error)
	CreateInstance(ctx context.Context, i *model.ApprovalInstance) error
	UpdateInstance(ctx context.Context, tenantID, instanceID string, cols map[string]any) (int64, error)
	// WithdrawInstance 对齐 Node 的撤回 UPDATE（applicant + running 双条件）。
	WithdrawInstance(ctx context.Context, tenantID, instanceID, membershipID string, now time.Time) (int64, error)
	CancelPendingTasks(ctx context.Context, tenantID, instanceID string, now time.Time) (int64, error)
	// CancelOtherPendingTasks 取消同节点其它 pending 任务（single/any 模式通过后）。
	CancelOtherPendingTasks(ctx context.Context, tenantID, instanceID, nodeID, keepTaskID string) (int64, error)

	// ---- 任务 ----
	FindTask(ctx context.Context, tenantID, taskID string) (*model.ApprovalTask, error)
	CreateTask(ctx context.Context, t *model.ApprovalTask) error
	UpdateTask(ctx context.Context, tenantID, taskID string, cols map[string]any) (int64, error)
	// TransferTask 对齐 Node 的转办 UPDATE（assignee + pending 双条件 + version）。
	TransferTask(ctx context.Context, tenantID, taskID, fromAssignee, toAssignee string, version int64, now time.Time) (int64, error)

	// ---- 动作与出站 ----
	CreateAction(ctx context.Context, a *model.ApprovalAction) error
	CreateOutboxEvent(ctx context.Context, e *model.ApprovalOutboxEvent) error
}

type approvalRepository struct {
	db *gorm.DB
}

// NewApprovalRepository 构造审批域仓储。
func NewApprovalRepository(db *gorm.DB) ApprovalRepository {
	return &approvalRepository{db: db}
}

func (r *approvalRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

// ---- 工作流 ----

func (r *approvalRepository) ListWorkflowDefinitions(ctx context.Context, tenantID string) ([]model.ApprovalWorkflowDefinition, error) {
	var list []model.ApprovalWorkflowDefinition
	err := r.conn(ctx).
		Where("tenant_id = ?", tenantID).
		Order("created_at DESC").
		Find(&list).Error
	return list, err
}

func (r *approvalRepository) FindWorkflowDefinition(ctx context.Context, tenantID, workflowID string) (*model.ApprovalWorkflowDefinition, error) {
	var d model.ApprovalWorkflowDefinition
	err := r.conn(ctx).Where("tenant_id = ? AND id = ?", tenantID, workflowID).Take(&d).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &d, nil
}

func (r *approvalRepository) FindWorkflowDefinitionByCode(ctx context.Context, tenantID, code string) (*model.ApprovalWorkflowDefinition, error) {
	var d model.ApprovalWorkflowDefinition
	err := r.conn(ctx).Where("tenant_id = ? AND code = ?", tenantID, code).Take(&d).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &d, nil
}

func (r *approvalRepository) FindWorkflowVersion(ctx context.Context, tenantID, versionID string) (*model.ApprovalWorkflowVersion, error) {
	var v model.ApprovalWorkflowVersion
	err := r.conn(ctx).Where("tenant_id = ? AND id = ?", tenantID, versionID).Take(&v).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &v, nil
}

func (r *approvalRepository) MaxWorkflowVersionNo(ctx context.Context, tenantID, definitionID string) (int, error) {
	var maxNo any
	err := r.conn(ctx).Model(&model.ApprovalWorkflowVersion{}).
		Select("MAX(version_no)").
		Where("tenant_id = ? AND definition_id = ?", tenantID, definitionID).
		Scan(&maxNo).Error
	if err != nil {
		return 0, err
	}
	if n, ok := maxNo.(int); ok {
		return n, nil
	}
	if n, ok := maxNo.(int64); ok {
		return int(n), nil
	}
	return 0, nil
}

func (r *approvalRepository) ListWorkflowNodes(ctx context.Context, tenantID, versionID string) ([]model.ApprovalNode, error) {
	var list []model.ApprovalNode
	err := r.conn(ctx).
		Where("tenant_id = ? AND workflow_version_id = ?", tenantID, versionID).
		Order("sort_order, created_at").
		Find(&list).Error
	return list, err
}

func (r *approvalRepository) ListActiveWorkflowDefinitions(ctx context.Context, tenantID string) ([]model.ApprovalWorkflowDefinition, error) {
	var list []model.ApprovalWorkflowDefinition
	err := r.conn(ctx).
		Where("tenant_id = ? AND status = ?", tenantID, "active").
		Order("priority ASC").
		Find(&list).Error
	return list, err
}

func (r *approvalRepository) ListDefaultWorkflowDefinitions(ctx context.Context, tenantID string) ([]model.ApprovalWorkflowDefinition, error) {
	var list []model.ApprovalWorkflowDefinition
	err := r.conn(ctx).
		Where("tenant_id = ? AND status = ? AND is_default = ?", tenantID, "active", true).
		Order("priority ASC").
		Find(&list).Error
	return list, err
}

func (r *approvalRepository) ClearDefaultWorkflows(ctx context.Context, tenantID, businessType, keepID string) error {
	return r.conn(ctx).Model(&model.ApprovalWorkflowDefinition{}).
		Where("tenant_id = ? AND business_type = ? AND id <> ?", tenantID, businessType, keepID).
		Update("is_default", false).Error
}

func (r *approvalRepository) CreateWorkflowDefinition(ctx context.Context, d *model.ApprovalWorkflowDefinition) error {
	return r.conn(ctx).Create(d).Error
}

func (r *approvalRepository) UpdateWorkflowDefinition(ctx context.Context, tenantID, workflowID string, cols map[string]any) error {
	return r.conn(ctx).Model(&model.ApprovalWorkflowDefinition{}).
		Where("tenant_id = ? AND id = ?", tenantID, workflowID).
		Updates(cols).Error
}

func (r *approvalRepository) CreateWorkflowVersion(ctx context.Context, v *model.ApprovalWorkflowVersion) error {
	return r.conn(ctx).Create(v).Error
}

func (r *approvalRepository) UpdateWorkflowVersionDraft(ctx context.Context, tenantID, versionID, triggerConfig, formSchema, snapshot string) error {
	return r.conn(ctx).Model(&model.ApprovalWorkflowVersion{}).
		Where("tenant_id = ? AND id = ?", tenantID, versionID).
		Updates(map[string]any{
			"trigger_config_json": triggerConfig,
			"form_schema_json":    formSchema,
			"snapshot_json":       snapshot,
		}).Error
}

func (r *approvalRepository) PublishWorkflowVersion(ctx context.Context, tenantID, versionID string, publishedBy *string, publishedAt *time.Time) error {
	return r.conn(ctx).Model(&model.ApprovalWorkflowVersion{}).
		Where("tenant_id = ? AND id = ?", tenantID, versionID).
		Updates(map[string]any{
			"status":       "published",
			"published_by": publishedBy,
			"published_at": publishedAt,
		}).Error
}

func (r *approvalRepository) ReplaceWorkflowNodes(ctx context.Context, tenantID, versionID string, nodes []model.ApprovalNode) error {
	if len(nodes) == 0 {
		return nil
	}
	return r.conn(ctx).Create(&nodes).Error
}

func (r *approvalRepository) DeleteWorkflowNodes(ctx context.Context, tenantID, versionID string) error {
	return r.conn(ctx).
		Where("tenant_id = ? AND workflow_version_id = ?", tenantID, versionID).
		Delete(&model.ApprovalNode{}).Error
}

// ---- 成员 ----

func (r *approvalRepository) ListTenantMemberships(ctx context.Context, tenantID string) ([]model.TenantMembership, error) {
	var list []model.TenantMembership
	err := r.conn(ctx).Where("tenant_id = ?", tenantID).Find(&list).Error
	return list, err
}

func (r *approvalRepository) FindMembershipActive(ctx context.Context, tenantID, userID string) (*model.TenantMembership, error) {
	var m model.TenantMembership
	err := r.conn(ctx).
		Where("tenant_id = ? AND user_id = ? AND status = ?", tenantID, userID, "active").
		Take(&m).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *approvalRepository) FindMembershipByID(ctx context.Context, tenantID, membershipID string) (*model.TenantMembership, error) {
	var m model.TenantMembership
	err := r.conn(ctx).Where("tenant_id = ? AND id = ?", tenantID, membershipID).Take(&m).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *approvalRepository) ListMembershipsForRoleCode(ctx context.Context, tenantID, roleCode string) ([]string, error) {
	var ids []string
	err := r.conn(ctx).Model(&model.TenantMembership{}).
		Joins("JOIN roles r ON r.id IN (SELECT role_id FROM member_role_assignments a WHERE a.tenant_id = member_role_assignments.tenant_id AND a.membership_id = tenant_memberships.id AND a.status = 'active')").
		Where("tenant_memberships.tenant_id = ? AND tenant_memberships.status = ? AND r.tenant_id = ? AND r.code = ?",
			tenantID, "active", tenantID, roleCode).
		Distinct().
		Pluck("tenant_memberships.id", &ids).Error
	return ids, err
}

func (r *approvalRepository) FindUserByID(ctx context.Context, userID string) (*model.User, error) {
	var u model.User
	err := r.conn(ctx).Where("id = ?", userID).Take(&u).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &u, nil
}

func (r *approvalRepository) FindOrgLeader(ctx context.Context, tenantID, orgUnitID string) (*model.OrganizationMembership, error) {
	var rel model.OrganizationMembership
	err := r.conn(ctx).
		Where("tenant_id = ? AND org_unit_id = ? AND is_leader = ? AND valid_until IS NULL",
			tenantID, orgUnitID, true).
		Order("created_at").
		Take(&rel).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &rel, nil
}

// ---- 实例 ----

func (r *approvalRepository) ListInstancesVisible(ctx context.Context, tenantID, membershipID string, limit int) ([]model.ApprovalInstance, error) {
	var list []model.ApprovalInstance
	err := r.conn(ctx).
		Where(
			"tenant_id = ? AND (applicant_membership_id = ? OR EXISTS (SELECT 1 FROM approval_tasks t WHERE t.instance_id = approval_instances.id AND t.assignee_membership_id = ?))",
			tenantID, membershipID, membershipID,
		).
		Order("updated_at DESC").
		Limit(limit).
		Find(&list).Error
	return list, err
}

func (r *approvalRepository) FindInstance(ctx context.Context, tenantID, instanceID string) (*model.ApprovalInstance, error) {
	var i model.ApprovalInstance
	err := r.conn(ctx).Where("tenant_id = ? AND id = ?", tenantID, instanceID).Take(&i).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &i, nil
}

func (r *approvalRepository) FindInstanceByIdempotency(ctx context.Context, tenantID, membershipID, key string) (*model.ApprovalInstance, error) {
	var i model.ApprovalInstance
	err := r.conn(ctx).
		Where("tenant_id = ? AND applicant_membership_id = ? AND idempotency_key = ?",
			tenantID, membershipID, key).
		Take(&i).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &i, nil
}

func (r *approvalRepository) ListInstanceTasks(ctx context.Context, tenantID, instanceID string) ([]model.ApprovalTask, error) {
	var list []model.ApprovalTask
	err := r.conn(ctx).
		Where("tenant_id = ? AND instance_id = ?", tenantID, instanceID).
		Order("created_at, id").
		Find(&list).Error
	return list, err
}

func (r *approvalRepository) ListInstanceActions(ctx context.Context, tenantID, instanceID string) ([]model.ApprovalAction, error) {
	var list []model.ApprovalAction
	err := r.conn(ctx).
		Where("tenant_id = ? AND instance_id = ?", tenantID, instanceID).
		Order("created_at, id").
		Find(&list).Error
	return list, err
}

func (r *approvalRepository) ListTasksForAssignee(ctx context.Context, tenantID, membershipID string, limit int) ([]model.ApprovalTask, error) {
	var list []model.ApprovalTask
	err := r.conn(ctx).
		Where("tenant_id = ? AND assignee_membership_id = ?", tenantID, membershipID).
		Order("created_at DESC").
		Limit(limit).
		Find(&list).Error
	return list, err
}

func (r *approvalRepository) CreateInstance(ctx context.Context, i *model.ApprovalInstance) error {
	return r.conn(ctx).Create(i).Error
}

func (r *approvalRepository) UpdateInstance(ctx context.Context, tenantID, instanceID string, cols map[string]any) (int64, error) {
	res := r.conn(ctx).Model(&model.ApprovalInstance{}).
		Where("tenant_id = ? AND id = ?", tenantID, instanceID).
		Updates(cols)
	return res.RowsAffected, res.Error
}

func (r *approvalRepository) WithdrawInstance(ctx context.Context, tenantID, instanceID, membershipID string, now time.Time) (int64, error) {
	res := r.conn(ctx).Model(&model.ApprovalInstance{}).
		Where("tenant_id = ? AND id = ? AND applicant_membership_id = ? AND status = ?",
			tenantID, instanceID, membershipID, "running").
		Updates(map[string]any{"status": "withdrawn", "completed_at": now, "updated_at": now})
	return res.RowsAffected, res.Error
}

func (r *approvalRepository) CancelPendingTasks(ctx context.Context, tenantID, instanceID string, now time.Time) (int64, error) {
	res := r.conn(ctx).Model(&model.ApprovalTask{}).
		Where("tenant_id = ? AND instance_id = ? AND status = ?", tenantID, instanceID, "pending").
		Updates(map[string]any{"status": "cancelled", "acted_at": now})
	return res.RowsAffected, res.Error
}

func (r *approvalRepository) CancelOtherPendingTasks(ctx context.Context, tenantID, instanceID, nodeID, keepTaskID string) (int64, error) {
	res := r.conn(ctx).Model(&model.ApprovalTask{}).
		Where("tenant_id = ? AND instance_id = ? AND node_id = ? AND status = ? AND id <> ?",
			tenantID, instanceID, nodeID, "pending", keepTaskID).
		Update("status", "cancelled")
	return res.RowsAffected, res.Error
}

// ---- 任务 ----

func (r *approvalRepository) FindTask(ctx context.Context, tenantID, taskID string) (*model.ApprovalTask, error) {
	var t model.ApprovalTask
	err := r.conn(ctx).Where("tenant_id = ? AND id = ?", tenantID, taskID).Take(&t).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &t, nil
}

func (r *approvalRepository) CreateTask(ctx context.Context, t *model.ApprovalTask) error {
	return r.conn(ctx).Create(t).Error
}

func (r *approvalRepository) UpdateTask(ctx context.Context, tenantID, taskID string, cols map[string]any) (int64, error) {
	res := r.conn(ctx).Model(&model.ApprovalTask{}).
		Where("tenant_id = ? AND id = ?", tenantID, taskID).
		Updates(cols)
	return res.RowsAffected, res.Error
}

func (r *approvalRepository) TransferTask(ctx context.Context, tenantID, taskID, fromAssignee, toAssignee string, version int64, now time.Time) (int64, error) {
	res := r.conn(ctx).Model(&model.ApprovalTask{}).
		Where("tenant_id = ? AND id = ? AND assignee_membership_id = ? AND status = ? AND version_no = ?",
			tenantID, taskID, fromAssignee, "pending", version).
		Updates(map[string]any{
			"assignee_membership_id": toAssignee,
			"delegated_from":         fromAssignee,
			"version_no":             version + 1,
		})
	return res.RowsAffected, res.Error
}

// ---- 动作与出站 ----

func (r *approvalRepository) CreateAction(ctx context.Context, a *model.ApprovalAction) error {
	return r.conn(ctx).Create(a).Error
}

func (r *approvalRepository) CreateOutboxEvent(ctx context.Context, e *model.ApprovalOutboxEvent) error {
	return r.conn(ctx).Create(e).Error
}
