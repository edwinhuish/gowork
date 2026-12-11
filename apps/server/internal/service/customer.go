package service

import (
	"context"
	crand "crypto/rand"
	"fmt"
	"sort"
	"strings"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/authz"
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

// CustomerService 是客户列表与客户写端点的业务入口。
type CustomerService interface {
	// List 返回当前身份在指定 scope 下可见的客户，以及「我的」和「公池」的计数。
	List(ctx context.Context, actor *ctxs.Principal, scope string) (*dto.CustomerListResponse, error)
	// Create 新建客户，返回创建后的完整派生视图（契约 5b.1）。
	Create(ctx context.Context, actor *ctxs.Principal, req dto.CustomerCreateRequest) (*dto.CustomerCreateResponse, error)
	// Update 更新客户，返回更新后的完整派生视图（契约 5b.2）。
	Update(ctx context.Context, actor *ctxs.Principal, id string, req dto.CustomerUpdateRequest) (*dto.CustomerUpdateResponse, error)
	// BulkDelete 批量删除可见的非公池客户并级联清理（契约 5b.3）。
	BulkDelete(ctx context.Context, actor *ctxs.Principal, req dto.CustomerBulkDeleteRequest) (*dto.CustomerBulkDeleteResponse, error)
	// CreateActivity 新增跟进记录，可同步客户的下一提醒（契约 5b.4）。
	CreateActivity(ctx context.Context, actor *ctxs.Principal, customerID string, req dto.CustomerActivityCreateRequest) (*dto.CustomerActivityCreateResponse, error)
	// UpdateActivity 改写一条跟进记录的内容（插件同日重跑的改写语义：记录
	// 必须属于该客户且在团队口径内，否则 404）。只改 content。
	UpdateActivity(ctx context.Context, actor *ctxs.Principal, customerID, activityID string, req dto.CustomerActivityUpdateRequest) (*dto.CustomerActivityUpdateResponse, error)
}

type customerService struct {
	customers repository.CustomerRepository
	users     repository.UserRepository
	txs       repository.TxManager
}

// NewCustomerService 构造客户服务。txs 供写端点包事务（单表也包，见规范第 3 节）。
func NewCustomerService(customers repository.CustomerRepository, users repository.UserRepository,
	txs repository.TxManager) CustomerService {
	return &customerService{customers: customers, users: users, txs: txs}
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
	if authz.IsPlatformIdentity(actor) {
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
		out = append(out, activityResponse(a))
	}
	return out
}

// activityResponse 把单条跟进视图映射成对外形状（写端点回单条时复用）。
func activityResponse(a CustomerActivityView) dto.CustomerActivityResponse {
	return dto.CustomerActivityResponse{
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
	}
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

// ---- 写端点（契约 5b 节，移植 Node routes/customers.ts 的创建/更新/批量删除/跟进）----

// 客户创建的缺省值：与 Node 的 zod schema default() 逐字段一致。
const (
	customerDefaultCountry   = "未知"
	customerDefaultContact   = "待维护"
	customerDefaultStage     = "询盘"
	customerDefaultHealth    = 72
	customerDefaultSource    = "手动新增"
	customerDefaultGrade     = "C"
	customerDefaultLifecycle = "open"
	customerDefaultReminder  = "明天 10:00"
)

// customerWrittenMsg / 公池只读 / 未找到可删除：与 Node 的响应文案逐字一致。
const (
	customerNotFoundMsg     = "客户不存在"
	customerPublicReadonly  = "公池客户为只读，请先领取后再操作"
	customerBulkNoDelMsg    = "未找到可删除的客户"
	customerDuplicateCode   = "CUSTOMER_DUPLICATE"
	customerActivityContent = "跟进内容不能为空"
)

// Create 新建客户（契约 5b.1，Node routes/customers.ts:485-551）。
//
// 形状：校验与缺省 → 团队口径查重 → 落库 → 返回完整派生视图。单表写入也包事务，
// 理由见规范第 3 节（加关联表时不用回头改事务边界）。
func (s *customerService) Create(ctx context.Context, actor *ctxs.Principal, req dto.CustomerCreateRequest) (*dto.CustomerCreateResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	now := time.Now().UTC()

	// 查重（团队口径）：company trim 非空才查，key 口径与 Node entityDuplicateKey 一致。
	var duplicate *model.Customer
	company := strings.TrimSpace(req.Company)
	if company != "" {
		team, err := s.teamCustomers(ctx, actor)
		if err != nil {
			return nil, err
		}
		duplicate = findDuplicateCustomer(team, "", entityDuplicateKey(req.Company, req.Country))
	}
	if duplicate != nil {
		country := duplicate.Country
		if country == "" {
			country = "国家未知"
		}
		return nil, errs.ErrConflict.WithMsg(fmt.Sprintf(
			"客户已存在：「%s」（%s）已在客户列表中，不能重复添加", duplicate.Company, country)).
			WithCode(customerDuplicateCode)
	}

	customer := applyCustomerDefaults(req)
	customer.ID = fmt.Sprintf("c_%d", now.UnixMilli())
	customer.OwnerID = actor.UserID
	customer.TeamID = actor.TeamID()
	customer.CreatedAt = now

	var out *dto.CustomerCreateResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		if err := s.customers.Create(ctx, &customer); err != nil {
			return err
		}
		view, err := s.customerView(ctx, actor, customer)
		if err != nil {
			return err
		}
		out = &dto.CustomerCreateResponse{Customer: customerResponse(view)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Update 更新客户（契约 5b.2，Node routes/customers.ts:789-840）。
//
// 可见性走 findWritableCustomer 的口径：不存在 / 不可见 → 404「客户不存在」，
// 同团队公池 → 409「公池客户为只读」。PATCH 不查重（Node 亦不查）。
func (s *customerService) Update(ctx context.Context, actor *ctxs.Principal, id string, req dto.CustomerUpdateRequest) (*dto.CustomerUpdateResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}

	var out *dto.CustomerUpdateResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		customer, err := s.findWritableCustomer(ctx, actor, id)
		if err != nil {
			return err
		}
		applyCustomerUpdate(customer, req, time.Now().UTC())
		if err := s.customers.Update(ctx, customer); err != nil {
			return err
		}
		view, err := s.customerView(ctx, actor, *customer)
		if err != nil {
			return err
		}
		out = &dto.CustomerUpdateResponse{Customer: customerResponse(view)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// BulkDelete 批量删除（契约 5b.3，Node routes/customers.ts:906-933）。
//
// 删除口径：命中 ids 且非公池且 canSeeOwner 通过；一条都删不了 → 404。
// 级联：跟进、智能建议、商机及商机事件；待办只清本人名下、related/title 命中客户名的。
func (s *customerService) BulkDelete(ctx context.Context, actor *ctxs.Principal, req dto.CustomerBulkDeleteRequest) (*dto.CustomerBulkDeleteResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}

	// ids 去重（Node 用 new Set(body.ids)），空串剔除。
	seen := make(map[string]struct{}, len(req.IDs))
	ids := make([]string, 0, len(req.IDs))
	for _, id := range req.IDs {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}

	var out *dto.CustomerBulkDeleteResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		team, err := s.teamCustomers(ctx, actor)
		if err != nil {
			return err
		}
		hit := make(map[string]struct{}, len(ids))
		for _, id := range ids {
			hit[id] = struct{}{}
		}
		deleted := make([]model.Customer, 0, len(ids))
		for _, customer := range team {
			if _, ok := hit[customer.ID]; !ok {
				continue
			}
			if IsPublicCustomer(&customer) || !authz.CanSeeOwner(actor, customer.OwnerID, customer.TeamID) {
				continue
			}
			deleted = append(deleted, customer)
		}
		if len(deleted) == 0 {
			return errs.ErrNotFound.WithMsg(customerBulkNoDelMsg)
		}

		deletedIDs := make([]string, 0, len(deleted))
		deletedViews := make([]dto.CustomerResponse, 0, len(deleted))
		for i := range deleted {
			deletedIDs = append(deletedIDs, deleted[i].ID)
		}
		// 先取派生视图再删：删完之后关联数据就查不到了。视图查询单独做，
		// 不与删除争同一个事务内的连接顺序问题——同一事务里读删都可见。
		rel, err := s.loadRelations(ctx, deleted)
		if err != nil {
			return err
		}
		views := BuildCustomerViews(deleted, rel)
		for i := range views {
			deletedViews = append(deletedViews, customerResponse(&views[i]))
		}

		// 级联顺序与 Node 一致：先找商机主键（事件按商机删），再逐表清。
		dealIDs, err := s.customers.DealIDsByCustomerIDs(ctx, deletedIDs)
		if err != nil {
			return err
		}
		if _, err := s.customers.DeleteActivitiesByCustomerIDs(ctx, deletedIDs); err != nil {
			return err
		}
		if _, err := s.customers.DeleteSuggestionsByCustomerIDs(ctx, deletedIDs); err != nil {
			return err
		}
		if _, err := s.customers.DeleteDealEventsByDealIDs(ctx, dealIDs); err != nil {
			return err
		}
		if _, err := s.customers.DeleteDealsByCustomerIDs(ctx, deletedIDs); err != nil {
			return err
		}
		if _, err := s.customers.DeleteCustomersByIDs(ctx, deletedIDs); err != nil {
			return err
		}

		// 待办清理：仅本人（canSeePersonalData = owner_id == 当前用户），
		// related 或 title 含已删客户名。
		if err := s.deleteTodosForDeletedCustomers(ctx, actor, deleted); err != nil {
			return err
		}

		// 删除后的「我的」列表：与 GET /api/customers?scope=mine 同口径，
		// 但要避开已删除的那批——重新按团队取一遍，再走同一套过滤。
		fresh, err := s.teamCustomers(ctx, actor)
		if err != nil {
			return err
		}
		mine := OwnedCustomersFor(fresh, actor)
		rel2, err := s.loadRelations(ctx, mine)
		if err != nil {
			return err
		}
		mineViews := BuildCustomerViews(mine, rel2)
		out = &dto.CustomerBulkDeleteResponse{
			Deleted:   deletedViews,
			Customers: customerResponses(mineViews),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// CreateActivity 新增跟进（契约 5b.4，Node routes/customers.ts:1005-1030）。
func (s *customerService) CreateActivity(ctx context.Context, actor *ctxs.Principal, customerID string, req dto.CustomerActivityCreateRequest) (*dto.CustomerActivityCreateResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	// content 先 trim 再判空：Node 的 zod 是 trim 后 min(1)，全空白同样拦截。
	content := strings.TrimSpace(req.Content)
	if content == "" {
		return nil, errs.BadRequest(customerActivityContent)
	}

	var out *dto.CustomerActivityCreateResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		customer, err := s.findWritableCustomer(ctx, actor, customerID)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		activity := model.CustomerActivity{
			ID:           fmt.Sprintf("ca_%d_%s", now.UnixMilli(), randomSuffix6()),
			CustomerID:   customer.ID,
			Type:         req.Type,
			Content:      content,
			OperatorID:   actor.UserID,
			NextReminder: strings.TrimSpace(req.NextReminder),
			CreatedAt:    now,
		}
		if err := s.customers.CreateActivity(ctx, &activity); err != nil {
			return err
		}
		// nextReminder 非空时同步客户列；空串不动客户（与 Node 一致）。
		if activity.NextReminder != "" {
			customer.NextReminder = activity.NextReminder
			if err := s.customers.Update(ctx, customer); err != nil {
				return err
			}
		}
		view, err := s.customerViewWithActivities(ctx, actor, *customer, []model.CustomerActivity{activity})
		if err != nil {
			return err
		}
		out = &dto.CustomerActivityCreateResponse{
			Activity: activityResponse(view.Activities[len(view.Activities)-1]),
			Customer: customerResponse(view),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// UpdateActivity 改写一条跟进记录的内容（插件同日重跑的改写语义，无 Node 对拍
// 端点：Node 的改写是内存 store 直改，Go 侧落库后补这个动作）。只改 content——
// type / operator / 提醒不随重跑漂移。记录必须属于该客户且客户在团队口径内
// （复用 findWritableCustomer 的可见性与公池口径），否则按 404 报错。
func (s *customerService) UpdateActivity(ctx context.Context, actor *ctxs.Principal, customerID, activityID string, req dto.CustomerActivityUpdateRequest) (*dto.CustomerActivityUpdateResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	content := strings.TrimSpace(req.Content)
	if content == "" {
		return nil, errs.BadRequest(customerActivityContent)
	}

	var out *dto.CustomerActivityUpdateResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		customer, err := s.findWritableCustomer(ctx, actor, customerID)
		if err != nil {
			return err
		}
		activity, err := s.customers.ActivityByID(ctx, activityID)
		if err != nil || activity.CustomerID != customer.ID {
			return errs.ErrNotFound.WithMsg(customerNotFoundMsg)
		}
		activity.Content = content
		now := time.Now().UTC()
		activity.UpdatedAt = &now
		activity.EditedBy = actor.UserID
		if err := s.customers.UpdateActivity(ctx, activity); err != nil {
			return err
		}
		view, err := s.customerViewWithActivities(ctx, actor, *customer, []model.CustomerActivity{*activity})
		if err != nil {
			return err
		}
		out = &dto.CustomerActivityUpdateResponse{
			Activity: activityResponse(view.Activities[len(view.Activities)-1]),
			Customer: customerResponse(view),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ---- 写端点内部工具 ----

// teamCustomers 取当前身份团队的全部客户；平台身份与无团队返回空集
// （与 List 的 listUniverse 同口径）。
func (s *customerService) teamCustomers(ctx context.Context, actor *ctxs.Principal) ([]model.Customer, error) {
	if authz.IsPlatformIdentity(actor) || actor.TeamID() == "" {
		return nil, nil
	}
	list, err := s.customers.ListByTeam(ctx, actor.TeamID())
	if err != nil {
		return nil, fmt.Errorf("查询团队客户: %w", err)
	}
	return list, nil
}

// entityDuplicateKey 归一化「公司名 + 国家」：trim、压平空白、转小写（en-US 口径），
// 与 Node entity-duplicates.ts:48-51 一致。
func entityDuplicateKey(company, country string) string {
	normalize := func(v string) string {
		v = strings.Join(strings.Fields(v), " ")
		return strings.ToLower(v)
	}
	return normalize(company) + "|" + normalize(country)
}

// findDuplicateCustomer 在团队客户里按 key 找重复（excludeId 供更新路径预留，本批不查重）。
func findDuplicateCustomer(customers []model.Customer, excludeID, key string) *model.Customer {
	for i := range customers {
		c := &customers[i]
		if c.ID == excludeID {
			continue
		}
		if entityDuplicateKey(c.Company, c.Country) == key {
			return c
		}
	}
	return nil
}

// applyCustomerDefaults 补 Node zod schema 的缺省值并做 trim/校验。
// 返回错误时是 400（与 zod parse 失败同语义）。
func applyCustomerDefaults(req dto.CustomerCreateRequest) model.Customer {
	trimMax := func(s string, max int) string {
		s = strings.TrimSpace(s)
		if max > 0 && len([]rune(s)) > max {
			s = string([]rune(s)[:max])
		}
		return s
	}
	// whatsapp 在 dto 层已校验正则，这里只 trim。
	c := model.Customer{
		Company:              strings.TrimSpace(req.Company),
		Contact:              strings.TrimSpace(req.Contact),
		Whatsapp:             strings.TrimSpace(req.Whatsapp),
		Wechat:               trimMax(req.Wechat, 100),
		OtherNotes:           trimMax(req.OtherNotes, 2000),
		Amount:               float64(valueOrDefault(req.Amount, 0)),
		Health:               valueOrDefault(req.Health, customerDefaultHealth),
		Source:               strings.TrimSpace(valueOrDefaultStr(req.Source, customerDefaultSource)),
		BillingAddress:       req.BillingAddress,
		DocumentContact:      req.DocumentContact,
		ContactRemark:        trimMax(req.ContactRemark, 500),
		NextReminder:         strings.TrimSpace(valueOrDefaultStr(req.NextReminder, customerDefaultReminder)),
		Phone:                req.Phone,
		Email:                req.Email,
		Website:              req.Website,
		DefaultPortDischarge: req.DefaultPortDischarge,
		DefaultIncoterm:      req.DefaultIncoterm,
		DefaultPaymentTerm:   req.DefaultPaymentTerm,
	}
	c.Country = strings.TrimSpace(req.Country)
	if c.Country == "" {
		c.Country = customerDefaultCountry
	}
	if c.Contact == "" {
		c.Contact = customerDefaultContact
	}
	c.Stage = strings.TrimSpace(req.Stage)
	if c.Stage == "" {
		c.Stage = customerDefaultStage
	}
	c.Grade = req.Grade
	if c.Grade == "" {
		c.Grade = customerDefaultGrade
	}
	c.Lifecycle = req.LifecycleStatus
	if c.Lifecycle == "" {
		c.Lifecycle = customerDefaultLifecycle
	}

	// companyFullName ↔ billingName 互推，与 Node 的赋值顺序一致：
	// companyFullName = body.companyFullName || body.billingName || body.company；
	// billingName = body.billingName || companyFullName。
	fullName := strings.TrimSpace(req.CompanyFullName)
	if fullName == "" {
		fullName = strings.TrimSpace(req.BillingName)
	}
	if fullName == "" {
		fullName = c.Company
	}
	billing := strings.TrimSpace(req.BillingName)
	if billing == "" {
		billing = fullName
	}
	c.CompanyFullName = trimMax(fullName, 200)
	c.BillingName = billing

	// wonAt：新建即「已成交」时补成交时间。
	if c.Lifecycle == "won" {
		t := time.Now().UTC()
		c.WonAt = &t
	}
	return c
}

// applyCustomerUpdate 把 PATCH 的可选字段合进已有记录，与 Node 逐字段 if !== undefined 一致。
func applyCustomerUpdate(c *model.Customer, req dto.CustomerUpdateRequest, now time.Time) {
	if req.Company != nil {
		c.Company = strings.TrimSpace(*req.Company)
	}
	if req.Country != nil {
		c.Country = strings.TrimSpace(*req.Country)
	}
	if req.Contact != nil {
		c.Contact = strings.TrimSpace(*req.Contact)
	}
	if req.Whatsapp != nil {
		c.Whatsapp = strings.TrimSpace(*req.Whatsapp)
	}
	if req.Wechat != nil {
		c.Wechat = strings.TrimSpace(*req.Wechat)
	}
	if req.OtherNotes != nil {
		c.OtherNotes = strings.TrimSpace(*req.OtherNotes)
	}
	if req.Stage != nil {
		c.Stage = strings.TrimSpace(*req.Stage)
	}
	if req.Amount != nil {
		c.Amount = float64(*req.Amount)
	}
	if req.Health != nil {
		c.Health = *req.Health
	}
	if req.Source != nil {
		c.Source = strings.TrimSpace(*req.Source)
	}
	if req.Grade != nil {
		c.Grade = *req.Grade
	}
	if req.NextReminder != nil {
		c.NextReminder = strings.TrimSpace(*req.NextReminder)
	}
	if req.WecomBound != nil {
		c.WecomBound = *req.WecomBound
	}
	if req.BillingAddress != nil {
		c.BillingAddress = *req.BillingAddress
	}
	if req.DocumentContact != nil {
		c.DocumentContact = *req.DocumentContact
	}
	if req.ContactRemark != nil {
		c.ContactRemark = strings.TrimSpace(*req.ContactRemark)
	}
	if req.Phone != nil {
		c.Phone = *req.Phone
	}
	if req.Email != nil {
		c.Email = *req.Email
	}
	if req.Website != nil {
		c.Website = *req.Website
	}
	if req.DefaultPortDischarge != nil {
		c.DefaultPortDischarge = *req.DefaultPortDischarge
	}
	if req.DefaultIncoterm != nil {
		c.DefaultIncoterm = *req.DefaultIncoterm
	}
	if req.DefaultPaymentTerm != nil {
		c.DefaultPaymentTerm = *req.DefaultPaymentTerm
	}

	// companyFullName ↔ billingName 互推（Node routes/customers.ts:815-819）：
	// 传了 companyFullName → billingName = 它 || 旧 billingName || company；
	// 只传 billingName → companyFullName = 它 || 旧 companyFullName || company。
	if req.CompanyFullName != nil {
		v := strings.TrimSpace(*req.CompanyFullName)
		if v == "" {
			v = c.BillingName
		}
		if v == "" {
			v = c.Company
		}
		c.BillingName = v
		c.CompanyFullName = v
	} else if req.BillingName != nil {
		v := strings.TrimSpace(*req.BillingName)
		if v == "" {
			v = c.CompanyFullName
		}
		if v == "" {
			v = c.Company
		}
		c.CompanyFullName = v
		c.BillingName = v
	}

	// 成交痕迹与状态保持一致：won → wonAt 已有则保留、没有补 now；
	// open → 清 wonAt 与 wonByDealId。
	if req.LifecycleStatus != nil {
		switch *req.LifecycleStatus {
		case "won":
			if c.WonAt == nil {
				c.WonAt = &now
			}
		case "open":
			c.WonAt = nil
			c.WonByDealID = ""
		}
		c.Lifecycle = *req.LifecycleStatus
	}
}

// findWritableCustomer 移植 Node server-core.ts:1588-1616 的可见性语义：
//   - 客户不存在 → 404「客户不存在」；
//   - 公池客户：同团队非平台身份 → 409「公池客户为只读…」，其余 → 404；
//   - canSeeOwner 不通过 → 404。
func (s *customerService) findWritableCustomer(ctx context.Context, actor *ctxs.Principal, id string) (*model.Customer, error) {
	team, err := s.teamCustomers(ctx, actor)
	if err != nil {
		return nil, err
	}
	for i := range team {
		if team[i].ID != id {
			continue
		}
		c := team[i]
		if IsPublicCustomer(&c) {
			if !authz.IsPlatformIdentity(actor) && c.TeamID == actor.TeamID() {
				return nil, errs.ErrConflict.WithMsg(customerPublicReadonly)
			}
			return nil, errs.ErrNotFound.WithMsg(customerNotFoundMsg)
		}
		if !authz.CanSeeOwner(actor, c.OwnerID, c.TeamID) {
			return nil, errs.ErrNotFound.WithMsg(customerNotFoundMsg)
		}
		return &team[i], nil
	}
	return nil, errs.ErrNotFound.WithMsg(customerNotFoundMsg)
}

// deleteTodosForDeletedCustomers 清理本人名下、related/title 含已删客户名的待办。
// Node 的 canSeePersonalData 就是 user.id === ownerId。
func (s *customerService) deleteTodosForDeletedCustomers(ctx context.Context, actor *ctxs.Principal, deleted []model.Customer) error {
	names := make([]string, 0, len(deleted))
	for _, c := range deleted {
		if c.Company != "" {
			names = append(names, c.Company)
		}
	}
	if len(names) == 0 {
		return nil
	}
	todos, err := s.customers.TodosOwnedBy(ctx, actor.UserID)
	if err != nil {
		return err
	}
	var stale []string
	for _, todo := range todos {
		for _, name := range names {
			if strings.Contains(todo.Related, name) || strings.Contains(todo.Title, name) {
				stale = append(stale, todo.ID)
				break
			}
		}
	}
	_, err = s.customers.DeleteTodosByIDs(ctx, stale)
	return err
}

// customerView 为单个客户取派生视图（写端点的响应都要完整派生形状）。
func (s *customerService) customerView(ctx context.Context, actor *ctxs.Principal, customer model.Customer) (*CustomerView, error) {
	return s.customerViewWithActivities(ctx, actor, customer, nil)
}

// customerViewWithActivities 与 customerView 相同，但把「刚写入的跟进记录」并入关联数据——
// 事务内刚插入的行用仓储查询不一定拿得到（取决于驱动隔离级别），直接用内存值兜底。
func (s *customerService) customerViewWithActivities(ctx context.Context, actor *ctxs.Principal,
	customer model.Customer, extraActivities []model.CustomerActivity) (*CustomerView, error) {
	ids := []string{customer.ID}
	activities, err := s.customers.ActivitiesByCustomer(ctx, ids)
	if err != nil {
		return nil, err
	}
	if len(extraActivities) > 0 {
		activities = append(activities, extraActivities...)
	}
	deals, err := s.customers.DealsByCustomer(ctx, ids)
	if err != nil {
		return nil, err
	}
	bindings, err := s.customers.WhatsAppBindingsByCustomer(ctx, ids)
	if err != nil {
		return nil, err
	}
	suggestions, err := s.customers.PendingSuggestionsByCustomer(ctx, ids)
	if err != nil {
		return nil, err
	}
	users, err := s.users.ListByIDs(ctx, ownerIDsOf([]model.Customer{customer}, activities))
	if err != nil {
		return nil, fmt.Errorf("查询相关账号: %w", err)
	}
	rel := NewCustomerRelations(users, activities, deals, bindings, suggestions)
	views := BuildCustomerViews([]model.Customer{customer}, rel)
	return &views[0], nil
}

// valueOrDefault / valueOrDefaultStr：指针缺省时的兜底。
func valueOrDefault(p *int, def int) int {
	if p == nil {
		return def
	}
	return *p
}

func valueOrDefaultStr(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

// randomSuffix6 生成 6 位随机后缀（Node 用 Math.random().toString(36).slice(2,8)）。
func randomSuffix6() string {
	const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	buf := make([]byte, 6)
	if _, err := crand.Read(buf); err != nil {
		// crypto/rand 失败时退回时间戳后缀：可读且几乎不重。
		return fmt.Sprintf("%06d", time.Now().UnixNano()%1e6)
	}
	for i := range buf {
		buf[i] = alphabet[int(buf[i])%len(alphabet)]
	}
	return string(buf)
}
