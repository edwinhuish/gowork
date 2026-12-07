// Package excel 封装 Excel 文件生成（excelize），当前只服务报关资料导出
// （Node customs-export.ts 的移植）。包内不做任何业务判断——校验与权限在
// service 层，这里只负责「给一份数据，还一份 xlsx 字节」。
//
// 移植保真约定：单元格内容、sheet 顺序、合并、列宽、行高、配色、斑马纹、
// 千分位格式逐项对照 Node customs-export.ts（xlsx-js-style → excelize）。
package excel

import (
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"
)

// 样式常量，与 Node customs-export.ts 的 STYLE_COLORS 一致。
const (
	colorNavy      = "1F365C"
	colorBrand     = "3157D5"
	colorTeal      = "0F766E"
	colorPaleBlue  = "EAF0FA"
	colorPaleTeal  = "EAF7F3"
	colorPaleAmber = "FFF4D6"
	colorStripe    = "F7F9FC"
	colorBorder    = "C9D3E2"
	colorText      = "1F2937"
	colorWhite     = "FFFFFF"
)

// guideItemCount 是填制规范 sheet 的固定条目数（Node GUIDE_ITEM_COUNT）。
const guideItemCount = 8

// CustomsItem 是报关明细行的输入：字段对齐 Node 的 TradeDocumentItem
// （只含导出用得到的键）。数值统一 float64，对齐 JS Number 的弱类型语义。
type CustomsItem struct {
	Product        string
	ProductEnglish string
	Model          string
	HsCode         string
	InspectionCode string
	Brand          string
	BrandType      string
	ExportBenefit  string
	Quantity       float64
	Unit           string
	UnitPrice      float64
	OriginCountry  string
	WeightKg       float64
	PackageCount   float64
}

// CustomsDocument 是报关资料导出的输入：字段对齐 Node 的 CustomsDocument
// （只含文件内容用得到的键；id/status/owner 等库内字段不参与文件）。
type CustomsDocument struct {
	Number             string
	IssueDate          string
	Shipper            string
	ShipperAddress     string
	ShipperTaxNo       string
	Consignee          string
	ConsigneeAddress   string
	Manufacturer       string
	ManufacturerTaxNo  string
	TransportMode      string
	VesselName         string
	ExitPort           string
	ExitDate           string
	TradeMode          string
	SupervisionMode    string
	TradeCountry       string
	DestinationCountry string
	PackageType        string
	PackageCount       float64
	GrossWeight        float64
	NetWeight          float64
	TradeMethod        string
	ContractNo         string
	Currency           string
	Incoterm           string
	PaymentTerm        string
	Items              []CustomsItem
}

// ExportIssues 复刻 Node customsDocumentExportIssues：返回缺失字段的中文标签
// 列表，顺序与 Node 的 requiredText 数组一致。
func ExportIssues(doc *CustomsDocument) []string {
	var issues []string
	required := []struct {
		label string
		value string
	}{
		{"境内发货人", doc.Shipper},
		{"发货人地址", doc.ShipperAddress},
		{"发货人统一社会信用代码", doc.ShipperTaxNo},
		{"生产销售单位", doc.Manufacturer},
		{"生产销售单位统一社会信用代码", doc.ManufacturerTaxNo},
		{"境外收货人", doc.Consignee},
		{"收货人地址", doc.ConsigneeAddress},
		{"出境口岸", doc.ExitPort},
		{"运抵国", doc.DestinationCountry},
		{"合同号", doc.ContractNo},
		{"付款条件", doc.PaymentTerm},
	}
	for _, r := range required {
		if strings.TrimSpace(r.value) == "" {
			issues = append(issues, r.label)
		}
	}
	if doc.PackageCount <= 0 {
		issues = append(issues, "包装件数")
	}
	if doc.GrossWeight <= 0 {
		issues = append(issues, "总毛重")
	}
	if doc.NetWeight <= 0 {
		issues = append(issues, "总净重")
	}
	if len(doc.Items) == 0 {
		issues = append(issues, "货物明细")
		return issues
	}
	for i, item := range doc.Items {
		prefix := fmt.Sprintf("第%d行", i+1)
		if strings.TrimSpace(item.Product) == "" {
			issues = append(issues, prefix+"品名")
		}
		if strings.TrimSpace(item.HsCode) == "" {
			issues = append(issues, prefix+"HS编码")
		}
		if item.Quantity <= 0 {
			issues = append(issues, prefix+"数量")
		}
		if strings.TrimSpace(item.Unit) == "" {
			issues = append(issues, prefix+"单位")
		}
		if item.WeightKg <= 0 {
			issues = append(issues, prefix+"重量")
		}
		if item.PackageCount <= 0 {
			issues = append(issues, prefix+"包装数")
		}
	}
	return issues
}

// ExportCustomsWorkbook 生成报关资料 xlsx。7 个 sheet 与顺序同 Node
// exportCustomsDocumentToExcel：报关单、申报要素、发票、箱单、合同、委托书、填制规范。
// 所有单元格均为纯值（无公式），总价/合计在 Go 中预计算后写入。
func ExportCustomsWorkbook(doc *CustomsDocument) ([]byte, error) {
	f := excelize.NewFile()
	// 默认 sheet 改名为第一个业务表，避免留下空的 Sheet1。
	if err := f.SetSheetName("Sheet1", "报关单"); err != nil {
		return nil, err
	}

	builders := []struct {
		sheet string
		build func(*CustomsDocument) *sheetSpec
	}{
		{"报关单", declarationSheet},
		{"申报要素", declarationElementsSheet},
		{"发票", invoiceSheet},
		{"箱单", packingListSheet},
		{"合同", contractSheet},
		{"委托书", authorizationSheet},
		{"填制规范", guideSheet},
	}
	for i, b := range builders {
		if i > 0 {
			if _, err := f.NewSheet(b.sheet); err != nil {
				return nil, err
			}
		}
		if err := writeSheet(f, b.sheet, b.build(doc)); err != nil {
			return nil, err
		}
	}

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, fmt.Errorf("生成 xlsx: %w", err)
	}
	return buf.Bytes(), nil
}

// sheetSpec 是一个 sheet 的完整描述：AOA 数据 + 呈现参数（对齐 Node
// applySheetPresentation 的调用入参，行号均为 1-based）。
type sheetSpec struct {
	rows        [][]any
	widths      []float64
	titleRows   []int
	sectionRows []int
	headerRows  []int
	labelRows   []int
	warningRows []int
	totalRows   []int
	dataRows    [2]int          // 数据行起止（含端点）；零值表示无数据行
	numFmtRows  [2]int          // 千分位格式的行范围；零值表示无
	numFmtCols  []int           // 千分位格式的列（1-based）
	rowHeights  map[int]float64 // 特殊行高，缺省 22
	merges      []string
	orientation string
}

// writeSheet 把 AOA 数据与样式写进一个 sheet。样式叠加顺序与 Node 一致：
// 先全表基础样式，再按 斑马纹 → label → warning → total → section → header → title 覆盖。
func writeSheet(f *excelize.File, sheet string, spec *sheetSpec) error {
	for r, row := range spec.rows {
		for c, v := range row {
			cell, _ := excelize.CoordinatesToCellName(c+1, r+1)
			if v == nil {
				v = "" // 空单元格落空串占位，样式由下方统一覆盖
			}
			if err := f.SetCellValue(sheet, cell, v); err != nil {
				return err
			}
		}
	}

	for i, w := range spec.widths {
		col, _ := excelize.ColumnNumberToName(i + 1)
		if err := f.SetColWidth(sheet, col, col, w); err != nil {
			return err
		}
	}
	for _, m := range spec.merges {
		start, end, _ := strings.Cut(m, ":")
		if err := f.MergeCell(sheet, start, end); err != nil {
			return err
		}
	}
	if err := f.SetPageLayout(sheet, &excelize.PageLayoutOptions{
		Orientation: &spec.orientation,
		FitToWidth:  intPtr(1),
		FitToHeight: intPtr(0),
		Size:        intPtr(9), // A4
	}); err != nil {
		return err
	}
	if err := f.SetSheetProps(sheet, &excelize.SheetPropsOptions{FitToPage: boolPtr(true)}); err != nil {
		return err
	}

	// 行高与基础单元格样式：全部行 22（特殊行后置覆盖）、Arial 10、白底、
	// 垂直居中、wrap、四边细边框——对齐 Node applySheetPresentation 的基础循环。
	baseID, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Family: "Arial", Size: 10, Color: colorText},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{colorWhite}},
		Alignment: &excelize.Alignment{Vertical: "center", WrapText: true},
		Border:    thinBorders(),
	})
	if err != nil {
		return err
	}
	for r := 1; r <= len(spec.rows); r++ {
		h := 22.0
		if spec.rowHeights != nil {
			if v, ok := spec.rowHeights[r]; ok {
				h = v
			}
		}
		if err := f.SetRowHeight(sheet, r, h); err != nil {
			return err
		}
		for c := 1; c <= len(spec.widths); c++ {
			cell, _ := excelize.CoordinatesToCellName(c, r)
			if err := f.SetCellStyle(sheet, cell, cell, baseID); err != nil {
				return err
			}
		}
	}

	// 特殊行样式（每档一个 style，整行覆盖）。
	apply := func(rows []int, o styleOpts) error {
		return rowStyle(f, sheet, rows, len(spec.widths), o)
	}
	// 斑马纹：奇数偏移行（Node (row-start)%2===1）。
	if spec.dataRows != [2]int{} {
		for r := spec.dataRows[0]; r <= spec.dataRows[1]; r++ {
			if (r-spec.dataRows[0])%2 == 1 {
				if err := apply([]int{r}, styleOpts{fill: colorStripe}); err != nil {
					return err
				}
			}
		}
	}
	if err := apply(spec.labelRows, styleOpts{fill: colorPaleBlue, bold: true}); err != nil {
		return err
	}
	if err := apply(spec.warningRows, styleOpts{fill: colorPaleAmber, color: "805A00"}); err != nil {
		return err
	}
	if err := apply(spec.totalRows, styleOpts{fill: colorPaleTeal, bold: true}); err != nil {
		return err
	}
	if err := apply(spec.sectionRows, styleOpts{fill: colorTeal, color: colorWhite, bold: true, center: true, height: 25}); err != nil {
		return err
	}
	if err := apply(spec.headerRows, styleOpts{fill: colorBrand, color: colorWhite, bold: true, center: true, height: 28}); err != nil {
		return err
	}
	if err := apply(spec.titleRows, styleOpts{fill: colorNavy, color: colorWhite, bold: true, center: true, height: 34, size: 17}); err != nil {
		return err
	}

	// 千分位数字格式：只挂在数值单元格上（对齐 Node cell.z = "#,##0.00"）。
	if spec.numFmtRows != [2]int{} {
		fmtID, err := f.NewStyle(&excelize.Style{CustomNumFmt: strPtr("#,##0.00")})
		if err != nil {
			return err
		}
		for r := spec.numFmtRows[0]; r <= spec.numFmtRows[1]; r++ {
			for _, col := range spec.numFmtCols {
				cell, _ := excelize.CoordinatesToCellName(col, r)
				v, err := f.GetCellValue(sheet, cell)
				if err != nil || v == "" {
					continue
				}
				// GetCellValue 对整数返回 "10"、小数返回 "10.5"；非数值（文本）跳过。
				if isNumericCell(v) {
					if err := f.SetCellStyle(sheet, cell, cell, fmtID); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

// styleOpts 是特殊行样式的参数（对齐 Node styleRow 的 options）。
type styleOpts struct {
	fill   string
	color  string
	bold   bool
	center bool
	height float64
	size   int
}

// rowStyle 给整行落覆盖样式；height>0 时同时改行高。
func rowStyle(f *excelize.File, sheet string, rows []int, cols int, o styleOpts) error {
	if len(rows) == 0 {
		return nil
	}
	if o.height > 0 {
		for _, r := range rows {
			if err := f.SetRowHeight(sheet, r, o.height); err != nil {
				return err
			}
		}
	}
	color := o.color
	if color == "" {
		color = colorText
	}
	halign := "left"
	if o.center {
		halign = "center"
	}
	size := 10.0
	if o.size > 0 {
		size = float64(o.size)
	}
	styleID, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Family: "Arial", Size: size, Bold: o.bold, Color: color},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{fillOr(o.fill, colorWhite)}},
		Alignment: &excelize.Alignment{Vertical: "center", Horizontal: halign, WrapText: true},
		Border:    thinBorders(),
	})
	if err != nil {
		return err
	}
	for _, r := range rows {
		for c := 1; c <= cols; c++ {
			cell, _ := excelize.CoordinatesToCellName(c, r)
			if err := f.SetCellStyle(sheet, cell, cell, styleID); err != nil {
				return err
			}
		}
	}
	return nil
}

func thinBorders() []excelize.Border {
	return []excelize.Border{
		{Type: "top", Style: 1, Color: colorBorder},
		{Type: "right", Style: 1, Color: colorBorder},
		{Type: "bottom", Style: 1, Color: colorBorder},
		{Type: "left", Style: 1, Color: colorBorder},
	}
}

// ---- 7 个 sheet 构建函数：内容逐项对照 Node customs-export.ts ----

// declarationSheet 报关单 — 9 列（序号~原产国），无备注列。
func declarationSheet(doc *CustomsDocument) *sheetSpec {
	itemCount := len(doc.Items)
	rows := [][]any{
		{"中华人民共和国海关出口货物报关单"},
		{"境内发货人", "", "统一社会信用代码", "", "运输方式", "", "运输工具/航次", "", "出境口岸"},
		{doc.Shipper, "", doc.ShipperTaxNo, "", doc.TransportMode, "", doc.VesselName, "", doc.ExitPort},
		{"境外收货人", "", "收货人地址", "", "贸易国（地区）", "", "运抵国（地区）", "", "监管方式"},
		{doc.Consignee, "", doc.ConsigneeAddress, "", doc.TradeCountry, "", doc.DestinationCountry, "", doc.TradeMode},
		{"生产销售单位", "", "统一社会信用代码", "", "合同协议号", "", "成交方式", "", "付款条件"},
		{doc.Manufacturer, "", doc.ManufacturerTaxNo, "", doc.ContractNo, "", doc.TradeMethod, "", doc.PaymentTerm},
		{"包装种类", "", "件数", "", "毛重（千克）", "", "净重（千克）", "", "币制"},
		{doc.PackageType, "", doc.PackageCount, "", doc.GrossWeight, "", doc.NetWeight, "", doc.Currency},
		[]any{},
		{"序号", "商品编号", "商品名称", "规格型号", "数量", "单位", "单价", "总价", "原产国"},
	}
	quantityTotal, amountTotal := 0.0, 0.0
	for i, item := range doc.Items {
		quantityTotal += item.Quantity
		amountTotal += item.Quantity * item.UnitPrice
		rows = append(rows, []any{
			i + 1,
			item.HsCode,
			item.Product,
			item.Model,
			item.Quantity,
			item.Unit,
			item.UnitPrice,
			item.Quantity * item.UnitPrice, // 总价预计算
			strOr(item.OriginCountry, "中国"),
		})
	}
	rows = append(rows, []any{"合计", "", "", "", quantityTotal, "", "", amountTotal, ""})

	return &sheetSpec{
		rows: rows,
		// 列宽/行样式参数照抄 Node applySheetPresentation 调用。
		widths:     []float64{10, 18, 22, 18, 10, 10, 12, 14, 14},
		titleRows:  []int{1},
		labelRows:  []int{2, 4, 6, 8},
		headerRows: []int{11},
		dataRows:   [2]int{12, 11 + itemCount},
		totalRows:  []int{12 + itemCount},
		numFmtRows: [2]int{12, 12 + itemCount},
		numFmtCols: []int{5, 7, 8},
		merges: mergeRanges("A1:I1",
			"A2:B2", "C2:D2", "E2:F2", "G2:H2",
			"A3:B3", "C3:D3", "E3:F3", "G3:H3",
			"A4:B4", "C4:D4", "E4:F4", "G4:H4",
			"A5:B5", "C5:D5", "E5:F5", "G5:H5",
			"A6:B6", "C6:D6", "E6:F6", "G6:H6",
			"A7:B7", "C7:D7", "E7:F7", "G7:H7",
			"A8:B8", "C8:D8", "E8:F8", "G8:H8",
			"A9:B9", "C9:D9", "E9:F9", "G9:H9"),
		orientation: "landscape",
	}
}

// declarationElementsSheet 申报要素 — 8 列（序号~出口享惠），无其他申报要素列。
func declarationElementsSheet(doc *CustomsDocument) *sheetSpec {
	itemCount := len(doc.Items)
	rows := [][]any{
		{"申报要素 / DECLARATION ELEMENTS"},
		{"注意：产品或包装上有明显的logo、带R、TM标识的商标必须申报为品牌"},
		{"申报的牌子型号要在产品或包装上有一模一样显示"},
		[]any{},
		{"商品申报要素"},
		{"序号", "品名", "海关HS编码", "检疫附加码", "品牌", "型号", "品牌类型", "出口享惠情况"},
	}
	for i, item := range doc.Items {
		rows = append(rows, []any{
			i + 1,
			item.Product,
			item.HsCode,
			item.InspectionCode,
			strOr(item.Brand, "无品牌"),
			item.Model,
			strOr(item.BrandType, "无品牌"),
			strOr(item.ExportBenefit, "不享惠"),
		})
	}
	return &sheetSpec{
		rows:        rows,
		widths:      []float64{8, 24, 16, 14, 14, 16, 14, 14},
		titleRows:   []int{1},
		sectionRows: []int{5},
		warningRows: []int{2, 3},
		headerRows:  []int{6},
		dataRows:    [2]int{7, 6 + itemCount},
		merges:      []string{"A1:H1", "A2:H2", "A3:H3", "A5:H5"},
		orientation: "landscape",
	}
}

// invoiceSheet 商业发票 — 贸易术语用 incoterm。
func invoiceSheet(doc *CustomsDocument) *sheetSpec {
	itemCount := len(doc.Items)
	rows := [][]any{
		{"商业发票 COMMERCIAL INVOICE"},
		{"卖方 Seller", doc.Shipper, "", "", "发票号 Invoice No.", doc.ContractNo, ""},
		{"卖方地址 Address", doc.ShipperAddress, "", "", "日期 Date", doc.IssueDate, ""},
		{"买方 Buyer", doc.Consignee, "", "", "贸易术语 Incoterm", doc.Incoterm, ""},
		{"买方地址 Address", doc.ConsigneeAddress, "", "", "付款方式 Payment", doc.PaymentTerm, ""},
		[]any{},
		{"唛头 Mark", "货物名称 Description", "型号 Model", "数量 Quantity", "单位 Unit",
			fmt.Sprintf("单价 Unit Price (%s)", doc.Currency), fmt.Sprintf("金额 Amount (%s)", doc.Currency)},
	}
	totalAmount := 0.0
	for _, item := range doc.Items {
		amount := item.Quantity * item.UnitPrice
		totalAmount += amount
		rows = append(rows, []any{
			"N/M",
			strOr(item.ProductEnglish, item.Product),
			item.Model,
			item.Quantity,
			item.Unit,
			item.UnitPrice,
			amount,
		})
	}
	rows = append(rows, []any{"合计 Total", "", "", "", "", "", totalAmount})

	return &sheetSpec{
		rows:        rows,
		widths:      []float64{16, 32, 18, 14, 10, 16, 16},
		titleRows:   []int{1},
		labelRows:   []int{2, 3, 4, 5},
		headerRows:  []int{7},
		dataRows:    [2]int{8, 7 + itemCount},
		totalRows:   []int{8 + itemCount},
		numFmtRows:  [2]int{8, 8 + itemCount},
		numFmtCols:  []int{4, 6, 7},
		rowHeights:  map[int]float64{2: 28, 3: 28, 4: 28, 5: 28},
		merges:      []string{"A1:G1", "B2:D2", "F2:G2", "B3:D3", "F3:G3", "B4:D4", "F4:G4", "B5:D5", "F5:G5"},
		orientation: "landscape",
	}
}

// packingListSheet 装箱单 — 净重预计算（毛重×0.9）。
func packingListSheet(doc *CustomsDocument) *sheetSpec {
	itemCount := len(doc.Items)
	rows := [][]any{
		{"装箱单 PACKING LIST"},
		{"收货人 Consignee", doc.Consignee, "", "", "日期 Date", doc.IssueDate, ""},
		{"地址 Address", doc.ConsigneeAddress, "", "", "合同号 Contract No.", doc.ContractNo, ""},
		{"运输路线 Route", fmt.Sprintf("%s → %s", doc.ExitPort, doc.DestinationCountry), "", "", "包装种类 Package", doc.PackageType, ""},
		[]any{},
		{"箱号 Ctn.No.", "货物名称 Description", "箱数 Pkg", "数量 Quantity", "单位 Unit", "毛重 kg G.W.", "净重 kg N.W."},
	}
	totalPackages, totalQuantity, totalWeight := 0.0, 0.0, 0.0
	for i, item := range doc.Items {
		totalPackages += item.PackageCount
		totalQuantity += item.Quantity
		totalWeight += item.WeightKg
		rows = append(rows, []any{
			i + 1,
			strOr(item.ProductEnglish, item.Product),
			item.PackageCount,
			item.Quantity,
			item.Unit,
			item.WeightKg,
			item.WeightKg * 0.9, // 净重预计算
		})
	}
	rows = append(rows, []any{"合计 Total:", "", totalPackages, totalQuantity, "", totalWeight, doc.NetWeight})

	return &sheetSpec{
		rows:        rows,
		widths:      []float64{14, 32, 12, 14, 10, 14, 14},
		titleRows:   []int{1},
		labelRows:   []int{2, 3, 4},
		headerRows:  []int{6},
		dataRows:    [2]int{7, 6 + itemCount},
		totalRows:   []int{7 + itemCount},
		numFmtRows:  [2]int{7, 7 + itemCount},
		numFmtCols:  []int{3, 4, 6, 7},
		rowHeights:  map[int]float64{2: 28, 3: 28, 4: 28},
		merges:      []string{"A1:G1", "B2:D2", "F2:G2", "B3:D3", "F3:G3", "B4:D4", "F4:G4"},
		orientation: "landscape",
	}
}

// contractSheet 销售合同 — 精简信息区 + 条款区。
func contractSheet(doc *CustomsDocument) *sheetSpec {
	itemCount := len(doc.Items)
	rows := [][]any{
		{"销售合同 SALES CONTRACT"},
		{"卖方 Seller", doc.Shipper, "", "", "买方 Buyer", doc.Consignee, ""},
		{"卖方地址 Address", doc.ShipperAddress, "", "", "买方地址 Address", doc.ConsigneeAddress, ""},
		[]any{},
		{"序号 No.", "货物名称 Name of Commodity", "型号 Model", "数量 Quantity", "单位 Unit",
			fmt.Sprintf("单价 Unit Price (%s)", doc.Currency), fmt.Sprintf("金额 Amount (%s)", doc.Currency)},
	}
	totalAmount := 0.0
	for i, item := range doc.Items {
		amount := item.Quantity * item.UnitPrice
		totalAmount += amount
		rows = append(rows, []any{
			i + 1,
			strOr(item.ProductEnglish, item.Product),
			item.Model,
			item.Quantity,
			item.Unit,
			item.UnitPrice,
			amount,
		})
	}
	contractTotalRow := 6 + itemCount
	contractTermsRow := contractTotalRow + 2
	rows = append(rows,
		[]any{"合计 Total", "", "", "", "", "", totalAmount},
		[]any{},
		[]any{"付款与交货条款 PAYMENT & DELIVERY TERMS"},
		[]any{"付款方式 Payment", doc.PaymentTerm, "", "", "交货条款 Delivery",
			fmt.Sprintf("%s %s", doc.Incoterm, doc.ExitPort), ""},
	)

	return &sheetSpec{
		rows:        rows,
		widths:      []float64{12, 34, 16, 14, 10, 16, 16},
		titleRows:   []int{1},
		labelRows:   []int{2, 3},
		headerRows:  []int{5},
		dataRows:    [2]int{6, 5 + itemCount},
		totalRows:   []int{contractTotalRow},
		numFmtRows:  [2]int{6, contractTotalRow},
		numFmtCols:  []int{4, 6, 7},
		sectionRows: []int{contractTermsRow},
		rowHeights:  map[int]float64{2: 28, 3: 28},
		merges: []string{"A1:G1", "B2:D2", "F2:G2", "B3:D3", "F3:G3",
			fmt.Sprintf("A%d:G%d", contractTermsRow, contractTermsRow),
			fmt.Sprintf("B%d:D%d", contractTermsRow+1, contractTermsRow+1),
			fmt.Sprintf("F%d:G%d", contractTermsRow+1, contractTermsRow+1),
			fmt.Sprintf("B%d:D%d", contractTermsRow+2, contractTermsRow+2),
			fmt.Sprintf("F%d:G%d", contractTermsRow+2, contractTermsRow+2)},
		orientation: "landscape",
	}
}

// authorizationSheet 代理报关委托书（portrait）。
func authorizationSheet(doc *CustomsDocument) *sheetSpec {
	return &sheetSpec{
		rows: [][]any{
			{"代理报关委托书"},
			[]any{},
			{"", fmt.Sprintf("委托单位：%s", doc.Shipper)},
			{"", fmt.Sprintf("统一社会信用代码：%s", doc.ShipperTaxNo)},
			{"", fmt.Sprintf("单位地址：%s", doc.ShipperAddress)},
			{"", "我单位现委托代理报关企业办理本批货物的申报、预录入及相关通关事宜。"},
			{"", "我单位保证遵守《海关法》及国家有关法规，所提供资料真实、完整、单货相符。"},
			{"", "如申报资料不实，我单位愿承担相关责任。"},
			[]any{},
			{"委托方（盖章）", "", "", "", "日期", doc.IssueDate, ""},
		},
		widths:      []float64{8, 20, 18, 18, 18, 18, 22},
		titleRows:   []int{1},
		labelRows:   []int{10},
		merges:      []string{"A1:G1", "B3:F3", "B4:F4", "B5:F5", "B6:F6", "B7:F7", "A10:B10", "E10:F10"},
		orientation: "portrait",
	}
}

// guideSheet 填制规范 — 固定 8 项。
func guideSheet(*CustomsDocument) *sheetSpec {
	return &sheetSpec{
		rows: [][]any{
			{"海关出口货物报关单填制规范"},
			[]any{},
			{"填制项目（正式申报前复核）"},
			{"项目", "填制要求"},
			{"境内收发货人", "填报在海关备案并实际执行进出口合同的中国境内法人或组织名称及编码。"},
			{"境外收发货人", "填报境外收货人或发货人的完整名称及地址。"},
			{"运输方式", "根据货物实际运输方式填报，如水路、铁路、公路或航空运输。"},
			{"监管方式", "根据实际监管方式填报，一般贸易通常填报 0110。"},
			{"贸易国（地区）", "填报与境内企业签订贸易合同的外方所属国家或地区。"},
			{"包装种类", "根据货物实际包装填报，如纸箱、木箱、托盘。"},
			{"商品编号", "填报准确的 10 位 HS 编码。"},
			{"申报要素", "品牌、型号等要素必须与实际货物及包装标识一致。"},
		},
		widths:      []float64{24, 92},
		titleRows:   []int{1},
		sectionRows: []int{3},
		headerRows:  []int{4},
		dataRows:    [2]int{5, 4 + guideItemCount},
		merges:      []string{"A1:B1", "A3:B3"},
		orientation: "portrait",
	}
}

// ---- 小工具 ----

func strOr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

func fillOr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

func mergeRanges(ranges ...string) []string { return ranges }

func intPtr(v int) *int       { return &v }
func boolPtr(v bool) *bool    { return &v }
func strPtr(v string) *string { return &v }

// isNumericCell 判断 GetCellValue 的结果是不是数值（excelize 读数值单元格
// 返回十进制文本；文本单元格若内容恰好是数字，也会被误判——但 Node 的
// typeof cell.v === "number" 同样只看类型，这里按写入源是数值即 true 的口径即可）。
func isNumericCell(v string) bool {
	var f float64
	_, err := fmt.Sscanf(strings.TrimSpace(v), "%g", &f)
	return err == nil
}
