package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"example.com/app/internal/infra/excel"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/authz"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// CustomsExportService 是报关资料 Excel 导出的业务入口。
type CustomsExportService interface {
	// Export 校验报关资料与关联实体，生成 xlsx 并落一条导入导出任务记录；
	// 返回文件字节、Content-Disposition 值与任务记录。
	Export(ctx context.Context, actor *ctxs.Principal, doc *model.CustomsDocumentExportInput) ([]byte, string, *model.ImportExportJob, error)
}

type customsExportService struct {
	deals     repository.DealRepository
	customers repository.CustomerRepository
	jobs      repository.ImportExportJobRepository
}

// NewCustomsExportService 构造报关资料导出服务。
func NewCustomsExportService(
	deals repository.DealRepository,
	customers repository.CustomerRepository,
	jobs repository.ImportExportJobRepository,
) CustomsExportService {
	return &customsExportService{deals: deals, customers: customers, jobs: jobs}
}

// Export 复刻 Node POST /api/customs-documents/export（routes/trade-documents.ts:2186）：
//
//   - body 无 customsDocument / dealId → 400「报关资料数据不完整」（handler 层判）；
//   - 商机不存在或 canSeeOwner 不过 → 404「商机不存在」；
//   - 客户不存在（customer.id === customsDocument.customerId && === deal.customerId
//     && canSeeOwner 三条同时成立才算找到）→ 404「客户不存在」；
//   - 缺失字段 → 422「请先补齐：…」（文案在 handler 拼，这里回 issues）。
func (s *customsExportService) Export(
	ctx context.Context, actor *ctxs.Principal, doc *model.CustomsDocumentExportInput,
) ([]byte, string, *model.ImportExportJob, error) {
	if actor == nil {
		return nil, "", nil, errs.ErrUnauthorized
	}

	deal, err := s.deals.GetByID(ctx, doc.DealID)
	if err != nil || !authz.CanSeeOwner(actor, deal.OwnerID, deal.TeamID) {
		return nil, "", nil, errs.ErrNotFound.WithMsg("商机不存在")
	}

	customer, err := s.customers.GetByID(ctx, doc.CustomerID)
	if err != nil ||
		customer.ID != deal.CustomerID ||
		!authz.CanSeeOwner(actor, customer.OwnerID, customer.TeamID) {
		return nil, "", nil, errs.ErrNotFound.WithMsg("客户不存在")
	}

	input := customsDocumentToExcelInput(doc)
	if issues := excel.ExportIssues(input); len(issues) > 0 {
		return nil, "", nil, errs.New(422, customsExportIssueMessage(issues)).
			WithCode("CUSTOMS_EXPORT_INCOMPLETE")
	}

	buf, err := excel.ExportCustomsWorkbook(input)
	if err != nil {
		return nil, "", nil, errs.Wrap(err, 500, "导出失败")
	}

	job := &model.ImportExportJob{
		ID:         fmt.Sprintf("io_customs_export_%d", time.Now().UnixMilli()),
		Name:       fmt.Sprintf("报关资料导出：%s", customer.Company),
		Type:       "export",
		RowsCount:  intPtrV(len(input.Items)),
		Status:     strPtrV("done"),
		OperatorID: strPtrV(actor.UserID),
		CreatedAt:  strPtrV(currentMinuteText(time.Now())),
	}
	if err := s.jobs.Create(ctx, job); err != nil {
		return nil, "", nil, errs.Wrap(err, 500, "记录导出任务失败")
	}

	downloadName := fmt.Sprintf("%s-报关资料-%s.xlsx", customer.Company, input.IssueDate)
	return buf, fmt.Sprintf(
		`attachment; filename="customs-%s.xlsx"; filename*=UTF-8''%s`,
		input.IssueDate, url.PathEscape(downloadName),
	), job, nil
}

// customsExportIssueMessage 复刻 Node 的 422 文案：前 4 项顿号拼接，
// 超过 4 项追加「等N项」。
func customsExportIssueMessage(issues []string) string {
	head := issues
	if len(head) > 4 {
		head = head[:4]
	}
	msg := fmt.Sprintf("请先补齐：%s", strings.Join(head, "、"))
	if len(issues) > 4 {
		msg += fmt.Sprintf(" 等%d项", len(issues))
	}
	return msg
}

// customsDocumentToExcelInput 把请求体里的报关资料映射成 excel 输入。
// 数值字段经 JSON 弱类型容错（字符串数字也能解析，对齐 JS Number() 行为）。
func customsDocumentToExcelInput(doc *model.CustomsDocumentExportInput) *excel.CustomsDocument {
	items := make([]excel.CustomsItem, 0, len(doc.Items))
	for _, it := range doc.Items {
		items = append(items, excel.CustomsItem{
			Product:        it.Product,
			ProductEnglish: it.ProductEnglish,
			Model:          it.Model,
			HsCode:         it.HsCode,
			InspectionCode: it.InspectionCode,
			Brand:          it.Brand,
			BrandType:      it.BrandType,
			ExportBenefit:  it.ExportBenefit,
			Quantity:       jsonNumber(it.Quantity),
			Unit:           it.Unit,
			UnitPrice:      jsonNumber(it.UnitPrice),
			OriginCountry:  it.OriginCountry,
			WeightKg:       jsonNumber(it.WeightKg),
			PackageCount:   jsonNumber(it.PackageCount),
		})
	}
	return &excel.CustomsDocument{
		Number:             doc.Number,
		IssueDate:          doc.IssueDate,
		Shipper:            doc.Shipper,
		ShipperAddress:     doc.ShipperAddress,
		ShipperTaxNo:       doc.ShipperTaxNo,
		Consignee:          doc.Consignee,
		ConsigneeAddress:   doc.ConsigneeAddress,
		Manufacturer:       doc.Manufacturer,
		ManufacturerTaxNo:  doc.ManufacturerTaxNo,
		TransportMode:      doc.TransportMode,
		VesselName:         doc.VesselName,
		ExitPort:           doc.ExitPort,
		ExitDate:           doc.ExitDate,
		TradeMode:          doc.TradeMode,
		SupervisionMode:    doc.SupervisionMode,
		TradeCountry:       doc.TradeCountry,
		DestinationCountry: doc.DestinationCountry,
		PackageType:        doc.PackageType,
		PackageCount:       jsonNumber(doc.PackageCount),
		GrossWeight:        jsonNumber(doc.GrossWeight),
		NetWeight:          jsonNumber(doc.NetWeight),
		TradeMethod:        doc.TradeMethod,
		ContractNo:         doc.ContractNo,
		Currency:           doc.Currency,
		Incoterm:           doc.Incoterm,
		PaymentTerm:        doc.PaymentTerm,
		Items:              items,
	}
}

// jsonNumber 把 json.Number 弱转 float64：空串/非法值回 0（对齐 JS Number(x||0)）。
func jsonNumber(n json.Number) float64 {
	f, err := n.Float64()
	if err != nil {
		return 0
	}
	return f
}

// strPtrV 取字符串指针（reminder_write.go 的 intPtrV 姊妹函数）。
func strPtrV(s string) *string { return &s }
