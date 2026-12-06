package handler

import (
	"context"

	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// 本文件是审批域（TODO C4）的 HTTP 适配：workflow / instance / task
// 三组路由共用一个 handler。业务校验与事务都在 service（approval.go）。

// ApprovalHandler 承载审批域的全部端点。
type ApprovalHandler struct {
	svc service.ApprovalService
}

// NewApprovalHandler 构造。
func NewApprovalHandler(svc service.ApprovalService) *ApprovalHandler {
	return &ApprovalHandler{svc: svc}
}

func approvalActor(ctx context.Context) (*ctxs.Principal, error) {
	p, ok := ctxs.ActorFrom(ctx)
	if !ok || p == nil {
		return nil, errs.ErrUnauthorized
	}
	return p, nil
}

// ---- 工作流 ----

// WorkflowList GET /api/v1/approval-workflows
func (h *ApprovalHandler) WorkflowList(c fuego.ContextNoBody) (*dto.ApprovalWorkflowListResponse, error) {
	p, err := approvalActor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	return h.svc.ListWorkflows(c.Request().Context(), p)
}

// WorkflowGet GET /api/v1/approval-workflows/{id}
func (h *ApprovalHandler) WorkflowGet(c fuego.ContextNoBody) (*dto.ApprovalWorkflowResponse, error) {
	p, err := approvalActor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	return h.svc.GetWorkflow(c.Request().Context(), p, c.PathParam("id"))
}

// WorkflowCreate POST /api/v1/approval-workflows
func (h *ApprovalHandler) WorkflowCreate(c fuego.ContextWithBody[dto.ApprovalWorkflowRequest]) (*dto.ApprovalWorkflowResponse, error) {
	p, err := approvalActor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	req, err := c.Body()
	if err != nil {
		return nil, err
	}
	return h.svc.CreateWorkflow(c.Request().Context(), p, req)
}

// WorkflowUpdate PATCH /api/v1/approval-workflows/{id}
func (h *ApprovalHandler) WorkflowUpdate(c fuego.ContextWithBody[dto.ApprovalWorkflowRequest]) (*dto.ApprovalWorkflowResponse, error) {
	p, err := approvalActor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	req, err := c.Body()
	if err != nil {
		return nil, err
	}
	return h.svc.UpdateWorkflow(c.Request().Context(), p, c.PathParam("id"), req)
}

// WorkflowResolve POST /api/v1/approval-workflows/resolve
func (h *ApprovalHandler) WorkflowResolve(c fuego.ContextWithBody[dto.ApprovalResolveRequest]) (*dto.ApprovalResolveResponse, error) {
	p, err := approvalActor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	req, err := c.Body()
	if err != nil {
		return nil, err
	}
	return h.svc.ResolveWorkflow(c.Request().Context(), p, req)
}

// WorkflowValidate POST /api/v1/approval-workflows/{id}/validate
func (h *ApprovalHandler) WorkflowValidate(c fuego.ContextNoBody) (*dto.ApprovalValidateResponse, error) {
	p, err := approvalActor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	return h.svc.ValidateWorkflow(c.Request().Context(), p, c.PathParam("id"))
}

// WorkflowPublish POST /api/v1/approval-workflows/{id}/publish
func (h *ApprovalHandler) WorkflowPublish(c fuego.ContextNoBody) (*dto.ApprovalWorkflowResponse, error) {
	p, err := approvalActor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	return h.svc.PublishWorkflow(c.Request().Context(), p, c.PathParam("id"))
}

// ---- 实例 ----

// InstanceCreate POST /api/v1/approval-instances
func (h *ApprovalHandler) InstanceCreate(c fuego.ContextWithBody[dto.ApprovalInstanceCreateRequest]) (*dto.ApprovalInstanceResponse, error) {
	p, err := approvalActor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	req, err := c.Body()
	if err != nil {
		return nil, err
	}
	return h.svc.CreateInstance(c.Request().Context(), p, req)
}

// InstanceList GET /api/v1/approval-instances
func (h *ApprovalHandler) InstanceList(c fuego.ContextNoBody) (*dto.ApprovalInstanceListResponse, error) {
	p, err := approvalActor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	return h.svc.ListInstances(c.Request().Context(), p)
}

// InstanceGet GET /api/v1/approval-instances/{id}
func (h *ApprovalHandler) InstanceGet(c fuego.ContextNoBody) (*dto.ApprovalInstanceResponse, error) {
	p, err := approvalActor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	return h.svc.GetInstance(c.Request().Context(), p, c.PathParam("id"))
}

// InstanceWithdraw POST /api/v1/approval-instances/{id}/withdraw
func (h *ApprovalHandler) InstanceWithdraw(c fuego.ContextNoBody) (*dto.ApprovalInstanceResponse, error) {
	p, err := approvalActor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	return h.svc.WithdrawInstance(c.Request().Context(), p, c.PathParam("id"))
}

// InstanceRemind POST /api/v1/approval-instances/{id}/remind
func (h *ApprovalHandler) InstanceRemind(c fuego.ContextWithBody[dto.ApprovalActionRequest]) (*dto.ApprovalOKResponse, error) {
	p, err := approvalActor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	req, err := c.Body()
	if err != nil {
		return nil, err
	}
	return h.svc.RemindInstance(c.Request().Context(), p, c.PathParam("id"), req)
}

// ---- 任务 ----

// TaskList GET /api/v1/approval-tasks
func (h *ApprovalHandler) TaskList(c fuego.ContextNoBody) (*dto.ApprovalTaskListResponse, error) {
	p, err := approvalActor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	return h.svc.ListTasks(c.Request().Context(), p)
}

// TaskApprove POST /api/v1/approval-tasks/{id}/approve
func (h *ApprovalHandler) TaskApprove(c fuego.ContextWithBody[dto.ApprovalActionRequest]) (*dto.ApprovalInstanceResponse, error) {
	p, err := approvalActor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	req, err := c.Body()
	if err != nil {
		return nil, err
	}
	return h.svc.DecideTask(c.Request().Context(), p, c.PathParam("id"), "approve", req)
}

// TaskReject POST /api/v1/approval-tasks/{id}/reject
func (h *ApprovalHandler) TaskReject(c fuego.ContextWithBody[dto.ApprovalActionRequest]) (*dto.ApprovalInstanceResponse, error) {
	p, err := approvalActor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	req, err := c.Body()
	if err != nil {
		return nil, err
	}
	return h.svc.DecideTask(c.Request().Context(), p, c.PathParam("id"), "reject", req)
}

// TaskTransfer POST /api/v1/approval-tasks/{id}/transfer
func (h *ApprovalHandler) TaskTransfer(c fuego.ContextWithBody[dto.ApprovalTaskActionRequest]) (*dto.ApprovalOKResponse, error) {
	p, err := approvalActor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	req, err := c.Body()
	if err != nil {
		return nil, err
	}
	return h.svc.TransferTask(c.Request().Context(), p, c.PathParam("id"), req)
}

// TaskAddApprover POST /api/v1/approval-tasks/{id}/add-approver
func (h *ApprovalHandler) TaskAddApprover(c fuego.ContextWithBody[dto.ApprovalTaskActionRequest]) (*dto.ApprovalOKResponse, error) {
	p, err := approvalActor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	req, err := c.Body()
	if err != nil {
		return nil, err
	}
	return h.svc.AddApproverTask(c.Request().Context(), p, c.PathParam("id"), req)
}

// TaskComment POST /api/v1/approval-tasks/{id}/comment
func (h *ApprovalHandler) TaskComment(c fuego.ContextWithBody[dto.ApprovalActionRequest]) (*dto.ApprovalOKResponse, error) {
	p, err := approvalActor(c.Request().Context())
	if err != nil {
		return nil, err
	}
	req, err := c.Body()
	if err != nil {
		return nil, err
	}
	return h.svc.CommentTask(c.Request().Context(), p, c.PathParam("id"), req)
}
