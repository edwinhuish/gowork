package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/authz"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
)

// 计划任务写端点（契约 6e.1，Node routes/workspace.ts:609-755）。
// 本文件只放写端点；列表与业务排序在 plan_task.go。
//
// 计划任务与待办一样是**个人数据**（canSeePersonalData = user.id === ownerId），
// 模板也是个人数据（ensurePlanTemplatesForUser 按本人过滤）。

const planTaskNotFoundMsg = "计划任务不存在"

// planTaskRefMsgs 与 Node validatePlanTaskBusinessRefs 的 400 文案一致。
const (
	planTaskLeadConflictMsg = "线索不能与客户或商机同时关联"
	planTaskLeadNotFoundMsg = "关联线索不存在或无权访问"
	planTaskDealNotFoundMsg = "关联商机不存在或无权访问"
	planTaskDealMismatchMsg = "商机与客户不匹配"
	planTaskCustNotFoundMsg = "关联客户不存在或无权访问"
	planTaskPublicPoolMsg   = "公池客户请先领取后再创建计划任务"
)

// ptrStrNonEmpty 把空串归一为 nil（对应 Node 缺省 "" 的列，Go 侧存 NULL）。
func ptrStrNonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return ptrS(s)
}

// Create 新建计划任务。引用校验做两轮（显式 → 归一化后再校验，对齐 Node 的
// explicitRefError → normalizedPlanTaskRefs → refError 流程）：挂商机时 customerId
// 以商机的为准（normalizedPlanTaskRefs），且客户必须非公池可访问。
func (s *planTaskService) Create(ctx context.Context, actor *ctxs.Principal, req dto.PlanTaskCreateRequest) (*dto.PlanTaskCreateResponse, error) {
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return nil, err
	}
	teamID := actor.TeamID()
	if teamID == "" {
		return nil, errs.ErrForbidden
	}

	// 枚举与格式校验（对齐 Node zod）。
	phase := firstNonEmpty(derefString(req.Phase), "计划任务")
	category := firstNonEmpty(derefString(req.Category), "客户开发")
	priority := firstNonEmpty(derefString(req.Priority), "normal")
	if !dto.ValidatePlanTaskPriority(priority) {
		return nil, errs.BadRequest("priority 无效")
	}
	status := firstNonEmpty(derefString(req.Status), "planned")
	// 创建时只允许执行态 planned|active（终态只能走 complete/cancel 端点，对齐 Node z.enum）。
	if status != "planned" && status != "active" {
		return nil, errs.BadRequest("status 无效")
	}
	dueAt := derefString(req.DueAt)
	if !dto.ValidatePlanTaskDueAt(dueAt) {
		return nil, errs.BadRequest("计划时间格式无效")
	}

	var out *dto.PlanTaskCreateResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		explicitCustomerID, explicitLeadID, explicitDealID := derefString(req.CustomerID), derefString(req.LeadID), derefString(req.DealID)
		customerID, leadID, dealID, err := s.resolvePlanTaskRefs(ctx, actor,
			explicitCustomerID, explicitLeadID, explicitDealID)
		if err != nil {
			return err
		}

		now := time.Now().UTC()
		task := &model.PlanTask{
			ID:          fmt.Sprintf("pt_%d", now.UnixMilli()),
			Title:       req.Title,
			Phase:       ptrS(phase),
			Category:    ptrS(category),
			Priority:    priority,
			Status:      status,
			DueAt:       ptrStrNonEmpty(dueAt),
			Target:      ptrStrNonEmpty(derefString(req.Target)),
			Description: ptrStrNonEmpty(derefString(req.Description)), CustomerID: customerID,
			LeadID:    leadID,
			DealID:    dealID,
			OwnerID:   actor.UserID,
			TeamID:    teamID,
			CreatedAt: &now,
			UpdatedAt: &now,
		}
		if err := s.tasks.Create(ctx, task); err != nil {
			return err
		}
		out = &dto.PlanTaskCreateResponse{Task: planTaskToResponse(task)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Update 编辑计划任务（PATCH）。引用校验对齐 Node：请求未传的字段沿用库里的现值，
// 组成 requestedRefs 先做显式校验，再归一化（挂商机时 customerId 取商机的）后二次校验。
func (s *planTaskService) Update(ctx context.Context, actor *ctxs.Principal, id string, req dto.PlanTaskUpdateRequest) (*dto.PlanTaskUpdateResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}

	var out *dto.PlanTaskUpdateResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		task, err := s.ownPlanTask(ctx, actor, id)
		if err != nil {
			return err
		}

		requestedCustomerID := firstNonEmpty(derefString(req.CustomerID), task.CustomerID)
		requestedLeadID := firstNonEmpty(derefString(req.LeadID), task.LeadID)
		requestedDealID := firstNonEmpty(derefString(req.DealID), task.DealID)
		customerID, leadID, dealID, err := s.resolvePlanTaskRefs(ctx, actor,
			requestedCustomerID, requestedLeadID, requestedDealID)
		if err != nil {
			return err
		}

		if req.Title != nil {
			task.Title = *req.Title
		}
		if req.Phase != nil {
			task.Phase = ptrS(*req.Phase)
		}
		if req.Category != nil {
			task.Category = ptrS(*req.Category)
		}
		if req.Priority != nil && *req.Priority != "" {
			if !dto.ValidatePlanTaskPriority(*req.Priority) {
				return errs.BadRequest("priority 无效")
			}
			task.Priority = *req.Priority
		}
		if req.Status != nil && *req.Status != "" {
			if !dto.ValidatePlanTaskStatus(*req.Status) {
				return errs.BadRequest("status 无效")
			}
			task.Status = *req.Status
		}
		if req.DueAt != nil {
			if !dto.ValidatePlanTaskDueAt(*req.DueAt) {
				return errs.BadRequest("计划时间格式无效")
			}
			task.DueAt = ptrS(*req.DueAt)
		}
		if req.Target != nil {
			task.Target = ptrS(*req.Target)
		}
		if req.Description != nil {
			task.Description = ptrS(*req.Description)
		}
		task.CustomerID = customerID
		task.LeadID = leadID
		task.DealID = dealID

		now := time.Now().UTC()
		task.UpdatedAt = &now
		if err := s.tasks.Update(ctx, task); err != nil {
			return err
		}
		out = &dto.PlanTaskUpdateResponse{Task: planTaskToResponse(task)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Complete 完成计划任务（Node L667-690）：已取消 409「已取消任务不能标记完成」；
// status=done、completionResult=结果、completedAt=now、清掉取消字段。
func (s *planTaskService) Complete(ctx context.Context, actor *ctxs.Principal, id string, req dto.PlanTaskCompleteRequest) (*dto.PlanTaskUpdateResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}

	var out *dto.PlanTaskUpdateResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		task, err := s.ownPlanTask(ctx, actor, id)
		if err != nil {
			return err
		}
		if task.Status == "cancelled" {
			return errs.ErrConflict.WithMsg("已取消任务不能标记完成")
		}
		now := time.Now().UTC()
		task.Status = "done"
		task.CompletionResult = ptrS(strings.TrimSpace(req.Result))
		task.CompletedAt = &now
		task.CancellationReason = nil
		task.CancelledAt = nil
		task.UpdatedAt = &now
		if err := s.tasks.Update(ctx, task); err != nil {
			return err
		}
		out = &dto.PlanTaskUpdateResponse{Task: planTaskToResponse(task)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Cancel 取消计划任务（Node L692-715）：已完成 409「已完成任务不能取消」；
// status=cancelled、cancellationReason=原因、cancelledAt=now、清掉完成字段。
func (s *planTaskService) Cancel(ctx context.Context, actor *ctxs.Principal, id string, req dto.PlanTaskCancelRequest) (*dto.PlanTaskUpdateResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}

	var out *dto.PlanTaskUpdateResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		task, err := s.ownPlanTask(ctx, actor, id)
		if err != nil {
			return err
		}
		if task.Status == "done" {
			return errs.ErrConflict.WithMsg("已完成任务不能取消")
		}
		now := time.Now().UTC()
		task.Status = "cancelled"
		task.CancellationReason = ptrS(strings.TrimSpace(req.Reason))
		task.CancelledAt = &now
		task.CompletionResult = nil
		task.CompletedAt = nil
		task.UpdatedAt = &now
		if err := s.tasks.Update(ctx, task); err != nil {
			return err
		}
		out = &dto.PlanTaskUpdateResponse{Task: planTaskToResponse(task)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Reschedule 改期（Node L717-742）：已结束（done/cancelled）409「已结束任务不能改期」；
// rescheduledFrom=旧 dueAt、dueAt=新值、rescheduledAt=now、rescheduleReason=原因。
func (s *planTaskService) Reschedule(ctx context.Context, actor *ctxs.Principal, id string, req dto.PlanTaskRescheduleRequest) (*dto.PlanTaskUpdateResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	if !dto.ValidatePlanTaskDueAt(strings.TrimSpace(req.DueAt)) || strings.TrimSpace(req.DueAt) == "" {
		return nil, errs.BadRequest("请选择新的计划时间")
	}

	var out *dto.PlanTaskUpdateResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		task, err := s.ownPlanTask(ctx, actor, id)
		if err != nil {
			return err
		}
		if task.Status == "done" || task.Status == "cancelled" {
			return errs.ErrConflict.WithMsg("已结束任务不能改期")
		}
		now := time.Now().UTC()
		task.RescheduledFrom = derefString(task.DueAt)
		task.DueAt = ptrS(strings.TrimSpace(req.DueAt))
		task.RescheduledAt = &now
		task.RescheduleReason = strings.TrimSpace(req.Reason)
		task.UpdatedAt = &now
		if err := s.tasks.Update(ctx, task); err != nil {
			return err
		}
		out = &dto.PlanTaskUpdateResponse{Task: planTaskToResponse(task)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Delete 删除计划任务（Node L744-755）：物理删除。
func (s *planTaskService) Delete(ctx context.Context, actor *ctxs.Principal, id string) (*dto.PlanTaskDeleteResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}

	var out *dto.PlanTaskDeleteResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		task, err := s.ownPlanTask(ctx, actor, id)
		if err != nil {
			return err
		}
		if err := s.tasks.Delete(ctx, task.ID); err != nil {
			return err
		}
		out = &dto.PlanTaskDeleteResponse{OK: true, ID: task.ID}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ownPlanTask 取一条本人计划任务：查不到或不是本人的都按 404。
func (s *planTaskService) ownPlanTask(ctx context.Context, actor *ctxs.Principal, id string) (*model.PlanTask, error) {
	task, err := s.tasks.GetByID(ctx, id)
	if err != nil {
		return nil, errs.ErrNotFound.WithMsg(planTaskNotFoundMsg)
	}
	if task.OwnerID != actor.UserID {
		return nil, errs.ErrNotFound.WithMsg(planTaskNotFoundMsg)
	}
	return task, nil
}

// resolvePlanTaskRefs 复刻 Node 的两轮引用校验 + 归一化：
// 第一轮校验显式传入的 refs（线索互斥、各引用存在且 canSeeOwner、客户非公池）；
// 挂商机时 customerId 归一为商机的 customerId，再对归一化结果做第二轮校验。
// 返回归一化后的 (customerId, leadId, dealId)。
func (s *planTaskService) resolvePlanTaskRefs(ctx context.Context, actor *ctxs.Principal, customerID, leadID, dealID string) (string, string, string, error) {
	if err := s.validatePlanTaskRefs(ctx, actor, customerID, leadID, dealID); err != nil {
		return "", "", "", err
	}
	// normalizedPlanTaskRefs：挂商机时 customerId 以商机的为准。
	if dealID != "" {
		deal, err := s.deals.GetByID(ctx, dealID)
		if err == nil && authz.CanSeeOwner(actor, deal.OwnerID, deal.TeamID) {
			if deal.CustomerID != "" {
				customerID = deal.CustomerID
			}
		}
	}
	if err := s.validatePlanTaskRefs(ctx, actor, customerID, leadID, dealID); err != nil {
		return "", "", "", err
	}
	return customerID, leadID, dealID, nil
}

// validatePlanTaskRefs 对齐 Node validatePlanTaskBusinessRefs（workspace.ts:109-133）。
func (s *planTaskService) validatePlanTaskRefs(ctx context.Context, actor *ctxs.Principal, customerID, leadID, dealID string) error {
	if leadID != "" && (customerID != "" || dealID != "") {
		return errs.BadRequest(planTaskLeadConflictMsg)
	}
	if leadID != "" {
		lead, err := s.leads.GetByID(ctx, leadID)
		if err != nil || lead.DeletedAt != nil || !authz.CanSeeOwner(actor, lead.OwnerID, lead.TeamID) {
			return errs.BadRequest(planTaskLeadNotFoundMsg)
		}
		return nil
	}
	if dealID != "" {
		deal, err := s.deals.GetByID(ctx, dealID)
		if err != nil || !authz.CanSeeOwner(actor, deal.OwnerID, deal.TeamID) {
			return errs.BadRequest(planTaskDealNotFoundMsg)
		}
		if customerID != "" && customerID != deal.CustomerID {
			return errs.BadRequest(planTaskDealMismatchMsg)
		}
		customer, err := s.customers.GetByID(ctx, deal.CustomerID)
		if err != nil || !authz.CanSeeOwner(actor, customer.OwnerID, customer.TeamID) {
			return errs.BadRequest(planTaskCustNotFoundMsg)
		}
		if IsPublicCustomer(customer) {
			return errs.BadRequest(planTaskPublicPoolMsg)
		}
		return nil
	}
	if customerID != "" {
		customer, err := s.customers.GetByID(ctx, customerID)
		if err != nil || !authz.CanSeeOwner(actor, customer.OwnerID, customer.TeamID) {
			return errs.BadRequest(planTaskCustNotFoundMsg)
		}
		if IsPublicCustomer(customer) {
			return errs.BadRequest(planTaskPublicPoolMsg)
		}
	}
	return nil
}
