package service

import (
	"context"
	"fmt"
	"sort"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// 客户列表的 scope 取值，与 Node 的 z.enum(["mine", "public", "team"]) 一致。
const (
	CustomerScopeMine   = "mine"
	CustomerScopePublic = "public"
	CustomerScopeTeam   = "team"
)

// customerScopeInvalidMsg 是非法 scope 的提示文案，与 Node 的 400 响应一致。
const customerScopeInvalidMsg = "客户范围参数无效"

// CustomerService 是客户列表的业务入口。
type CustomerService interface {
	// List 返回当前身份在指定 scope 下可见的客户，以及「我的」和「公池」的计数。
	List(ctx context.Context, actor *ctxs.Principal, scope string) (*dto.CustomerListResponse, error)
}

type customerService struct {
	customers repository.CustomerRepository
	users     repository.UserRepository
}

// NewCustomerService 构造客户服务。
func NewCustomerService(customers repository.CustomerRepository, users repository.UserRepository) CustomerService {
	return &customerService{customers: customers, users: users}
}

// List 移植 Node 的 GET /api/customers（packages/backend/src/routes/customers.ts:564-577）。
//
// 取数顺序：先按团队把客户取出来（见 listUniverse），再做可见性过滤，最后一次性补关联数据。
// 入口先校验 scope 再查库：非法参数不该消耗一次数据库往返。
func (s *customerService) List(ctx context.Context, actor *ctxs.Principal, scope string) (*dto.CustomerListResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	switch scope {
	case CustomerScopeMine, CustomerScopePublic, CustomerScopeTeam:
	default:
		return nil, errs.BadRequest(customerScopeInvalidMsg)
	}

	universe, err := s.listUniverse(ctx, actor)
	if err != nil {
		return nil, err
	}

	// 计数总是复用两份过滤结果，与 Node 的 customerPoolCounts 一致：
	// 即使当前请求 scope=team，mineCount / publicCount 也不是另一种口径。
	mine := OwnedCustomersFor(universe, actor)
	public := PublicPoolCustomersFor(universe, actor)

	list := mine
	if scope == CustomerScopePublic {
		list = public
	}

	rel, err := s.loadRelations(ctx, list)
	if err != nil {
		return nil, err
	}

	views := BuildCustomerViews(list, rel)
	return &dto.CustomerListResponse{
		Customers:   customerResponses(views),
		MineCount:   len(mine),
		PublicCount: len(public),
	}, nil
}

// listUniverse 取「本次过滤的输入全集」。
//
// Node 在内存里存全量客户、按可见性过滤；这里先把当前团队的全部客户取出来再过滤。
// 平台身份最终看不到任何客户，因此直接返回空集，省掉一次客户查询：
// 按定义 OwnedCustomersFor / PublicPoolCustomersFor 对平台身份都返回空切片。
func (s *customerService) listUniverse(ctx context.Context, actor *ctxs.Principal) ([]model.Customer, error) {
	if IsPlatformIdentity(actor) {
		return nil, nil
	}
	teamID := actor.TeamID()
	if teamID == "" {
		// 没有团队就没有可归属的客户，直接返回空集，语义比「拿空 teamID 去查库」更明确。
		return nil, nil
	}
	list, err := s.customers.ListByTeam(ctx, teamID)
	if err != nil {
		return nil, fmt.Errorf("查询团队客户: %w", err)
	}
	return list, nil
}

// loadRelations 取列表要用的关联数据：用户姓名、跟进、商机、WhatsApp 绑定、待处理建议。
func (s *customerService) loadRelations(ctx context.Context, customers []model.Customer) (CustomerRelations, error) {
	ids := make([]string, 0, len(customers))
	for _, customer := range customers {
		ids = append(ids, customer.ID)
	}
	customerIDs := compactIDs(ids)

	activities, err := s.customers.ActivitiesByCustomer(ctx, customerIDs)
	if err != nil {
		return CustomerRelations{}, err
	}
	deals, err := s.customers.DealsByCustomer(ctx, customerIDs)
	if err != nil {
		return CustomerRelations{}, err
	}
	bindings, err := s.customers.WhatsAppBindingsByCustomer(ctx, customerIDs)
	if err != nil {
		return CustomerRelations{}, err
	}
	suggestions, err := s.customers.PendingSuggestionsByCustomer(ctx, customerIDs)
	if err != nil {
		return CustomerRelations{}, err
	}

	userIDs := ownerIDsOf(customers, activities)
	users, err := s.users.ListByIDs(ctx, userIDs)
	if err != nil {
		return CustomerRelations{}, fmt.Errorf("查询相关账号: %w", err)
	}

	return NewCustomerRelations(users, activities, deals, bindings, suggestions), nil
}

// ownerIDsOf 汇总需要查姓名的账号 id：客户的归属人 / 前归属人 / 释放操作人，
// 以及跟进记录的操作人 / 编辑人。
func ownerIDsOf(customers []model.Customer, activities []model.CustomerActivity) []string {
	ids := make([]string, 0, len(customers)*2+len(activities))
	for _, customer := range customers {
		ids = append(ids, customer.OwnerID, customer.PreviousOwnerID, customer.ReleasedBy)
	}
	for _, activity := range activities {
		ids = append(ids, activity.OperatorID, activity.EditedBy)
	}
	return compactIDs(ids)
}

// compactIDs 去掉空串与重复项。排序让 SQL 的 IN 参数顺序稳定，排查时好比对。
func compactIDs(ids []string) []string {
	set := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if id != "" {
			set[id] = struct{}{}
		}
	}
	out := make([]string, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// customerResponses 把派生视图显式映射成对外形状。
// 不要直接序列化 CustomerView，原因见 customer_pipeline.go 文件头。
func customerResponses(views []CustomerView) []dto.CustomerResponse {
	out := make([]dto.CustomerResponse, 0, len(views))
	for i := range views {
		out = append(out, customerResponse(&views[i]))
	}
	return out
}

func customerResponse(v *CustomerView) dto.CustomerResponse {
	c := v.Customer
	return dto.CustomerResponse{
		ID:            c.ID,
		Company:       c.Company,
		Country:       c.Country,
		Contact:       c.Contact,
		Whatsapp:      c.Whatsapp,
		WhatsappPhone: v.WhatsappPhone,
		Wechat:        c.Wechat,
		OtherNotes:    c.OtherNotes,
		OwnerID:       c.OwnerID,
		OwnerName:     v.OwnerName,
		TeamID:        c.TeamID,
		Stage:         c.Stage,
		Amount:        c.Amount,
		Health:        c.Health,

		Source:               c.Source,
		Grade:                v.Grade,
		LifecycleStatus:      v.LifecycleStatus,
		HasWonDeal:           v.HasWonDeal,
		WonAt:                formatOptionalTime(c.WonAt),
		WonByDealID:          c.WonByDealID,
		NextReminder:         c.NextReminder,
		WecomBound:           c.WecomBound,
		BillingName:          c.BillingName,
		CompanyFullName:      companyFullName(&c),
		BillingAddress:       c.BillingAddress,
		DocumentContact:      c.DocumentContact,
		ContactRemark:        c.ContactRemark,
		Phone:                c.Phone,
		Email:                c.Email,
		Website:              c.Website,
		DefaultPortDischarge: c.DefaultPortDischarge,
		DefaultIncoterm:      c.DefaultIncoterm,
		DefaultPaymentTerm:   c.DefaultPaymentTerm,
		PipelineStage:        v.PipelineStage,
		PipelineAmount:       v.PipelineAmount,
		ActiveDealCount:      v.ActiveDealCount,
		Activities:           activityResponses(v.Activities),
		LastActivityAt:       v.LastActivityAt,

		PendingIntelligence:      suggestionResponses(v.PendingIntelligence),
		PendingIntelligenceCount: v.PendingIntelligenceCount,
		WonDealCount:             v.WonDealCount,
		WonDealAmount:            v.WonDealAmount,
		LastWonAt:                v.LastWonAt,

		PoolStatus:        poolStatus(&c),
		PreviousOwnerID:   c.PreviousOwnerID,
		PreviousOwnerName: v.PreviousOwnerName,
		ReleasedBy:        c.ReleasedBy,
		ReleasedByName:    v.ReleasedByName,
		ReleasedAt:        formatOptionalTime(c.ReleasedAt),
		ReleaseReason:     c.ReleaseReason,
		ClaimedAt:         formatOptionalTime(c.ClaimedAt),
		OwnershipVersion:  c.OwnershipVersion,
	}
}

// companyFullName：库里有就用，否则按 Node 的顺序退回 billingName → company。
func companyFullName(c *model.Customer) string {
	for _, candidate := range []string{c.CompanyFullName, c.BillingName, c.Company} {
		if candidate != "" {
			return candidate
		}
	}
	return ""
}

// poolStatus：只认 "public"，其余一律 "owned"。
func poolStatus(c *model.Customer) string {
	if c.IsPublic() {
		return "public"
	}
	return "owned"
}

func activityResponses(views []CustomerActivityView) []dto.CustomerActivityResponse {
	out := make([]dto.CustomerActivityResponse, 0, len(views))
	for _, a := range views {
		out = append(out, dto.CustomerActivityResponse{
			ID:           a.ID,
			CustomerID:   a.CustomerID,
			Type:         a.Type,
			Content:      a.Content,
			OperatorID:   a.OperatorID,
			OperatorName: a.OperatorName,
			NextReminder: a.NextReminder,
			CreatedAt:    a.CreatedAt,
			UpdatedAt:    a.UpdatedAt,
			EditedBy:     a.EditedBy,
		})
	}
	return out
}

func suggestionResponses(list []model.CustomerIntelligenceSuggestion) []dto.CustomerIntelligenceSuggestionResponse {
	out := make([]dto.CustomerIntelligenceSuggestionResponse, 0, len(list))
	for _, s := range list {
		out = append(out, dto.CustomerIntelligenceSuggestionResponse{
			ID:         s.ID,
			TeamID:     s.TeamID,
			OwnerID:    s.OwnerID,
			CustomerID: s.CustomerID,
			Status:     s.Status,
			CreatedAt:  formatJSONTime(s.CreatedAt),
		})
	}
	return out
}

// formatOptionalTime 把可空时间列输出成 JS toISOString 同形字符串；nil 时序列化为 null。
func formatOptionalTime(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := formatJSONTime(*t)
	return &s
}
