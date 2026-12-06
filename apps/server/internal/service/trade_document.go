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
	"example.com/app/internal/pkg/authz"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// 单证列表的条数上限，与 Node GET /api/trade-documents 一致：
// 不带 orderId 时取最近 9 条（首页卡片），带 orderId 时取该订单最近 100 条。
const (
	tradeDocumentsRecentLimit = 9
	tradeDocumentsOrderLimit  = 100
)

// TradeDocumentService 是单证列表的业务入口。
type TradeDocumentService interface {
	// List 返回当前身份可见的单证；orderID 非空时只返回该订单下的。
	List(ctx context.Context, actor *ctxs.Principal, orderID string) (*dto.TradeDocumentsListResponse, error)
}

type tradeDocumentService struct {
	documents repository.TradeDocumentRepository
}

// NewTradeDocumentService 构造单证服务。
func NewTradeDocumentService(documents repository.TradeDocumentRepository) TradeDocumentService {
	return &tradeDocumentService{documents: documents}
}

// List 移植 Node 的 GET /api/trade-documents（packages/backend/src/routes/trade-documents.ts:2052）：
// 团队全集 → canSeeOwner 过滤 → 可选 orderId 过滤 → updatedAt 倒序 → 截断 9 / 100 条。
// 平台身份看不到任何公司业务数据，直接返回空列表。
func (s *tradeDocumentService) List(ctx context.Context, actor *ctxs.Principal, orderID string) (*dto.TradeDocumentsListResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	resp := &dto.TradeDocumentsListResponse{Documents: []dto.TradeDocumentResponse{}}
	if authz.IsPlatformIdentity(actor) {
		return resp, nil
	}

	teamID := actor.TeamID()
	if teamID == "" {
		return resp, nil
	}
	all, err := s.documents.ListByTeam(ctx, teamID)
	if err != nil {
		return nil, fmt.Errorf("读取单证列表: %w", err)
	}

	// 仓储已按 updated_at DESC 取出，这里只保持顺序并叠加可见性与 orderId 过滤。
	// updatedAt 为空的排在最后：Node 的 localeCompare 把空串视为最小。
	visible := make([]model.TradeDocument, 0, len(all))
	for i := range all {
		doc := &all[i]
		if !authz.CanSeeOwner(actor, doc.OwnerID, doc.TeamID) {
			continue
		}
		if orderID != "" && derefString(doc.OrderID) != orderID {
			continue
		}
		visible = append(visible, *doc)
	}
	sort.SliceStable(visible, func(i, j int) bool {
		return updatedAtString(visible[i].UpdatedAt) > updatedAtString(visible[j].UpdatedAt)
	})

	limit := tradeDocumentsRecentLimit
	if orderID != "" {
		limit = tradeDocumentsOrderLimit
	}
	if len(visible) > limit {
		visible = visible[:limit]
	}

	out := make([]dto.TradeDocumentResponse, 0, len(visible))
	for i := range visible {
		out = append(out, tradeDocumentToResponse(&visible[i]))
	}
	resp.Documents = out
	return resp, nil
}

// tradeDocumentToResponse 复刻 Node loadTradeDocuments 的兜底口径：
//   - 恒有键、空值为 ""：brandMarkText / sellerContact / sellerPhone / sellerEmail / sellerWebsite /
//     sellerTaxNo；language → "EN"、templateStyle → "rose"、status → "draft"；
//   - 恒有键、无值为 null（Node 不兜底）：issueDate / buyer / buyerAddress / buyerContact / seller /
//     sellerAddress / currency / incoterm / paymentTerm / shippingMethod / portLoading / portDischarge /
//     validityDate / bankInfo / notes / approvedAt / updatedAt；
//   - 无值时不出现该键（Node 的 `|| undefined`）：id 类的派生字段、letterheadId 等、approvedBy / approvalNote、
//     snapshot 与 templateData；
//   - audits / sendRecords / items 恒为数组（JSON 解析失败也回 []）。
func tradeDocumentToResponse(d *model.TradeDocument) dto.TradeDocumentResponse {
	return dto.TradeDocumentResponse{
		ID:         d.ID,
		CustomerID: derefString(d.CustomerID),
		DealID:     derefString(d.DealID),
		Revision:   d.Revision,

		DerivedFromDocumentID: optionalNonEmpty(derefString(d.DerivedFromDocumentID)),
		DerivedFromType:       optionalNonEmpty(derefString(d.DerivedFromType)),
		ImportAnalysisID:      optionalNonEmpty(derefString(d.ImportAnalysisID)),
		ImportSourceFileName:  optionalNonEmpty(derefString(d.ImportSourceFileName)),
		ImportSourceSHA256:    optionalNonEmpty(derefString(d.ImportSourceSHA256)),

		Type:   d.DocType,
		Title:  d.Title,
		Number: d.DocNumber,

		IssueDate:    d.IssueDate,
		Buyer:        d.Buyer,
		BuyerAddress: d.BuyerAddress,
		BuyerContact: d.BuyerContact,

		Seller:        d.Seller,
		BrandMarkText: derefString(d.BrandMarkText),
		SellerAddress: d.SellerAddress,
		SellerContact: derefString(d.SellerContact),
		SellerPhone:   derefString(d.SellerPhone),
		SellerEmail:   derefString(d.SellerEmail),
		SellerWebsite: derefString(d.SellerWebsite),
		SellerTaxNo:   derefString(d.SellerTaxNo),

		Currency:       d.Currency,
		Incoterm:       d.Incoterm,
		PaymentTerm:    d.PaymentTerm,
		ShippingMethod: d.ShippingMethod,
		PortLoading:    d.PortLoading,
		PortDischarge:  d.PortDischarge,
		ValidityDate:   d.ValidityDate,

		BankInfo:      d.BankInfo,
		Notes:         d.Notes,
		Language:      defaultString(d.Language, "EN"),
		TemplateStyle: defaultString(d.TemplateStyle, "rose"),
		Status:        defaultString(d.Status, "draft"),

		ApprovalNote: optionalNonEmpty(derefString(d.ApprovalNote)),
		ApprovedAt:   d.ApprovedAt,
		ApprovedBy:   optionalNonEmpty(derefString(d.ApprovedBy)),

		Audits:      parseJSONArray(d.AuditsJSON),
		SendRecords: parseJSONArray(d.SendRecordsJSON),

		LetterheadID: optionalNonEmpty(derefString(d.LetterheadID)),
		StampID:      optionalNonEmpty(derefString(d.StampID)),
		SignatureID:  optionalNonEmpty(derefString(d.SignatureID)),
		// Node 写的是 Boolean(row.include_product_images)：总有值，因此恒有键。
		IncludeProductImages: &d.IncludeProductImages,

		LetterheadSnapshot: parseJSONObject(d.LetterheadSnapshotJSON),
		StampSnapshot:      parseJSONObject(d.StampSnapshotJSON),
		SignatureSnapshot:  parseJSONObject(d.SignatureSnapshotJSON),
		TemplateData:       parseJSONObject(d.TemplateDataJSON),

		OwnerID:   optionalNonEmpty(d.OwnerID),
		TeamID:    optionalNonEmpty(d.TeamID),
		UpdatedAt: formatOptionalTime(d.UpdatedAt),

		Items: parseJSONArray(d.ItemsJSON),

		OrderID: optionalNonEmpty(derefString(d.OrderID)),
	}
}

// defaultString 对齐 Node 的 `row.x || "默认值"`。
func defaultString(v *string, fallback string) string {
	if v == nil || *v == "" {
		return fallback
	}
	return *v
}

// updatedAtString 把 updatedAt 转成可比较的字符串：无值为空串（排序时最小）。
// 用 RFC3339Nano 而不是 ISO 字符串，只是因为它是固定宽度可字典序比较。
func updatedAtString(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

// parseJSONObject 解析 JSON 文本列：无值或非法 JSON 回 nil（Node 里是 undefined，键不出现）。
func parseJSONObject(raw *string) *dto.TradeDocumentSnapshot {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil
	}
	var obj dto.TradeDocumentSnapshot
	if err := json.Unmarshal([]byte(*raw), &obj); err != nil {
		return nil
	}
	return &obj
}
