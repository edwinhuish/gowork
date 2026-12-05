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

// 默认抬头的基础值，与 Node defaultDocumentProfile（routes/trade-documents.ts:657）一致。
const (
	defaultDocCurrency       = "USD"
	defaultDocIncoterm       = "DAP"
	defaultDocPaymentTerm    = "T/T 100% in advance"
	defaultDocShippingMethod = "Sea freight"
	defaultDocLanguage       = "EN"
	defaultDocTemplateStyle  = "rose"
)

// documentAssetPlacementHorizontal / Vertical 是摆放参数的合法取值，对齐
// Node types.ts 的 defaultDocumentAssetPlacement；非法值整块回落到默认。
var (
	documentAssetHorizontalValues = map[string]bool{"left": true, "center": true, "right": true}
	documentAssetVerticalValues   = map[string]bool{"top": true, "middle": true, "bottom": true}
)

// defaultDocumentAssetPlacement 是素材摆放参数的缺省值。
func defaultDocumentAssetPlacement() dto.DocumentAssetPlacement {
	return dto.DocumentAssetPlacement{
		Horizontal: "right",
		Vertical:   "bottom",
		OffsetX:    0,
		OffsetY:    0,
		Scale:      1,
	}
}

// DocumentAssetService 是单证素材与默认抬头的业务入口。
type DocumentAssetService interface {
	// Assets 返回当前身份可见的抬头 / 印章 / 签名；canManage 决定是否包含已停用的素材。
	Assets(ctx context.Context, actor *ctxs.Principal) (*dto.DocumentAssetsResponse, error)
	// Defaults 返回当前团队的单证默认抬头档案。
	Defaults(ctx context.Context, actor *ctxs.Principal) (*dto.DocumentDefaultsResponse, error)
}

type documentAssetService struct {
	assets repository.DocumentAssetRepository
}

// NewDocumentAssetService 构造单证素材服务。
func NewDocumentAssetService(assets repository.DocumentAssetRepository) DocumentAssetService {
	return &documentAssetService{assets: assets}
}

// Assets 移植 Node GET /api/document-assets（routes/trade-documents.ts:2072）：
// 只取本团队，canManage 时含停用素材，否则只看启用素材；排序 isDefault 降序 → updatedAt 降序。
func (s *documentAssetService) Assets(ctx context.Context, actor *ctxs.Principal) (*dto.DocumentAssetsResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	resp := &dto.DocumentAssetsResponse{
		Letterheads: []dto.DocumentLetterheadResponse{},
		Stamps:      []dto.DocumentStampResponse{},
		Signatures:  []dto.DocumentSignatureResponse{},
		CanManage:   hasSettingsManage(actor),
	}
	teamID := actor.TeamID()
	if teamID == "" {
		return resp, nil
	}

	letterheads, err := s.assets.ListLetterheadsByTeam(ctx, teamID)
	if err != nil {
		return nil, fmt.Errorf("读取单证抬头: %w", err)
	}
	stamps, err := s.assets.ListStampsByTeam(ctx, teamID)
	if err != nil {
		return nil, fmt.Errorf("读取单证印章: %w", err)
	}
	signatures, err := s.assets.ListSignaturesByTeam(ctx, teamID)
	if err != nil {
		return nil, fmt.Errorf("读取单证签名: %w", err)
	}

	canManage := resp.CanManage
	for i := range letterheads {
		item := &letterheads[i]
		if item.TeamID != teamID || (!canManage && !item.Enabled) {
			continue
		}
		resp.Letterheads = append(resp.Letterheads, letterheadToResponse(item))
	}
	for i := range stamps {
		item := &stamps[i]
		if item.TeamID != teamID || (!canManage && !item.Enabled) {
			continue
		}
		resp.Stamps = append(resp.Stamps, stampToResponse(item))
	}
	for i := range signatures {
		item := &signatures[i]
		if item.TeamID != teamID || (!canManage && !item.Enabled) {
			continue
		}
		resp.Signatures = append(resp.Signatures, signatureToResponse(item))
	}

	// 仓储已按 is_default DESC, updated_at DESC 取出；Node 在内存里再排一次，
	// 这里按同样的两级键重排，保证与 Node 完全一致。
	sortAssetList(resp.Letterheads, func(v dto.DocumentLetterheadResponse) (bool, string) {
		return v.IsDefault, v.UpdatedAt
	}, func(i int, v dto.DocumentLetterheadResponse) { resp.Letterheads[i] = v })
	sortAssetList(resp.Stamps, func(v dto.DocumentStampResponse) (bool, string) {
		return v.IsDefault, v.UpdatedAt
	}, func(i int, v dto.DocumentStampResponse) { resp.Stamps[i] = v })
	sortAssetList(resp.Signatures, func(v dto.DocumentSignatureResponse) (bool, string) {
		return v.IsDefault, v.UpdatedAt
	}, func(i int, v dto.DocumentSignatureResponse) { resp.Signatures[i] = v })
	return resp, nil
}

// Defaults 移植 Node GET /api/document-defaults（routes/trade-documents.ts:2095）：
// 有 document_default_profiles 记录就整份返回；否则用 company_profiles 拼出默认抬头。
func (s *documentAssetService) Defaults(ctx context.Context, actor *ctxs.Principal) (*dto.DocumentDefaultsResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	teamID := actor.TeamID()
	resp := &dto.DocumentDefaultsResponse{
		Profile:   baseDefaultProfile(teamID),
		CanManage: hasSettingsManage(actor),
	}
	if teamID == "" {
		return resp, nil
	}

	saved, err := s.assets.FindDefaultProfile(ctx, teamID)
	if err != nil {
		return nil, fmt.Errorf("读取默认抬头档案: %w", err)
	}
	if saved != nil {
		resp.Profile = savedProfileToResponse(saved)
		return resp, nil
	}

	// 回落路径：公司档案 + 启用的默认/首个抬头、印章、签名。
	// 注意：Node 的 stamp / signature 只认「启用且默认」，没有「第一个启用」的兜底；抬头才有。
	company, err := s.assets.FindCompanyProfile(ctx, teamID)
	if err != nil {
		return nil, fmt.Errorf("读取公司档案: %w", err)
	}
	letterheads, err := s.assets.ListLetterheadsByTeam(ctx, teamID)
	if err != nil {
		return nil, fmt.Errorf("读取单证抬头: %w", err)
	}
	stamps, err := s.assets.ListStampsByTeam(ctx, teamID)
	if err != nil {
		return nil, fmt.Errorf("读取单证印章: %w", err)
	}
	signatures, err := s.assets.ListSignaturesByTeam(ctx, teamID)
	if err != nil {
		return nil, fmt.Errorf("读取单证签名: %w", err)
	}

	letterhead := pickDefaultEnabledLetterhead(letterheads)
	var stamp *model.DocumentStamp
	for i := range stamps {
		if stamps[i].Enabled && stamps[i].IsDefault {
			stamp = &stamps[i]
			break
		}
	}
	var signature *model.DocumentSignature
	for i := range signatures {
		if signatures[i].Enabled && signatures[i].IsDefault {
			signature = &signatures[i]
			break
		}
	}

	// 逐字段拼接，顺序即优先级：抬头 → 公司档案 → 空串。对应 Node 的
	// `letterhead.companyName || companyProfile.companyName || ""`。
	profile := baseDefaultProfile(teamID)
	// Node 的回落路径每次都用 defaultDocumentProfile 里的 `new Date().toISOString()`。
	profile.UpdatedAt = time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	profile.Seller = firstNonEmpty(letterheadCompanyName(letterhead), companyName(company))
	profile.SellerAddress = firstNonEmpty(letterheadAddress(letterhead), companyAddress(company))
	profile.SellerContact = letterheadContact(letterhead)
	profile.SellerPhone = firstNonEmpty(letterheadPhone(letterhead), companyPhone(company))
	profile.SellerEmail = firstNonEmpty(letterheadEmail(letterhead), companyEmail(company))
	profile.SellerWebsite = firstNonEmpty(letterheadWebsite(letterhead), companyWebsite(company))
	profile.SellerTaxNo = letterheadTaxNo(letterhead)
	profile.BankInfo = letterheadBankInfo(letterhead)
	profile.LetterheadID = letterheadID(letterhead)
	profile.StampID = firstNonEmpty(letterheadStampID(letterhead), stampID(stamp))
	profile.SignatureID = firstNonEmpty(letterheadSignatureID(letterhead), signatureID(signature))
	resp.Profile = profile
	return resp, nil
}

// baseDefaultProfile 对齐 Node defaultDocumentProfile：返回带基础默认值的档案。
func baseDefaultProfile(teamID string) dto.DocumentDefaultProfile {
	return dto.DocumentDefaultProfile{
		TeamID:         teamID,
		Currency:       defaultDocCurrency,
		Incoterm:       defaultDocIncoterm,
		PaymentTerm:    defaultDocPaymentTerm,
		ShippingMethod: defaultDocShippingMethod,
		Language:       defaultDocLanguage,
		TemplateStyle:  defaultDocTemplateStyle,
		ValidityDays:   0,
	}
}

// savedProfileToResponse 把已保存的档案转成响应：空列给 ""，默认列给默认值。
func savedProfileToResponse(p *model.DocumentDefaultProfile) dto.DocumentDefaultProfile {
	return dto.DocumentDefaultProfile{
		TeamID:               p.TeamID,
		Seller:               derefString(p.Seller),
		BrandMarkText:        derefString(p.BrandMarkText),
		SellerAddress:        derefString(p.SellerAddress),
		SellerContact:        derefString(p.SellerContact),
		SellerPhone:          derefString(p.SellerPhone),
		SellerEmail:          derefString(p.SellerEmail),
		SellerWebsite:        derefString(p.SellerWebsite),
		SellerTaxNo:          derefString(p.SellerTaxNo),
		BankInfo:             derefString(p.BankInfo),
		Currency:             defaultString(p.Currency, defaultDocCurrency),
		Incoterm:             defaultString(p.Incoterm, defaultDocIncoterm),
		PaymentTerm:          defaultString(p.PaymentTerm, defaultDocPaymentTerm),
		ShippingMethod:       defaultString(p.ShippingMethod, defaultDocShippingMethod),
		PortLoading:          derefString(p.PortLoading),
		ValidityDays:         p.ValidityDays,
		Notes:                derefString(p.Notes),
		Language:             defaultString(p.Language, defaultDocLanguage),
		TemplateStyle:        defaultString(p.TemplateStyle, defaultDocTemplateStyle),
		LetterheadID:         derefString(p.LetterheadID),
		StampID:              derefString(p.StampID),
		SignatureID:          derefString(p.SignatureID),
		IncludeProductImages: p.IncludeProductImages,
		UpdatedBy:            derefString(p.UpdatedBy),
		UpdatedAt:            formatOptionalTimeOrEmpty(p.UpdatedAt),
	}
}

// letterheadToResponse 把抬头模型转成响应：空列给 ""，JSON 列解析并做非法值回落。
func letterheadToResponse(l *model.DocumentLetterhead) dto.DocumentLetterheadResponse {
	out := dto.DocumentLetterheadResponse{
		ID:                 l.ID,
		TeamID:             l.TeamID,
		Name:               l.AssetName,
		CompanyName:        l.CompanyName,
		Address:            derefString(l.Address),
		Phone:              derefString(l.Phone),
		Email:              derefString(l.Email),
		Website:            derefString(l.Website),
		BankInfo:           derefString(l.BankInfo),
		Contact:            derefString(l.Contact),
		TaxNo:              derefString(l.TaxNo),
		LogoURL:            derefString(l.LogoURL),
		MatchCountries:     parseJSONStringArray(l.MatchCountriesJSON),
		MatchCurrencies:    parseJSONStringArray(l.MatchCurrenciesJSON),
		MatchDocumentTypes: parseJSONStringArray(l.MatchDocumentTypesJSON),
		MatchPriority:      l.MatchPriority,
		StampID:            derefString(l.StampID),
		SignatureID:        derefString(l.SignatureID),
		IsDefault:          l.IsDefault,
		Enabled:            l.Enabled,
		UpdatedBy:          derefString(l.UpdatedBy),
		UpdatedAt:          formatOptionalTimeOrEmpty(l.UpdatedAt),
	}
	if p := normalizePlacement(l.LogoPlacementJSON); p != nil {
		out.LogoPlacement = p
	}
	if placements := normalizeLogoPlacements(l.LogoPlacementsJSON); len(placements) > 0 {
		out.LogoPlacements = placements
	}
	return out
}

// stampToResponse 把印章模型转成响应。
func stampToResponse(s *model.DocumentStamp) dto.DocumentStampResponse {
	return dto.DocumentStampResponse{
		ID:        s.ID,
		TeamID:    s.TeamID,
		Name:      s.AssetName,
		ImageURL:  s.ImageURL,
		Placement: normalizePlacement(s.PlacementJSON),
		IsDefault: s.IsDefault,
		Enabled:   s.Enabled,
		UpdatedBy: derefString(s.UpdatedBy),
		UpdatedAt: formatOptionalTimeOrEmpty(s.UpdatedAt),
	}
}

// signatureToResponse 把签名模型转成响应。
func signatureToResponse(s *model.DocumentSignature) dto.DocumentSignatureResponse {
	return dto.DocumentSignatureResponse{
		ID:          s.ID,
		TeamID:      s.TeamID,
		Name:        s.AssetName,
		SignerName:  derefString(s.SignerName),
		SignerTitle: derefString(s.SignerTitle),
		ImageURL:    s.ImageURL,
		IsDefault:   s.IsDefault,
		Enabled:     s.Enabled,
		UpdatedBy:   derefString(s.UpdatedBy),
		UpdatedAt:   formatOptionalTimeOrEmpty(s.UpdatedAt),
	}
}

// normalizePlacement 解析摆放参数，任一字段非法就整块回落到默认值（对齐 Node 的
// normalizeDocumentAssetPlacement：非法值整体回落，不做逐字段合并）。
func normalizePlacement(raw *string) *dto.DocumentAssetPlacement {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil
	}
	var p dto.DocumentAssetPlacement
	if err := json.Unmarshal([]byte(*raw), &p); err != nil {
		return nil
	}
	if !documentAssetHorizontalValues[p.Horizontal] || !documentAssetVerticalValues[p.Vertical] {
		fallback := defaultDocumentAssetPlacement()
		return &fallback
	}
	if p.Scale <= 0 {
		p.Scale = 1
	}
	return &p
}

// normalizeLogoPlacements 解析多图摆放参数：整份按 key 逐项规范化，非法项丢弃。
func normalizeLogoPlacements(raw *string) map[string]dto.DocumentAssetPlacement {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil
	}
	var parsed map[string]json.RawMessage
	if err := json.Unmarshal([]byte(*raw), &parsed); err != nil || len(parsed) == 0 {
		return nil
	}
	out := make(map[string]dto.DocumentAssetPlacement, len(parsed))
	for key, value := range parsed {
		s := string(value)
		if p := normalizePlacement(&s); p != nil {
			out[key] = *p
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// parseJSONStringArray 解析字符串数组列：空值或非法 JSON 回空数组（对齐 Node parseJsonArray 的数组形态）。
func parseJSONStringArray(raw *string) []string {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return []string{}
	}
	var list []string
	if err := json.Unmarshal([]byte(*raw), &list); err != nil {
		return []string{}
	}
	if list == nil {
		return []string{}
	}
	return list
}

// pickDefaultEnabledLetterhead 取「启用且默认」的抬头，找不到则取第一个启用抬头（Node 行为）。
func pickDefaultEnabledLetterhead(list []model.DocumentLetterhead) *model.DocumentLetterhead {
	var first *model.DocumentLetterhead
	for i := range list {
		if !list[i].Enabled {
			continue
		}
		if list[i].IsDefault {
			return &list[i]
		}
		if first == nil {
			first = &list[i]
		}
	}
	return first
}

// hasSettingsManage 复刻 Node hasIamPermission(user, "system.settings.manage")：
//   - 自定义 IAM 权限非空时，只看权限码下有没有作用域；
//   - 否则按 legacy 角色推导（system.settings.manage 只在 admin 下可达）。
//
// 注意：Node 这里直接返回 legacyPermissionScope(...)，没有 super_admin 的额外放行，
// 而 Go 的 legacyPermissionScope 对 super_admin 与 admin 同分支，因此行为一致。
func hasSettingsManage(actor *ctxs.Principal) bool {
	if actor == nil || actor.User == nil {
		return false
	}
	if actor.User.IamPermissions != nil {
		return len(actor.User.IamPermissions[settingsManagePermission]) > 0
	}
	return legacyPermissionScope(actor.Role, settingsManagePermission) != ""
}

// settingsManagePermission 是「系统设置管理」的权限码，与 Node 的字符串一字不差。
const settingsManagePermission = "system.settings.manage"

// 下面一组取值函数把「可空指针 → 字符串」收在一处，写默认抬头拼接时不必反复判空。
func companyName(p *model.CompanyProfile) string {
	if p == nil {
		return ""
	}
	return derefString(p.CompanyName)
}

func companyAddress(p *model.CompanyProfile) string {
	if p == nil {
		return ""
	}
	return derefString(p.Address)
}

func companyPhone(p *model.CompanyProfile) string {
	if p == nil {
		return ""
	}
	return derefString(p.Phone)
}

func companyEmail(p *model.CompanyProfile) string {
	if p == nil {
		return ""
	}
	return derefString(p.Email)
}

func companyWebsite(p *model.CompanyProfile) string {
	if p == nil {
		return ""
	}
	return derefString(p.Website)
}

func letterheadCompanyName(p *model.DocumentLetterhead) string {
	if p == nil {
		return ""
	}
	return p.CompanyName
}

func letterheadAddress(p *model.DocumentLetterhead) string {
	if p == nil {
		return ""
	}
	return derefString(p.Address)
}

func letterheadContact(p *model.DocumentLetterhead) string {
	if p == nil {
		return ""
	}
	return derefString(p.Contact)
}

func letterheadPhone(p *model.DocumentLetterhead) string {
	if p == nil {
		return ""
	}
	return derefString(p.Phone)
}

func letterheadEmail(p *model.DocumentLetterhead) string {
	if p == nil {
		return ""
	}
	return derefString(p.Email)
}

func letterheadWebsite(p *model.DocumentLetterhead) string {
	if p == nil {
		return ""
	}
	return derefString(p.Website)
}

func letterheadTaxNo(p *model.DocumentLetterhead) string {
	if p == nil {
		return ""
	}
	return derefString(p.TaxNo)
}

func letterheadBankInfo(p *model.DocumentLetterhead) string {
	if p == nil {
		return ""
	}
	return derefString(p.BankInfo)
}

func letterheadID(p *model.DocumentLetterhead) string {
	if p == nil {
		return ""
	}
	return p.ID
}

func letterheadStampID(p *model.DocumentLetterhead) string {
	if p == nil {
		return ""
	}
	return derefString(p.StampID)
}

func letterheadSignatureID(p *model.DocumentLetterhead) string {
	if p == nil {
		return ""
	}
	return derefString(p.SignatureID)
}

func stampID(p *model.DocumentStamp) string {
	if p == nil {
		return ""
	}
	return p.ID
}

func signatureID(p *model.DocumentSignature) string {
	if p == nil {
		return ""
	}
	return p.ID
}

// sortAssetList 按「默认优先、更新时间倒序」原地稳定排序，n<2 时直接返回。
func sortAssetList[T any](list []T, key func(T) (bool, string), set func(i int, v T)) {
	if len(list) < 2 {
		return
	}
	sort.SliceStable(list, func(i, j int) bool {
		di, ui := key(list[i])
		dj, uj := key(list[j])
		if di != dj {
			return di
		}
		return ui > uj
	})
	for i, v := range list {
		set(i, v)
	}
}
