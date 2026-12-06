package service

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// 本文件是审批域（TODO C4）的业务逻辑，移植 Node 参考实现
// iam/approval-service.ts 的审批端点。与 Node 的偏差：
//   - Node 传 membershipId，本项目 actor 直接携带 UserID，用
//     FindMembershipActive 换算成员身份（缺失回 403，文案对拍）；
//   - 审批人解析的 requester_manager 取申请人主组织的 leader；
//   - 「member_id → 姓名」映射直接查 users 表，不是 Node 的 JOIN 缓存。

const (
	approvalMemberNoIdentity = "当前账号没有有效公司成员身份"
	approvalWorkflowNotFound = "审批流程未发布或不存在"
	approvalInstanceNotFound = "审批实例不存在"
	approvalTaskNotFound     = "审批任务不存在"
	approvalTaskNotAssignee  = "该审批任务未分配给当前成员"
	approvalTaskStateChanged = "审批任务状态已变化，请刷新后重试"
	approvalInputInvalid     = "必填信息不完整"
	approvalWorkflowExists   = "流程编码已存在"
)

// ApprovalService 是审批域端点的业务入口。
type ApprovalService interface {
	// 工作流管理
	ListWorkflows(ctx context.Context, actor *ctxs.Principal) (*dto.ApprovalWorkflowListResponse, error)
	GetWorkflow(ctx context.Context, actor *ctxs.Principal, workflowID string) (*dto.ApprovalWorkflowResponse, error)
	CreateWorkflow(ctx context.Context, actor *ctxs.Principal, req dto.ApprovalWorkflowRequest) (*dto.ApprovalWorkflowResponse, error)
	UpdateWorkflow(ctx context.Context, actor *ctxs.Principal, workflowID string, req dto.ApprovalWorkflowRequest) (*dto.ApprovalWorkflowResponse, error)
	ResolveWorkflow(ctx context.Context, actor *ctxs.Principal, req dto.ApprovalResolveRequest) (*dto.ApprovalResolveResponse, error)
	ValidateWorkflow(ctx context.Context, actor *ctxs.Principal, workflowID string) (*dto.ApprovalValidateResponse, error)
	PublishWorkflow(ctx context.Context, actor *ctxs.Principal, workflowID string) (*dto.ApprovalWorkflowResponse, error)
	// 实例
	CreateInstance(ctx context.Context, actor *ctxs.Principal, req dto.ApprovalInstanceCreateRequest) (*dto.ApprovalInstanceResponse, error)
	ListInstances(ctx context.Context, actor *ctxs.Principal) (*dto.ApprovalInstanceListResponse, error)
	GetInstance(ctx context.Context, actor *ctxs.Principal, instanceID string) (*dto.ApprovalInstanceResponse, error)
	WithdrawInstance(ctx context.Context, actor *ctxs.Principal, instanceID string) (*dto.ApprovalInstanceResponse, error)
	RemindInstance(ctx context.Context, actor *ctxs.Principal, instanceID string, req dto.ApprovalActionRequest) (*dto.ApprovalOKResponse, error)
	// 任务
	ListTasks(ctx context.Context, actor *ctxs.Principal) (*dto.ApprovalTaskListResponse, error)
	DecideTask(ctx context.Context, actor *ctxs.Principal, taskID, action string, req dto.ApprovalActionRequest) (*dto.ApprovalInstanceResponse, error)
	TransferTask(ctx context.Context, actor *ctxs.Principal, taskID string, req dto.ApprovalTaskActionRequest) (*dto.ApprovalOKResponse, error)
	AddApproverTask(ctx context.Context, actor *ctxs.Principal, taskID string, req dto.ApprovalTaskActionRequest) (*dto.ApprovalOKResponse, error)
	CommentTask(ctx context.Context, actor *ctxs.Principal, taskID string, req dto.ApprovalActionRequest) (*dto.ApprovalOKResponse, error)
}

type approvalService struct {
	repo repository.ApprovalRepository
	txs  repository.TxManager
}

// NewApprovalService 构造审批域服务。
func NewApprovalService(repo repository.ApprovalRepository, txs repository.TxManager) ApprovalService {
	return &approvalService{repo: repo, txs: txs}
}

// membership 把 actor 换算成当前租户的 active 成员身份（Node 的 membership()）。
func (s *approvalService) membership(ctx context.Context, actor *ctxs.Principal) (*model.TenantMembership, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	team := actor.TeamID()
	if team == "" {
		return nil, errs.ErrForbidden.WithMsg(approvalMemberNoIdentity)
	}
	m, err := s.repo.FindMembershipActive(ctx, team, actor.UserID)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, errs.ErrForbidden.WithMsg(approvalMemberNoIdentity)
	}
	return m, nil
}

// actorTenant 是 workflow 管理端点的租户上下文（管理动作，未套 admin 门禁，
// 可见性约定为「我的任务 / 我发起的」域，与 Node 一致）。
func (s *approvalService) actorTenant(actor *ctxs.Principal) (string, error) {
	if actor == nil {
		return "", errs.ErrUnauthorized
	}
	team := actor.TeamID()
	if team == "" {
		return "", errs.ErrNotFound.WithMsg(iamTenantNotFoundMsg)
	}
	return team, nil
}

// ---- 图的持久化形状 ----

// saveGraph 把规范化后的图写进 approval_nodes 表。
func (s *approvalService) saveGraph(ctx context.Context, tenantID, versionID string, g approvalGraph) error {
	now := time.Now().UTC()
	nodes := make([]model.ApprovalNode, 0, len(g.Nodes))
	for _, n := range g.Nodes {
		nodes = append(nodes, model.ApprovalNode{
			ID:                 n.ID,
			TenantID:           tenantID,
			WorkflowVersionID:  versionID,
			NodeType:           n.Type,
			Name:               n.Name,
			ApproverStrategy:   n.ApproverStrategy,
			ApproverConfigJSON: string(n.ApproverConfig),
			ApprovalMode:       n.ApprovalMode,
			TimeoutConfigJSON:  string(n.Config),
			SortOrder:          n.SortOrder,
			CreatedAt:          now,
		})
	}
	return s.repo.ReplaceWorkflowNodes(ctx, tenantID, versionID, nodes)
}

// loadGraph 从版本的 snapshot_json 读回图（节点 + 连线都在快照里，
// approval_nodes 表只留审计用副本）。
func (s *approvalService) loadGraph(ctx context.Context, tenantID, versionID string) (approvalGraph, error) {
	v, err := s.repo.FindWorkflowVersion(ctx, tenantID, versionID)
	if err != nil {
		return approvalGraph{}, err
	}
	if v == nil {
		return approvalGraph{Nodes: []approvalGraphNode{}, Edges: []approvalGraphEdge{}}, nil
	}
	var g approvalGraph
	if err := json.Unmarshal([]byte(v.SnapshotJSON), &g); err != nil || g.Nodes == nil {
		return approvalGraph{Nodes: []approvalGraphNode{}, Edges: []approvalGraphEdge{}}, nil
	}
	if g.Edges == nil {
		g.Edges = []approvalGraphEdge{}
	}
	return g, nil
}

// ---- 序列化 ----

func approvalParseJSON(s string) json.RawMessage {
	if strings.TrimSpace(s) == "" {
		return json.RawMessage("null")
	}
	return json.RawMessage(s)
}

func approvalParseObject(s string) map[string]any {
	var m map[string]any
	if json.Unmarshal([]byte(s), &m) != nil || m == nil {
		return map[string]any{}
	}
	return m
}

func iso(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format("2006-01-02T15:04:05.000Z07:00")
}

func isoPtr(t *time.Time) string {
	if t == nil {
		return ""
	}
	return iso(*t)
}

// publicWorkflow 对齐 Node 的 publicWorkflow。
func (s *approvalService) publicWorkflow(ctx context.Context, tenantID string, d *model.ApprovalWorkflowDefinition) (*dto.ApprovalWorkflow, error) {
	w := &dto.ApprovalWorkflow{
		ID:               d.ID,
		Code:             d.Code,
		Name:             d.Name,
		BusinessType:     d.BusinessType,
		Status:           d.Status,
		CurrentVersionID: d.CurrentVersionID,
		DraftVersionID:   d.DraftVersionID,
		NodeCount:        0,
		AllowParallel:    d.AllowParallel,
		CreatedAt:        iso(d.CreatedAt),
		UpdatedAt:        iso(d.UpdatedAt),
		Priority:         d.Priority,
		IsDefault:        d.IsDefault,
		Nodes:            []dto.ApprovalNode{},
		Edges:            []dto.ApprovalEdge{},
	}
	versionID := d.DraftVersionID
	if versionID == "" {
		versionID = d.CurrentVersionID
	}
	if versionID == "" {
		return w, nil
	}
	v, err := s.repo.FindWorkflowVersion(ctx, tenantID, versionID)
	if err != nil || v == nil {
		return w, err
	}
	w.VersionNo = v.VersionNo
	w.TriggerConfig = approvalParseJSON(v.TriggerConfigJSON)
	w.FormSchema = approvalParseJSON(v.FormSchemaJSON)
	g, err := s.loadGraph(ctx, tenantID, versionID)
	if err != nil {
		return w, err
	}
	w.NodeCount = len(g.Nodes)
	for _, n := range g.Nodes {
		out := dto.ApprovalNode{
			ID:               n.ID,
			Type:             n.Type,
			Name:             n.Name,
			Position:         map[string]float64{"x": n.X, "y": n.Y},
			ApproverStrategy: n.ApproverStrategy,
			ApproverConfig:   approvalParseJSON(string(n.ApproverConfig)),
			ApprovalMode:     n.ApprovalMode,
			Config:           approvalParseJSON(string(n.Config)),
			SortOrder:        n.SortOrder,
		}
		w.Nodes = append(w.Nodes, out)
	}
	for _, e := range g.Edges {
		edge := dto.ApprovalEdge{
			ID: e.ID, Source: e.Source, Target: e.Target,
			Label: e.Label, Priority: e.Priority,
		}
		if e.Condition != nil {
			edge.Condition = &dto.ApprovalConditionOut{
				Field: e.Condition.Field, Operator: e.Condition.Operator, Value: e.Condition.Value,
			}
		}
		w.Edges = append(w.Edges, edge)
	}
	return w, nil
}

// publicInstance 对齐 Node 的 publicInstance。
func approvalPublicInstance(i *model.ApprovalInstance, workflowName, applicantName string) dto.ApprovalInstance {
	var nodeIDs []string
	if json.Unmarshal([]byte(i.CurrentNodeIDsJSON), &nodeIDs) != nil || nodeIDs == nil {
		nodeIDs = []string{}
	}
	return dto.ApprovalInstance{
		ID:                    i.ID,
		WorkflowID:            i.WorkflowDefinitionID,
		WorkflowName:          workflowName,
		BusinessType:          i.BusinessType,
		BusinessID:            i.BusinessID,
		Title:                 i.Title,
		Summary:               i.Summary,
		Status:                i.Status,
		Version:               i.VersionNo,
		ApplicantName:         applicantName,
		ApplicantMembershipID: i.ApplicantMembershipID,
		CurrentNodeIDs:        nodeIDs,
		SubmittedAt:           iso(i.SubmittedAt),
		CompletedAt:           isoPtr(i.CompletedAt),
		UpdatedAt:             iso(i.UpdatedAt),
	}
}

// ---- 工作流端点 ----

func (s *approvalService) ListWorkflows(ctx context.Context, actor *ctxs.Principal) (*dto.ApprovalWorkflowListResponse, error) {
	team, err := s.actorTenant(actor)
	if err != nil {
		return nil, err
	}
	defs, err := s.repo.ListWorkflowDefinitions(ctx, team)
	if err != nil {
		return nil, err
	}
	resp := &dto.ApprovalWorkflowListResponse{Workflows: []dto.ApprovalWorkflow{}}
	for i := range defs {
		w, err := s.publicWorkflow(ctx, team, &defs[i])
		if err != nil {
			return nil, err
		}
		resp.Workflows = append(resp.Workflows, *w)
	}
	return resp, nil
}

func (s *approvalService) GetWorkflow(ctx context.Context, actor *ctxs.Principal, workflowID string) (*dto.ApprovalWorkflowResponse, error) {
	team, err := s.actorTenant(actor)
	if err != nil {
		return nil, err
	}
	d, err := s.repo.FindWorkflowDefinition(ctx, team, workflowID)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, errs.ErrNotFound.WithMsg(approvalWorkflowNotFound)
	}
	w, err := s.publicWorkflow(ctx, team, d)
	if err != nil {
		return nil, err
	}
	return &dto.ApprovalWorkflowResponse{Workflow: *w}, nil
}

// draftPayload 是创建 / 更新草稿时写入版本行的载荷。
type draftPayload struct {
	Graph         approvalGraph
	TriggerConfig string
	FormSchema    string
}

func approvalDraftPayload(req *dto.ApprovalWorkflowRequest) draftPayload {
	graph := normalizeApprovalGraph(req)
	trigger := "{}"
	if len(req.TriggerConfig) > 0 {
		trigger = string(req.TriggerConfig)
	}
	form := "{}"
	if len(req.FormSchema) > 0 {
		form = string(req.FormSchema)
	}
	return draftPayload{Graph: graph, TriggerConfig: trigger, FormSchema: form}
}

func (s *approvalService) CreateWorkflow(ctx context.Context, actor *ctxs.Principal, req dto.ApprovalWorkflowRequest) (*dto.ApprovalWorkflowResponse, error) {
	team, err := s.actorTenant(actor)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.BusinessType) == "" {
		return nil, errs.BadRequest(approvalInputInvalid)
	}
	payload := approvalDraftPayload(&req)
	issues := validateApprovalGraph(payload.Graph)
	if len(issues) > 0 {
		return nil, errs.ErrConflict.WithMsg(fmt.Sprintf("流程校验未通过：%s", issues[0]))
	}

	var out *dto.ApprovalWorkflowResponse
	var defID string
	err = s.txs.Transaction(ctx, func(tx context.Context) error {
		existing, err := s.repo.FindWorkflowDefinitionByCode(ctx, team, req.Code)
		if err != nil {
			return err
		}
		if existing != nil {
			return errs.ErrConflict.WithMsg(approvalWorkflowExists)
		}
		now := time.Now().UTC()
		versionID := approvalGraphID("apver")
		defID = approvalGraphID("apwf")
		if err := s.repo.CreateWorkflowVersion(ctx, &model.ApprovalWorkflowVersion{
			ID:                versionID,
			TenantID:          team,
			DefinitionID:      defID,
			VersionNo:         1,
			TriggerConfigJSON: payload.TriggerConfig,
			FormSchemaJSON:    payload.FormSchema,
			SnapshotJSON:      mustJSON(snapshotFromGraph(payload.Graph)),
			Status:            "draft",
			CreatedAt:         now,
		}); err != nil {
			return err
		}
		if err := s.saveGraph(ctx, team, versionID, payload.Graph); err != nil {
			return err
		}
		if err := s.repo.CreateWorkflowDefinition(ctx, &model.ApprovalWorkflowDefinition{
			ID:             defID,
			TenantID:       team,
			Code:           req.Code,
			Name:           req.Name,
			BusinessType:   req.BusinessType,
			Status:         "draft",
			DraftVersionID: versionID,
			AllowParallel:  req.AllowParallel,
			Priority:       req.Priority,
			IsDefault:      req.IsDefault,
			CreatedBy:      actor.UserID,
			UpdatedBy:      actor.UserID,
			CreatedAt:      now,
			UpdatedAt:      now,
		}); err != nil {
			if mapped, ok := errs.MapConstraintError(err, errs.WithDuplicateMsg(approvalWorkflowExists)); ok {
				return mapped
			}
			return err
		}
		if req.IsDefault {
			if err := s.repo.ClearDefaultWorkflows(ctx, team, req.BusinessType, defID); err != nil {
				return err
			}
		}
		d, err := s.repo.FindWorkflowDefinition(ctx, team, defID)
		if err != nil {
			return err
		}
		w, err := s.publicWorkflow(ctx, team, d)
		if err != nil {
			return err
		}
		out = &dto.ApprovalWorkflowResponse{Workflow: *w}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *approvalService) UpdateWorkflow(ctx context.Context, actor *ctxs.Principal, workflowID string, req dto.ApprovalWorkflowRequest) (*dto.ApprovalWorkflowResponse, error) {
	team, err := s.actorTenant(actor)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.BusinessType) == "" {
		return nil, errs.BadRequest(approvalInputInvalid)
	}
	payload := approvalDraftPayload(&req)
	issues := validateApprovalGraph(payload.Graph)
	if len(issues) > 0 {
		return nil, errs.ErrConflict.WithMsg(fmt.Sprintf("流程校验未通过：%s", issues[0]))
	}

	var out *dto.ApprovalWorkflowResponse
	err = s.txs.Transaction(ctx, func(tx context.Context) error {
		d, err := s.repo.FindWorkflowDefinition(ctx, team, workflowID)
		if err != nil {
			return err
		}
		if d == nil {
			return errs.ErrNotFound.WithMsg(approvalWorkflowNotFound)
		}
		now := time.Now().UTC()
		versionID := d.DraftVersionID
		if versionID == "" {
			maxNo, err := s.repo.MaxWorkflowVersionNo(ctx, team, d.ID)
			if err != nil {
				return err
			}
			versionID = approvalGraphID("apver")
			if err := s.repo.CreateWorkflowVersion(ctx, &model.ApprovalWorkflowVersion{
				ID:           versionID,
				TenantID:     team,
				DefinitionID: d.ID,
				VersionNo:    maxNo + 1,
				Status:       "draft",
				CreatedAt:    now,
			}); err != nil {
				return err
			}
		} else {
			if err := s.repo.DeleteWorkflowNodes(ctx, team, versionID); err != nil {
				return err
			}
		}
		if err := s.repo.UpdateWorkflowVersionDraft(ctx, team, versionID, payload.TriggerConfig, payload.FormSchema, mustJSON(snapshotFromGraph(payload.Graph))); err != nil {
			return err
		}
		if err := s.saveGraph(ctx, team, versionID, payload.Graph); err != nil {
			return err
		}
		cols := map[string]any{
			"name":             req.Name,
			"business_type":    req.BusinessType,
			"draft_version_id": versionID,
			"allow_parallel":   req.AllowParallel,
			"priority":         req.Priority,
			"is_default":       req.IsDefault,
			"updated_by":       actor.UserID,
			"updated_at":       now,
		}
		if req.Code != "" {
			cols["code"] = req.Code
		}
		if err := s.repo.UpdateWorkflowDefinition(ctx, team, d.ID, cols); err != nil {
			return err
		}
		if req.IsDefault {
			if err := s.repo.ClearDefaultWorkflows(ctx, team, req.BusinessType, d.ID); err != nil {
				return err
			}
		}
		updated, err := s.repo.FindWorkflowDefinition(ctx, team, d.ID)
		if err != nil {
			return err
		}
		w, err := s.publicWorkflow(ctx, team, updated)
		if err != nil {
			return err
		}
		out = &dto.ApprovalWorkflowResponse{Workflow: *w}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *approvalService) ResolveWorkflow(ctx context.Context, actor *ctxs.Principal, req dto.ApprovalResolveRequest) (*dto.ApprovalResolveResponse, error) {
	team, err := s.actorTenant(actor)
	if err != nil {
		return nil, err
	}
	m, err := s.membership(ctx, actor)
	if err != nil {
		return nil, err
	}
	context := approvalParseObject(string(req.Context))
	if context == nil {
		context = map[string]any{}
	}
	context["applicant"] = map[string]any{
		"membershipId": m.ID,
		"userId":       actor.UserID,
	}
	wf, matched, err := s.resolveWorkflow(ctx, team, req.BusinessType, context)
	if err != nil {
		return nil, err
	}
	if !matched || wf == nil {
		return &dto.ApprovalResolveResponse{Matched: false}, nil
	}
	return &dto.ApprovalResolveResponse{Matched: true, Workflow: wf}, nil
}

func (s *approvalService) ValidateWorkflow(ctx context.Context, actor *ctxs.Principal, workflowID string) (*dto.ApprovalValidateResponse, error) {
	team, err := s.actorTenant(actor)
	if err != nil {
		return nil, err
	}
	d, err := s.repo.FindWorkflowDefinition(ctx, team, workflowID)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, errs.ErrNotFound.WithMsg(approvalWorkflowNotFound)
	}
	versionID := d.DraftVersionID
	if versionID == "" {
		versionID = d.CurrentVersionID
	}
	g, err := s.loadGraph(ctx, team, versionID)
	if err != nil {
		return nil, err
	}
	issues := validateApprovalGraph(g)
	if issues == nil {
		issues = []string{}
	}
	w, err := s.publicWorkflow(ctx, team, d)
	if err != nil {
		return nil, err
	}
	return &dto.ApprovalValidateResponse{Valid: len(issues) == 0, Issues: issues, Workflow: *w}, nil
}

func (s *approvalService) PublishWorkflow(ctx context.Context, actor *ctxs.Principal, workflowID string) (*dto.ApprovalWorkflowResponse, error) {
	team, err := s.actorTenant(actor)
	if err != nil {
		return nil, err
	}
	var out *dto.ApprovalWorkflowResponse
	err = s.txs.Transaction(ctx, func(tx context.Context) error {
		d, err := s.repo.FindWorkflowDefinition(ctx, team, workflowID)
		if err != nil {
			return err
		}
		if d == nil {
			return errs.ErrNotFound.WithMsg(approvalWorkflowNotFound)
		}
		if d.DraftVersionID == "" {
			return errs.ErrConflict.WithMsg("当前没有待发布的草稿版本")
		}
		g, err := s.loadGraph(ctx, team, d.DraftVersionID)
		if err != nil {
			return err
		}
		issues := validateApprovalGraph(g)
		if len(issues) > 0 {
			return errs.ErrConflict.WithMsg(fmt.Sprintf("流程校验未通过：%s", issues[0]))
		}
		now := time.Now().UTC()
		publishedBy := actor.UserID
		if err := s.repo.PublishWorkflowVersion(ctx, team, d.DraftVersionID, &publishedBy, &now); err != nil {
			return err
		}
		if err := s.repo.UpdateWorkflowDefinition(ctx, team, d.ID, map[string]any{
			"status":             "active",
			"current_version_id": d.DraftVersionID,
			"draft_version_id":   "",
			"updated_by":         actor.UserID,
			"updated_at":         now,
		}); err != nil {
			return err
		}
		updated, err := s.repo.FindWorkflowDefinition(ctx, team, d.ID)
		if err != nil {
			return err
		}
		w, err := s.publicWorkflow(ctx, team, updated)
		if err != nil {
			return err
		}
		out = &dto.ApprovalWorkflowResponse{Workflow: *w}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// resolveWorkflow 是发起 / resolve 共用的流程选择器：
// 指定 workflowID 直接取（要求 active）；否则按 businessType + priority 匹配。
func (s *approvalService) resolveWorkflow(ctx context.Context, team, businessType string, context map[string]any) (*dto.ApprovalWorkflow, bool, error) {
	defs, err := s.repo.ListActiveWorkflowDefinitions(ctx, team)
	if err != nil {
		return nil, false, err
	}
	var candidates []*model.ApprovalWorkflowDefinition
	for i := range defs {
		d := &defs[i]
		if businessType != "" && d.BusinessType != businessType {
			continue
		}
		candidates = append(candidates, d)
	}
	// 非 default 的（带触发条件）优先于 default；同优先级按 priority ASC。
	sort.SliceStable(candidates, func(a, b int) bool {
		if candidates[a].IsDefault != candidates[b].IsDefault {
			return !candidates[a].IsDefault
		}
		return candidates[a].Priority < candidates[b].Priority
	})
	for _, d := range candidates {
		versionID := d.CurrentVersionID
		if versionID == "" {
			continue
		}
		v, err := s.repo.FindWorkflowVersion(ctx, team, versionID)
		if err != nil || v == nil {
			continue
		}
		trigger := approvalParseObject(v.TriggerConfigJSON)
		if !workflowMatches(trigger, context) {
			continue
		}
		w, err := s.publicWorkflow(ctx, team, d)
		if err != nil {
			return nil, false, err
		}
		return w, true, nil
	}
	return nil, false, nil
}

// ---- 实例端点 ----

// resolveApprovers 对齐 Node 的 resolveApprovers：按策略解析审批成员列表。
// 不支持策略或解析为空时回 409「节点“X”未解析到有效审批人」。
func (s *approvalService) resolveApprovers(ctx context.Context, team string, n *approvalGraphNode, applicantMembershipID, applicantOrgUnitID string, selfMembershipID string) ([]string, error) {
	var ids []string
	cfg := approvalParseObject(string(n.ApproverConfig))
	switch n.ApproverStrategy {
	case "specific_member":
		raw, _ := cfg["membershipIds"].([]any)
		for _, v := range raw {
			if s2, ok := v.(string); ok && s2 != "" {
				ids = append(ids, s2)
			}
		}
	case "role_in_tenant":
		roleCode, _ := cfg["roleCode"].(string)
		if roleCode == "" {
			return nil, errs.ErrConflict.WithMsg(fmt.Sprintf("节点“%s”未解析到有效审批人", n.Name))
		}
		assigned, err := s.repo.ListMembershipsForRoleCode(ctx, team, roleCode)
		if err != nil {
			return nil, err
		}
		ids = append(ids, assigned...)
	case "permission_holder":
		// Go 侧没有成员 → 权限码的反查表，退化为全量 active 成员（与 Node 偏差）。
		members, err := s.repo.ListTenantMemberships(ctx, team)
		if err != nil {
			return nil, err
		}
		for _, m := range members {
			ids = append(ids, m.ID)
		}
	default: // requester_manager
		if applicantOrgUnitID != "" {
			rel, err := s.repo.FindOrgLeader(ctx, team, applicantOrgUnitID)
			if err != nil {
				return nil, err
			}
			if rel != nil {
				ids = append(ids, rel.MembershipID)
			}
		}
	}
	if !selfApprovalAllowed(cfg) && applicantMembershipID != "" {
		filtered := ids[:0]
		for _, id := range ids {
			if id != selfMembershipID {
				filtered = append(filtered, id)
			}
		}
		ids = filtered
	}
	// 只保留有效 active 成员。
	valid := ids[:0]
	for _, id := range ids {
		m, err := s.repo.FindMembershipByID(ctx, team, id)
		if err != nil {
			return nil, err
		}
		if m != nil && m.Status == "active" {
			valid = append(valid, id)
		}
	}
	if len(valid) == 0 {
		return nil, errs.ErrConflict.WithMsg(fmt.Sprintf("节点“%s”未解析到有效审批人", n.Name))
	}
	sort.SliceStable(valid, func(a, b int) bool { return valid[a] < valid[b] })
	return valid, nil
}

func selfApprovalAllowed(cfg map[string]any) bool {
	if v, ok := cfg["allowSelfApproval"].(bool); ok {
		return v
	}
	return true
}

func (s *approvalService) CreateInstance(ctx context.Context, actor *ctxs.Principal, req dto.ApprovalInstanceCreateRequest) (*dto.ApprovalInstanceResponse, error) {
	team, err := s.actorTenant(actor)
	if err != nil {
		return nil, err
	}
	m, err := s.membership(ctx, actor)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.Title) == "" {
		return nil, errs.BadRequest(approvalInputInvalid)
	}
	idem := strings.TrimSpace(req.IdempotencyKey)
	if idem == "" {
		idem = approvalGraphID("apidem")
	}
	// 幂等：同申请人 + 同 key 已有实例则直接返回既有实例。
	existing, err := s.repo.FindInstanceByIdempotency(ctx, team, m.ID, idem)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return s.instanceDetail(ctx, team, existing)
	}

	var createdInstanceID string
	err = s.txs.Transaction(ctx, func(tx context.Context) error {
		var wf *dto.ApprovalWorkflow
		if strings.TrimSpace(req.WorkflowID) != "" {
			d, err := s.repo.FindWorkflowDefinition(ctx, team, req.WorkflowID)
			if err != nil {
				return err
			}
			if d == nil || d.Status != "active" {
				return errs.ErrNotFound.WithMsg(approvalWorkflowNotFound)
			}
			w, err := s.publicWorkflow(ctx, team, d)
			if err != nil {
				return err
			}
			wf = w
		} else {
			context := approvalParseObject(string(req.BusinessSnapshot))
			if context == nil {
				context = map[string]any{}
			}
			context["applicant"] = map[string]any{
				"membershipId": m.ID,
				"userId":       actor.UserID,
			}
			w, matched, err := s.resolveWorkflow(ctx, team, req.BusinessType, context)
			if err != nil {
				return err
			}
			if !matched || w == nil {
				return errs.ErrNotFound.WithMsg(approvalWorkflowNotFound)
			}
			wf = w
		}

		g, err := s.loadGraph(ctx, team, wf.CurrentVersionID)
		if err != nil {
			return err
		}
		if graphStartNode(g) == nil {
			return errs.ErrConflict.WithMsg("审批流程缺少开始节点")
		}
		context := approvalParseObject(string(req.BusinessSnapshot))
		if context == nil {
			context = map[string]any{}
		}
		context["applicant"] = map[string]any{
			"membershipId": m.ID,
			"userId":       actor.UserID,
		}
		first := nextApprovalNode(g, graphStartNode(g).ID, context)
		if first == nil {
			return errs.ErrConflict.WithMsg("审批流程没有可执行的审批节点")
		}
		approverIDs, err := s.resolveApprovers(ctx, team, first, m.ID, derefStr(m.PrimaryOrgUnitID), m.ID)
		if err != nil {
			return err
		}

		now := time.Now().UTC()
		instanceID := approvalGraphID("apins")
		currentNodeIDs, _ := json.Marshal([]string{first.ID})
		formData := "{}"
		if len(req.FormData) > 0 {
			formData = string(req.FormData)
		}
		snapshot := "{}"
		if len(req.BusinessSnapshot) > 0 {
			snapshot = string(req.BusinessSnapshot)
		}
		inst := &model.ApprovalInstance{
			ID:                    instanceID,
			TenantID:              team,
			WorkflowDefinitionID:  wf.ID,
			WorkflowVersionID:     wf.CurrentVersionID,
			BusinessType:          wf.BusinessType,
			BusinessID:            req.BusinessID,
			ApplicantMembershipID: m.ID,
			ApplicantOrgUnitID:    m.PrimaryOrgUnitID,
			Title:                 req.Title,
			Summary:               req.Summary,
			FormDataJSON:          formData,
			BusinessSnapshotJSON:  snapshot,
			Status:                "running",
			CurrentNodeIDsJSON:    string(currentNodeIDs),
			IdempotencyKey:        idem,
			VersionNo:             1,
			SubmittedAt:           now,
			UpdatedAt:             now,
			CreatedAt:             now,
		}
		if err := s.repo.CreateInstance(ctx, inst); err != nil {
			if mapped, ok := errs.MapConstraintError(err, errs.WithDuplicateMsg("相同审批申请已提交，请勿重复创建")); ok {
				return mapped
			}
			return err
		}
		createdInstanceID = instanceID
		comment := strings.TrimSpace(req.Comment)
		if err := s.repo.CreateAction(ctx, &model.ApprovalAction{
			ID:                approvalGraphID("apact"),
			TenantID:          team,
			InstanceID:        instanceID,
			ActionType:        "submit",
			ActorMembershipID: m.ID,
			CommentText:       comment,
			IdempotencyKey:    idem,
			MetadataJSON:      "{}",
			CreatedAt:         now,
		}); err != nil {
			return err
		}
		for _, approverID := range approverIDs {
			if err := s.repo.CreateTask(ctx, &model.ApprovalTask{
				ID:                   approvalGraphID("aptask"),
				TenantID:             team,
				InstanceID:           instanceID,
				NodeID:               first.ID,
				AssigneeMembershipID: approverID,
				Status:               "pending",
				VersionNo:            1,
				CreatedAt:            now,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	inst, err := s.repo.FindInstance(ctx, team, createdInstanceID)
	if err != nil {
		return nil, err
	}
	return s.instanceDetail(ctx, team, inst)
}

func (s *approvalService) ListInstances(ctx context.Context, actor *ctxs.Principal) (*dto.ApprovalInstanceListResponse, error) {
	team, err := s.actorTenant(actor)
	if err != nil {
		return nil, err
	}
	m, err := s.membership(ctx, actor)
	if err != nil {
		return nil, err
	}
	rows, err := s.repo.ListInstancesVisible(ctx, team, m.ID, 300)
	if err != nil {
		return nil, err
	}
	resp := &dto.ApprovalInstanceListResponse{Instances: []dto.ApprovalInstance{}}
	names, err := s.nameMaps(ctx, team)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		resp.Instances = append(resp.Instances,
			approvalPublicInstance(&rows[i], names.workflowByInstance[rows[i].ID], names.memberByMembership[rows[i].ApplicantMembershipID]))
	}
	return resp, nil
}

func (s *approvalService) GetInstance(ctx context.Context, actor *ctxs.Principal, instanceID string) (*dto.ApprovalInstanceResponse, error) {
	team, err := s.actorTenant(actor)
	if err != nil {
		return nil, err
	}
	m, err := s.membership(ctx, actor)
	if err != nil {
		return nil, err
	}
	inst, err := s.repo.FindInstance(ctx, team, instanceID)
	if err != nil {
		return nil, err
	}
	if inst == nil {
		return nil, errs.ErrNotFound.WithMsg(approvalInstanceNotFound)
	}
	// 可见性：我发起的或我是审批人的实例可见。
	visible := inst.ApplicantMembershipID == m.ID
	if !visible {
		tasks, err := s.repo.ListInstanceTasks(ctx, team, instanceID)
		if err != nil {
			return nil, err
		}
		for _, t := range tasks {
			if t.AssigneeMembershipID == m.ID {
				visible = true
				break
			}
		}
	}
	if !visible {
		return nil, errs.ErrNotFound.WithMsg(approvalInstanceNotFound)
	}
	return s.instanceDetail(ctx, team, inst)
}

// nameMaps 一次性取名字映射（对齐 Node 的 JOIN users）。
type approvalNames struct {
	memberByMembership map[string]string
	memberByUser       map[string]string
	workflowByInstance map[string]string
	memberNameByID     map[string]string
}

func (s *approvalService) nameMaps(ctx context.Context, team string) (*approvalNames, error) {
	members, err := s.repo.ListTenantMemberships(ctx, team)
	if err != nil {
		return nil, err
	}
	names := &approvalNames{
		memberByMembership: map[string]string{},
		memberByUser:       map[string]string{},
		workflowByInstance: map[string]string{},
		memberNameByID:     map[string]string{},
	}
	for i := range members {
		m := &members[i]
		u, err := s.repo.FindUserByID(ctx, m.UserID)
		if err != nil {
			return nil, err
		}
		name := ""
		if u != nil {
			name = u.Name
		}
		names.memberByMembership[m.ID] = name
		names.memberByUser[m.UserID] = name
		names.memberNameByID[m.ID] = name
	}
	return names, nil
}

// instanceDetail 组装 {instance, tasks, actions}。
func (s *approvalService) instanceDetail(ctx context.Context, team string, inst *model.ApprovalInstance) (*dto.ApprovalInstanceResponse, error) {
	names, err := s.nameMaps(ctx, team)
	if err != nil {
		return nil, err
	}
	d, err := s.repo.FindWorkflowDefinition(ctx, team, inst.WorkflowDefinitionID)
	if err != nil {
		return nil, err
	}
	workflowName := ""
	if d != nil {
		workflowName = d.Name
	}
	tasks, err := s.repo.ListInstanceTasks(ctx, team, inst.ID)
	if err != nil {
		return nil, err
	}
	actions, err := s.repo.ListInstanceActions(ctx, team, inst.ID)
	if err != nil {
		return nil, err
	}
	resp := &dto.ApprovalInstanceResponse{
		Instance: approvalPublicInstance(inst, workflowName, names.memberByMembership[inst.ApplicantMembershipID]),
		Tasks:    []dto.ApprovalTask{},
		Actions:  []dto.ApprovalAction{},
	}
	for i := range tasks {
		t := &tasks[i]
		resp.Tasks = append(resp.Tasks, dto.ApprovalTask{
			ID:                   t.ID,
			InstanceID:           t.InstanceID,
			NodeID:               t.NodeID,
			NodeName:             t.NodeID,
			AssigneeMembershipID: t.AssigneeMembershipID,
			AssigneeName:         names.memberNameByID[t.AssigneeMembershipID],
			DelegatedFrom:        derefStr(t.DelegatedFrom),
			Status:               t.Status,
			Version:              t.VersionNo,
			CreatedAt:            iso(t.CreatedAt),
			ActedAt:              isoPtr(t.ActedAt),
		})
	}
	for i := range actions {
		a := &actions[i]
		resp.Actions = append(resp.Actions, dto.ApprovalAction{
			ID:                 a.ID,
			InstanceID:         a.InstanceID,
			TaskID:             derefStr(a.TaskID),
			ActionType:         a.ActionType,
			ActorMembershipID:  a.ActorMembershipID,
			ActorName:          names.memberNameByID[a.ActorMembershipID],
			TargetMembershipID: derefStr(a.TargetMembershipID),
			CommentText:        a.CommentText,
			IdempotencyKey:     a.IdempotencyKey,
			CreatedAt:          iso(a.CreatedAt),
		})
	}
	return resp, nil
}

func (s *approvalService) WithdrawInstance(ctx context.Context, actor *ctxs.Principal, instanceID string) (*dto.ApprovalInstanceResponse, error) {
	team, err := s.actorTenant(actor)
	if err != nil {
		return nil, err
	}
	m, err := s.membership(ctx, actor)
	if err != nil {
		return nil, err
	}
	var out *dto.ApprovalInstanceResponse
	err = s.txs.Transaction(ctx, func(tx context.Context) error {
		now := time.Now().UTC()
		rows, err := s.repo.WithdrawInstance(ctx, team, instanceID, m.ID, now)
		if err != nil {
			return err
		}
		if rows == 0 {
			return errs.ErrConflict.WithMsg("当前审批不可撤回")
		}
		if _, err := s.repo.CancelPendingTasks(ctx, team, instanceID, now); err != nil {
			return err
		}
		if err := s.repo.CreateAction(ctx, &model.ApprovalAction{
			ID:                approvalGraphID("apact"),
			TenantID:          team,
			InstanceID:        instanceID,
			ActionType:        "withdraw",
			ActorMembershipID: m.ID,
			IdempotencyKey:    approvalGraphID("apidem"),
			MetadataJSON:      "{}",
			CreatedAt:         now,
		}); err != nil {
			return err
		}
		inst, err := s.repo.FindInstance(ctx, team, instanceID)
		if err != nil {
			return err
		}
		out, err = s.instanceDetail(ctx, team, inst)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *approvalService) RemindInstance(ctx context.Context, actor *ctxs.Principal, instanceID string, req dto.ApprovalActionRequest) (*dto.ApprovalOKResponse, error) {
	team, err := s.actorTenant(actor)
	if err != nil {
		return nil, err
	}
	m, err := s.membership(ctx, actor)
	if err != nil {
		return nil, err
	}
	inst, err := s.repo.FindInstance(ctx, team, instanceID)
	if err != nil {
		return nil, err
	}
	if inst == nil {
		return nil, errs.ErrNotFound.WithMsg(approvalInstanceNotFound)
	}
	if inst.Status != "running" {
		return nil, errs.ErrConflict.WithMsg("审批已结束，无需催办")
	}
	now := time.Now().UTC()
	metadata := map[string]any{"comment": strings.TrimSpace(req.Comment)}
	if err := s.repo.CreateAction(ctx, &model.ApprovalAction{
		ID:                approvalGraphID("apact"),
		TenantID:          team,
		InstanceID:        instanceID,
		ActionType:        "remind",
		ActorMembershipID: m.ID,
		CommentText:       strings.TrimSpace(req.Comment),
		IdempotencyKey:    strings.TrimSpace(req.IdempotencyKey),
		MetadataJSON:      mustJSON(metadata),
		CreatedAt:         now,
	}); err != nil {
		return nil, err
	}
	return &dto.ApprovalOKResponse{OK: true}, nil
}

// ---- 任务端点 ----

func (s *approvalService) ListTasks(ctx context.Context, actor *ctxs.Principal) (*dto.ApprovalTaskListResponse, error) {
	team, err := s.actorTenant(actor)
	if err != nil {
		return nil, err
	}
	m, err := s.membership(ctx, actor)
	if err != nil {
		return nil, err
	}
	rows, err := s.repo.ListTasksForAssignee(ctx, team, m.ID, 300)
	if err != nil {
		return nil, err
	}
	names, err := s.nameMaps(ctx, team)
	if err != nil {
		return nil, err
	}
	resp := &dto.ApprovalTaskListResponse{Tasks: []dto.ApprovalTask{}}
	for i := range rows {
		t := &rows[i]
		inst, err := s.repo.FindInstance(ctx, team, t.InstanceID)
		if err != nil {
			return nil, err
		}
		workflowName := ""
		applicantName := ""
		if inst != nil {
			if d, err := s.repo.FindWorkflowDefinition(ctx, team, inst.WorkflowDefinitionID); err == nil && d != nil {
				workflowName = d.Name
			}
			applicantName = names.memberByMembership[inst.ApplicantMembershipID]
			resp.Tasks = append(resp.Tasks, dto.ApprovalTask{
				ID:                   t.ID,
				InstanceID:           t.InstanceID,
				NodeID:               t.NodeID,
				NodeName:             t.NodeID,
				AssigneeMembershipID: t.AssigneeMembershipID,
				AssigneeName:         names.memberNameByID[t.AssigneeMembershipID],
				DelegatedFrom:        derefStr(t.DelegatedFrom),
				Status:               t.Status,
				Title:                inst.Title,
				Summary:              inst.Summary,
				BusinessType:         inst.BusinessType,
				BusinessID:           inst.BusinessID,
				ApplicantName:        applicantName,
				Version:              t.VersionNo,
				CreatedAt:            iso(t.CreatedAt),
				ActedAt:              isoPtr(t.ActedAt),
			})
		}
		_ = workflowName
	}
	return resp, nil
}

// DecideTask 是同意 / 拒绝的统一入口（对齐 Node 的 decideTask → actionTransaction）。
func (s *approvalService) DecideTask(ctx context.Context, actor *ctxs.Principal, taskID, action string, req dto.ApprovalActionRequest) (*dto.ApprovalInstanceResponse, error) {
	if action != "approve" && action != "reject" {
		return nil, errs.BadRequest(approvalInputInvalid)
	}
	team, err := s.actorTenant(actor)
	if err != nil {
		return nil, err
	}
	m, err := s.membership(ctx, actor)
	if err != nil {
		return nil, err
	}
	var out *dto.ApprovalInstanceResponse
	err = s.txs.Transaction(ctx, func(tx context.Context) error {
		task, err := s.repo.FindTask(ctx, team, taskID)
		if err != nil {
			return err
		}
		if task == nil {
			return errs.ErrNotFound.WithMsg(approvalTaskNotFound)
		}
		if task.AssigneeMembershipID != m.ID {
			return errs.ErrForbidden.WithMsg(approvalTaskNotAssignee)
		}
		inst, err := s.repo.FindInstance(ctx, team, task.InstanceID)
		if err != nil {
			return err
		}
		if inst == nil {
			return errs.ErrNotFound.WithMsg(approvalInstanceNotFound)
		}
		if task.Status != "pending" || inst.Status != "running" {
			return errs.ErrConflict.WithMsg(approvalTaskStateChanged)
		}
		if req.Version > 0 && int64(req.Version) != task.VersionNo {
			return errs.ErrConflict.WithMsg("审批任务已被更新，请刷新后重试")
		}
		now := time.Now().UTC()
		actedAt := now
		newTaskVersion := task.VersionNo + 1
		taskStatus := "approved"
		if action == "reject" {
			taskStatus = "rejected"
		}
		updated, err := s.repo.UpdateTask(ctx, team, task.ID, map[string]any{
			"status":     taskStatus,
			"acted_at":   actedAt,
			"version_no": newTaskVersion,
		})
		if err != nil {
			return err
		}
		if updated == 0 {
			return errs.ErrConflict.WithMsg(approvalTaskStateChanged)
		}
		if err := s.repo.CreateAction(ctx, &model.ApprovalAction{
			ID:                approvalGraphID("apact"),
			TenantID:          team,
			InstanceID:        inst.ID,
			TaskID:            &task.ID,
			ActionType:        action,
			ActorMembershipID: m.ID,
			CommentText:       strings.TrimSpace(req.Comment),
			IdempotencyKey:    strings.TrimSpace(req.IdempotencyKey),
			MetadataJSON:      "{}",
			CreatedAt:         now,
		}); err != nil {
			if mapped, ok := errs.MapConstraintError(err, errs.WithDuplicateMsg("该操作已提交，请勿重复点击")); ok {
				return mapped
			}
			return err
		}

		g, err := s.loadGraph(ctx, team, inst.WorkflowVersionID)
		if err != nil {
			return err
		}
		byID := graphByID(g)
		node := byID[task.NodeID]

		if action == "reject" {
			// 拒绝：取消全部 pending 任务，实例直接 rejected。
			if _, err := s.repo.CancelPendingTasks(ctx, team, inst.ID, now); err != nil {
				return err
			}
			if _, err := s.repo.UpdateInstance(ctx, team, inst.ID, map[string]any{
				"status":                "rejected",
				"current_node_ids_json": "[]",
				"completed_at":          now,
				"updated_at":            now,
				"version_no":            inst.VersionNo + 1,
			}); err != nil {
				return err
			}
			fresh, err := s.repo.FindInstance(ctx, team, inst.ID)
			if err != nil {
				return err
			}
			out, err = s.instanceDetail(ctx, team, fresh)
			return err
		}

		// 同意：single / any 模式取消同节点其它 pending 任务。
		if node != nil && (node.ApprovalMode == "single" || node.ApprovalMode == "any") {
			if _, err := s.repo.CancelOtherPendingTasks(ctx, team, inst.ID, node.ID, task.ID); err != nil {
				return err
			}
		}
		context := approvalParseObject(inst.BusinessSnapshotJSON)
		context["applicant"] = map[string]any{"membershipId": inst.ApplicantMembershipID}
		var next *approvalGraphNode
		if node != nil {
			next = nextApprovalNodeAfter(g, node.ID, context)
		}
		if next == nil {
			// 流程结束：approved 终态 + 出站事件。
			if _, err := s.repo.UpdateInstance(ctx, team, inst.ID, map[string]any{
				"status":                "approved",
				"current_node_ids_json": "[]",
				"completed_at":          now,
				"updated_at":            now,
				"version_no":            inst.VersionNo + 1,
			}); err != nil {
				return err
			}
			if err := s.repo.CreateOutboxEvent(ctx, &model.ApprovalOutboxEvent{
				ID:            approvalGraphID("apout"),
				TenantID:      team,
				InstanceID:    inst.ID,
				EventType:     "approval.instance.completed",
				AggregateType: "approval_instance",
				AggregateID:   inst.ID,
				PayloadJSON:   mustJSON(map[string]any{"instanceId": inst.ID, "result": "approved"}),
				Status:        "pending",
				AvailableAt:   now,
				CreatedAt:     now,
			}); err != nil {
				return err
			}
		} else {
			approverIDs, err := s.resolveApprovers(ctx, team, next, inst.ApplicantMembershipID, derefStr(inst.ApplicantOrgUnitID), m.ID)
			if err != nil {
				return err
			}
			nodeIDs, _ := json.Marshal([]string{next.ID})
			for _, approverID := range approverIDs {
				if err := s.repo.CreateTask(ctx, &model.ApprovalTask{
					ID:                   approvalGraphID("aptask"),
					TenantID:             team,
					InstanceID:           inst.ID,
					NodeID:               next.ID,
					AssigneeMembershipID: approverID,
					Status:               "pending",
					VersionNo:            1,
					CreatedAt:            now,
				}); err != nil {
					return err
				}
			}
			if _, err := s.repo.UpdateInstance(ctx, team, inst.ID, map[string]any{
				"current_node_ids_json": string(nodeIDs),
				"updated_at":            now,
				"version_no":            inst.VersionNo + 1,
			}); err != nil {
				return err
			}
		}
		fresh, err := s.repo.FindInstance(ctx, team, inst.ID)
		if err != nil {
			return err
		}
		out, err = s.instanceDetail(ctx, team, fresh)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *approvalService) TransferTask(ctx context.Context, actor *ctxs.Principal, taskID string, req dto.ApprovalTaskActionRequest) (*dto.ApprovalOKResponse, error) {
	team, err := s.actorTenant(actor)
	if err != nil {
		return nil, err
	}
	m, err := s.membership(ctx, actor)
	if err != nil {
		return nil, err
	}
	targetID := strings.TrimSpace(req.MembershipID)
	if targetID == "" {
		return nil, errs.BadRequest(approvalInputInvalid)
	}
	target, err := s.repo.FindMembershipByID(ctx, team, targetID)
	if err != nil {
		return nil, err
	}
	if target == nil || target.Status != "active" {
		return nil, errs.BadRequest("接收人不是当前公司的有效成员")
	}
	err = s.txs.Transaction(ctx, func(tx context.Context) error {
		task, err := s.repo.FindTask(ctx, team, taskID)
		if err != nil {
			return err
		}
		if task == nil {
			return errs.ErrNotFound.WithMsg(approvalTaskNotFound)
		}
		if task.AssigneeMembershipID != m.ID {
			return errs.ErrForbidden.WithMsg(approvalTaskNotAssignee)
		}
		now := time.Now().UTC()
		rows, err := s.repo.TransferTask(ctx, team, task.ID, m.ID, targetID, task.VersionNo, now)
		if err != nil {
			return err
		}
		if rows == 0 {
			return errs.ErrConflict.WithMsg("任务状态已变化，请刷新后重试")
		}
		return s.repo.CreateAction(ctx, &model.ApprovalAction{
			ID:                 approvalGraphID("apact"),
			TenantID:           team,
			InstanceID:         task.InstanceID,
			TaskID:             &task.ID,
			ActionType:         "transfer",
			ActorMembershipID:  m.ID,
			TargetMembershipID: &targetID,
			CommentText:        strings.TrimSpace(req.Comment),
			IdempotencyKey:     strings.TrimSpace(req.IdempotencyKey),
			MetadataJSON:       "{}",
			CreatedAt:          now,
		})
	})
	if err != nil {
		return nil, err
	}
	return &dto.ApprovalOKResponse{OK: true}, nil
}

func (s *approvalService) AddApproverTask(ctx context.Context, actor *ctxs.Principal, taskID string, req dto.ApprovalTaskActionRequest) (*dto.ApprovalOKResponse, error) {
	team, err := s.actorTenant(actor)
	if err != nil {
		return nil, err
	}
	m, err := s.membership(ctx, actor)
	if err != nil {
		return nil, err
	}
	newAssigneeID := strings.TrimSpace(req.MembershipID)
	if newAssigneeID == "" {
		return nil, errs.BadRequest(approvalInputInvalid)
	}
	newAssignee, err := s.repo.FindMembershipByID(ctx, team, newAssigneeID)
	if err != nil {
		return nil, err
	}
	if newAssignee == nil || newAssignee.Status != "active" {
		return nil, errs.BadRequest("接收人不是当前公司的有效成员")
	}
	err = s.txs.Transaction(ctx, func(tx context.Context) error {
		task, err := s.repo.FindTask(ctx, team, taskID)
		if err != nil {
			return err
		}
		if task == nil {
			return errs.ErrNotFound.WithMsg(approvalTaskNotFound)
		}
		if task.AssigneeMembershipID != m.ID {
			return errs.ErrForbidden.WithMsg(approvalTaskNotAssignee)
		}
		if task.Status != "pending" {
			return errs.ErrConflict.WithMsg(approvalTaskStateChanged)
		}
		now := time.Now().UTC()
		if err := s.repo.CreateTask(ctx, &model.ApprovalTask{
			ID:                   approvalGraphID("aptask"),
			TenantID:             team,
			InstanceID:           task.InstanceID,
			NodeID:               task.NodeID,
			AssigneeMembershipID: newAssigneeID,
			Status:               "pending",
			VersionNo:            1,
			CreatedAt:            now,
		}); err != nil {
			return err
		}
		return s.repo.CreateAction(ctx, &model.ApprovalAction{
			ID:                 approvalGraphID("apact"),
			TenantID:           team,
			InstanceID:         task.InstanceID,
			TaskID:             &task.ID,
			ActionType:         "add_approver",
			ActorMembershipID:  m.ID,
			TargetMembershipID: &newAssigneeID,
			CommentText:        strings.TrimSpace(req.Comment),
			IdempotencyKey:     strings.TrimSpace(req.IdempotencyKey),
			MetadataJSON:       "{}",
			CreatedAt:          now,
		})
	})
	if err != nil {
		return nil, err
	}
	return &dto.ApprovalOKResponse{OK: true}, nil
}

func (s *approvalService) CommentTask(ctx context.Context, actor *ctxs.Principal, taskID string, req dto.ApprovalActionRequest) (*dto.ApprovalOKResponse, error) {
	team, err := s.actorTenant(actor)
	if err != nil {
		return nil, err
	}
	m, err := s.membership(ctx, actor)
	if err != nil {
		return nil, err
	}
	comment := strings.TrimSpace(req.Comment)
	if comment == "" {
		return nil, errs.BadRequest(approvalInputInvalid)
	}
	task, err := s.repo.FindTask(ctx, team, taskID)
	if err != nil {
		return nil, err
	}
	if task == nil {
		return nil, errs.ErrNotFound.WithMsg(approvalTaskNotFound)
	}
	now := time.Now().UTC()
	if err := s.repo.CreateAction(ctx, &model.ApprovalAction{
		ID:                approvalGraphID("apact"),
		TenantID:          team,
		InstanceID:        task.InstanceID,
		TaskID:            &task.ID,
		ActionType:        "comment",
		ActorMembershipID: m.ID,
		CommentText:       comment,
		IdempotencyKey:    strings.TrimSpace(req.IdempotencyKey),
		MetadataJSON:      "{}",
		CreatedAt:         now,
	}); err != nil {
		return nil, err
	}
	return &dto.ApprovalOKResponse{OK: true}, nil
}

// snapshotFromGraph 生成发布快照（nodes + edges，运行期推进只看它）。
func snapshotFromGraph(g approvalGraph) map[string]any {
	return map[string]any{"nodes": g.Nodes, "edges": g.Edges}
}
