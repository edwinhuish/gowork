package service

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// 供应商域的固定文案与机器码：与 Node routes/customers.ts:941-1003 逐字一致
// （Node 的 errorCode 字段名按本项目错误体约定写作 code）。
const (
	supplierNotFoundMsg     = "供应商不存在或无权访问"
	supplierBulkNoDelMsg    = "未找到可删除的供应商"
	supplierDuplicateCode   = "SUPPLIER_DUPLICATE"
	supplierCodeDupCode     = "SUPPLIER_CODE_DUPLICATE"
	supplierDefaultSource   = "手动新增"
	supplierDefaultGrade    = "C"
	supplierDefaultStatus   = "active"
	supplierCodePatternText = "编码只能用字母、数字、点、下划线、连字符"
)

// normalizeSupplierID 生成供应商主键，形如 sup_<uuid>（Node 的 supplierInputSchema）。
func normalizeSupplierID() string {
	return "sup_" + uuid.NewString()
}

// SupplierService 是供应商端点（契约 5c 节）的业务入口。
//
// 供应商是团队共享资产：所有方法只按 teamId 过滤，不做 canSeeOwner / 公池那套
// 客户域的可见性判断——这是与客户服务最大的口径差异，不是漏写。
type SupplierService interface {
	// List 返回本团队的全部供应商（契约 5c.1）。
	List(ctx context.Context, actor *ctxs.Principal) (*dto.SupplierListResponse, error)
	// Create 新建供应商，团队内查重与撞码（契约 5c.2）。
	Create(ctx context.Context, actor *ctxs.Principal, req dto.SupplierCreateRequest) (*dto.SupplierCreateResponse, error)
	// Update 更新供应商（契约 5c.3）。
	Update(ctx context.Context, actor *ctxs.Principal, id string, req dto.SupplierUpdateRequest) (*dto.SupplierUpdateResponse, error)
	// BulkDelete 批量删除本团队供应商（契约 5c.4）。
	BulkDelete(ctx context.Context, actor *ctxs.Principal, req dto.SupplierBulkDeleteRequest) (*dto.SupplierBulkDeleteResponse, error)
}

type supplierService struct {
	suppliers repository.SupplierRepository
	txs       repository.TxManager
}

// NewSupplierService 构造供应商服务。txs 供写端点包事务（单表也包，见规范第 3 节）。
func NewSupplierService(suppliers repository.SupplierRepository, txs repository.TxManager) SupplierService {
	return &supplierService{suppliers: suppliers, txs: txs}
}

// List 移植 Node 的 GET /api/suppliers（routes/customers.ts:941-948）。
// 平台身份与无团队身份没有「自己的团队」可取，语义上返回空列表而不是 403。
func (s *supplierService) List(ctx context.Context, actor *ctxs.Principal) (*dto.SupplierListResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	team := actor.TeamID()
	if team == "" {
		return &dto.SupplierListResponse{Suppliers: []dto.SupplierResponse{}}, nil
	}
	list, err := s.suppliers.ListByTeam(ctx, team)
	if err != nil {
		return nil, err
	}
	return &dto.SupplierListResponse{Suppliers: supplierResponses(list)}, nil
}

// Create 新建供应商（契约 5c.2，Node routes/customers.ts:950-975）。
//
// 顺序：团队口径查重 → 组装记录（人工码或自动顺延码）→ 落库。
// 查重在事务外先做：Node 也是先 list 再 create，重复输入不必占一次事务。
func (s *supplierService) Create(ctx context.Context, actor *ctxs.Principal, req dto.SupplierCreateRequest) (*dto.SupplierCreateResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	team := actor.TeamID()

	// 团队口径查重：company trim 非空才查（company 是必填，binding 已拦过空值，
	// 这里防御式保持与 Node 的 key 计算一致）。
	existing, err := s.suppliers.ListByTeam(ctx, team)
	if err != nil {
		return nil, err
	}
	key := supplierDuplicateKey(req.Company, req.Country)
	for i := range existing {
		row := &existing[i]
		if supplierDuplicateKey(row.Company, row.Country) == key {
			country := row.Country
			if country == "" {
				country = "国家未登记"
			}
			return nil, errs.ErrConflict.WithMsg(fmt.Sprintf(
				"供应商已存在：「%s」（%s）已在供应商库里", row.Company, country)).
				WithCode(supplierDuplicateCode)
		}
	}

	code := normalizeSupplierCode(req.Code)
	if code == "" {
		code = nextSupplierCode(existing)
	} else if supplierCodeTaken(existing, code, "") {
		return nil, supplierCodeConflict(code)
	}

	supplier := model.Supplier{
		ID:      normalizeSupplierID(),
		OwnerID: actor.UserID,
		TeamID:  team,
		Code:    code,
	}
	normalizeSupplierInput(&supplier, req)

	var out *dto.SupplierCreateResponse
	err = s.txs.Transaction(ctx, func(ctx context.Context) error {
		if err := s.suppliers.Create(ctx, &supplier); err != nil {
			return err
		}
		out = &dto.SupplierCreateResponse{Supplier: supplierResponse(supplier)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Update 更新供应商（契约 5c.3，Node routes/customers.ts:977-989）。
//
// 只按团队过滤：查不到 → 404「供应商不存在或无权访问」，没有公池/归属判断。
func (s *supplierService) Update(ctx context.Context, actor *ctxs.Principal, id string, req dto.SupplierUpdateRequest) (*dto.SupplierUpdateResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	team := actor.TeamID()

	var out *dto.SupplierUpdateResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		list, err := s.suppliers.ListByTeam(ctx, team)
		if err != nil {
			return err
		}
		var current *model.Supplier
		for i := range list {
			if list[i].ID == id {
				current = &list[i]
				break
			}
		}
		if current == nil {
			return errs.ErrNotFound.WithMsg(supplierNotFoundMsg)
		}

		// 编码：提交空串或清洗后为空 → 保留原编码，绝不改成空（Node 的 normalizeSupplierInput）。
		if req.Code != nil {
			code := normalizeSupplierCode(*req.Code)
			if code != "" && code != current.Code && supplierCodeTaken(list, code, id) {
				return supplierCodeConflict(code)
			}
			if code != "" {
				current.Code = code
			}
		}
		applySupplierUpdate(current, req, time.Now().UTC())
		if err := s.suppliers.Update(ctx, current); err != nil {
			return err
		}
		out = &dto.SupplierUpdateResponse{Supplier: supplierResponse(*current)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// BulkDelete 批量删除（契约 5c.4，Node routes/customers.ts:991-1003）。
//
// 只按团队过滤；一条都删不了 → 404。Node 删除后还会清文件引用
// （files.removeReferencesForEntity），本服务暂无文件引用体系，该级联暂缺。
func (s *supplierService) BulkDelete(ctx context.Context, actor *ctxs.Principal, req dto.SupplierBulkDeleteRequest) (*dto.SupplierBulkDeleteResponse, error) {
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

	var out *dto.SupplierBulkDeleteResponse
	err := s.txs.Transaction(ctx, func(ctx context.Context) error {
		deleted, err := s.suppliers.DeleteByIDs(ctx, actor.TeamID(), ids)
		if err != nil {
			return err
		}
		if len(deleted) == 0 {
			return errs.ErrNotFound.WithMsg(supplierBulkNoDelMsg)
		}
		fresh, err := s.suppliers.ListByTeam(ctx, actor.TeamID())
		if err != nil {
			return err
		}
		out = &dto.SupplierBulkDeleteResponse{
			Deleted:   deleted,
			Suppliers: supplierResponses(fresh),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ---- 供应商域内部工具（移植 Node supplier-repository.ts 的纯函数） ----

// supplierDuplicateKey 归一化「公司名 + 国家」：company trim 后**整段删除空白**、
// country 只 trim、都转小写（Node supplier-repository.ts:237-239）。
// 注意与客户域 entityDuplicateKey 不同：客户是压平成单空格，供应商是删掉全部空白。
func supplierDuplicateKey(company, country string) string {
	companyKey := strings.ToLower(regexp.MustCompile(`\s+`).ReplaceAllString(strings.TrimSpace(company), ""))
	return companyKey + "|" + strings.ToLower(strings.TrimSpace(country))
}

// normalizeSupplierCode 编码清洗：trim → 大写 → 剔非法字符 → 截 40 位。
// 返回空串表示「没填」（新建时自动生成、编辑时保留原值）。
func normalizeSupplierCode(value string) string {
	v := strings.ToUpper(strings.TrimSpace(value))
	v = regexp.MustCompile(`[^A-Z0-9._-]`).ReplaceAllString(v, "")
	if len(v) > 40 {
		v = v[:40]
	}
	return v
}

// supplierCodeSequence 自动码序号：只认 SUP-数字（人工码不参与顺延）。
func supplierCodeSequence(code string) int {
	m := regexp.MustCompile(`^SUP-(\d{1,9})$`).FindStringSubmatch(strings.ToUpper(strings.TrimSpace(code)))
	if m == nil {
		return 0
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return 0
	}
	return n
}

// nextSupplierCode 在已有编码集合里取下一个（团队内顺延，Node supplier-repository.ts:130-133）。
func nextSupplierCode(codes []model.Supplier) string {
	max := 0
	for _, s := range codes {
		if n := supplierCodeSequence(s.Code); n > max {
			max = n
		}
	}
	seq := max + 1
	if seq < 1 {
		seq = 1
	}
	return fmt.Sprintf("SUP-%04d", seq)
}

// supplierCodeTaken 判断编码在团队内是否已被占用（excludeId 供编辑路径排除自身）。
func supplierCodeTaken(suppliers []model.Supplier, code, excludeID string) bool {
	for i := range suppliers {
		if suppliers[i].ID != excludeID && suppliers[i].Code == code {
			return true
		}
	}
	return false
}

// supplierCodeConflict 撞码的统一 409。
func supplierCodeConflict(code string) error {
	return errs.ErrConflict.WithMsg(fmt.Sprintf("供应商编码「%s」已被占用，请换一个", code)).
		WithCode(supplierCodeDupCode)
}

// supplierTrimMax trim 后按 rune 截长，对应 Node 的 text()。
func supplierTrimMax(s string, max int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); max > 0 && len(r) > max {
		s = string(r[:max])
	}
	return s
}

// normalizeSupplierGrade 清洗分级：大写，非法值回 "C"（Node supplier-repository.ts:83-86）。
// dto 层的 oneof 只拦「传了但不在枚举里」，这里兜住空串等清洗后的非法值。
func normalizeSupplierGrade(value string) string {
	g := strings.ToUpper(strings.TrimSpace(value))
	switch g {
	case "A", "B", "C", "D":
		return g
	}
	return supplierDefaultGrade
}

// normalizeSupplierStatus 清洗状态：小写，非法值回 "active"（Node supplier-repository.ts:88-91）。
func normalizeSupplierStatus(value string) string {
	v := strings.ToLower(strings.TrimSpace(value))
	switch v {
	case "active", "evaluating", "paused":
		return v
	}
	return supplierDefaultStatus
}

// normalizeLeadTimeDays 交货周期：负数归 0，上限 3650 天（Node supplier-repository.ts:94-98）。
// dto 的 binding 已拦 0–3650 之外，这里兜住缺省路径。
func normalizeLeadTimeDays(days int) int {
	if days <= 0 {
		return 0
	}
	if days > 3650 {
		return 3650
	}
	return days
}

// normalizeSupplierInput 把创建请求的清洗结果合进记录（新建路径用）。
// 编辑路径的字段合并走 applySupplierUpdate，两者共用清洗口径。
func normalizeSupplierInput(s *model.Supplier, req dto.SupplierCreateRequest) {
	s.Company = supplierTrimMax(req.Company, 200)
	fullName := supplierTrimMax(req.CompanyFullName, 200)
	// 全名留空回落简称：单据抬头不能是空白（与客户 companyFullName 的兜底一致）。
	if fullName == "" {
		fullName = s.Company
	}
	s.CompanyFullName = fullName
	s.Country = supplierTrimMax(req.Country, 80)
	s.Category = supplierTrimMax(req.Category, 300)
	s.Contact = supplierTrimMax(req.Contact, 120)
	s.Phone = supplierTrimMax(req.Phone, 80)
	s.Email = supplierTrimMax(req.Email, 160)
	s.Wechat = supplierTrimMax(req.Wechat, 80)
	s.Website = supplierTrimMax(req.Website, 255)
	s.Address = supplierTrimMax(req.Address, 500)
	s.PaymentTerm = supplierTrimMax(req.PaymentTerm, 200)
	leadTime := 0
	if req.LeadTimeDays != nil {
		leadTime = *req.LeadTimeDays
	}
	s.LeadTimeDays = normalizeLeadTimeDays(leadTime)
	s.Grade = normalizeSupplierGrade(req.Grade)
	s.Status = normalizeSupplierStatus(req.Status)
	s.Source = supplierTrimMax(req.Source, 120)
	if s.Source == "" {
		s.Source = supplierDefaultSource
	}
	s.Remark = supplierTrimMax(req.Remark, 2000)
}

// applySupplierUpdate 把 PATCH 的可选字段合进已有记录：未提交的字段保留原值。
// 与 Node 的 normalizeSupplierInput(input, existing) 逐字段 if !== undefined 一致。
func applySupplierUpdate(s *model.Supplier, req dto.SupplierUpdateRequest, now time.Time) {
	if req.Company != nil {
		s.Company = supplierTrimMax(*req.Company, 200)
	}
	// 全名：提交了就按提交值清洗，留空回落简称（Node 的 companyFullName || company）。
	if req.CompanyFullName != nil {
		v := supplierTrimMax(*req.CompanyFullName, 200)
		if v == "" {
			v = s.Company
		}
		s.CompanyFullName = v
	}
	if req.Country != nil {
		s.Country = supplierTrimMax(*req.Country, 80)
	}
	if req.Category != nil {
		s.Category = supplierTrimMax(*req.Category, 300)
	}
	if req.Contact != nil {
		s.Contact = supplierTrimMax(*req.Contact, 120)
	}
	if req.Phone != nil {
		s.Phone = supplierTrimMax(*req.Phone, 80)
	}
	if req.Email != nil {
		s.Email = supplierTrimMax(*req.Email, 160)
	}
	if req.Wechat != nil {
		s.Wechat = supplierTrimMax(*req.Wechat, 80)
	}
	if req.Website != nil {
		s.Website = supplierTrimMax(*req.Website, 255)
	}
	if req.Address != nil {
		s.Address = supplierTrimMax(*req.Address, 500)
	}
	if req.PaymentTerm != nil {
		s.PaymentTerm = supplierTrimMax(*req.PaymentTerm, 200)
	}
	if req.LeadTimeDays != nil {
		s.LeadTimeDays = normalizeLeadTimeDays(*req.LeadTimeDays)
	}
	if req.Grade != nil {
		s.Grade = normalizeSupplierGrade(*req.Grade)
	}
	if req.Status != nil {
		s.Status = normalizeSupplierStatus(*req.Status)
	}
	if req.Source != nil {
		s.Source = supplierTrimMax(*req.Source, 120)
	}
	if req.Remark != nil {
		s.Remark = supplierTrimMax(*req.Remark, 2000)
	}
	s.UpdatedAt = now
}

func supplierResponses(list []model.Supplier) []dto.SupplierResponse {
	out := make([]dto.SupplierResponse, 0, len(list))
	for i := range list {
		out = append(out, supplierResponse(list[i]))
	}
	return out
}

func supplierResponse(s model.Supplier) dto.SupplierResponse {
	return dto.SupplierResponse{
		ID:              s.ID,
		OwnerID:         s.OwnerID,
		TeamID:          s.TeamID,
		Code:            s.Code,
		Company:         s.Company,
		CompanyFullName: s.CompanyFullName,
		Country:         s.Country,
		Category:        s.Category,
		Contact:         s.Contact,
		Phone:           s.Phone,
		Email:           s.Email,
		Wechat:          s.Wechat,
		Website:         s.Website,
		Address:         s.Address,
		PaymentTerm:     s.PaymentTerm,
		LeadTimeDays:    s.LeadTimeDays,
		Grade:           normalizeSupplierGrade(s.Grade),
		Status:          normalizeSupplierStatus(s.Status),
		Source:          s.Source,
		Remark:          s.Remark,
		CreatedAt:       formatJSONTime(s.CreatedAt),
		UpdatedAt:       formatJSONTime(s.UpdatedAt),
	}
}
