package server

import (
	"encoding/json"
	"net/http"

	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/pkg/response"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// customsExportPath 是报关资料导出端点的唯一路径。不进 OpenAPI：它是文件下载
// 而不是 JSON 接口，与 SSE 流式端点同一待遇（契约见 docs/contracts/api.md 的
// 报关资料导出一节）。
const customsExportPath = "/api/customs-documents/export"

// customsExportHandler 是报关资料导出的 HTTP 出口。
//
// 刻意不走 Fuego：响应体是 xlsx 字节流，Fuego 的序列化钩子只认识 JSON
// （见 envelope.go 的 serialize）。与 SSE 的分流方式一致，由 router.go 把这条
// 路径从 mux 上挑出来；鉴权由装配处的 middleware.Auth 包一层，Bearer 口径
// 与业务接口相同（测试用 Bearer 头，浏览器前端带 cookie + CSRF 由 Auth 校验）。
type customsExportHandler struct {
	customs service.CustomsExportService
}

// NewCustomsExportHandler 构造报关资料导出端点。
func NewCustomsExportHandler(customs service.CustomsExportService) *customsExportHandler {
	return &customsExportHandler{customs: customs}
}

func (h *customsExportHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	actor, ok := ctxs.ActorFrom(r.Context())
	if !ok {
		// Auth 中间件已保证登录，这条是防御。
		response.Fail(w, nil, ctxs.RequestInfo(r), errs.ErrUnauthorized)
		return
	}

	// 请求体 {customsDocument: {...}}；无 customsDocument 或无 dealId → 400。
	var body model.CustomsDocumentExportRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Fail(w, nil, ctxs.RequestInfo(r), errs.BadRequest("报关资料数据不完整"))
		return
	}
	doc := body.CustomsDocument
	if doc == nil || doc.DealID == "" {
		response.Fail(w, nil, ctxs.RequestInfo(r), errs.BadRequest("报关资料数据不完整"))
		return
	}

	buf, disposition, _, err := h.customs.Export(r.Context(), actor, doc)
	if err != nil {
		response.Fail(w, nil, ctxs.RequestInfo(r), err)
		return
	}

	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", disposition)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf)
}
