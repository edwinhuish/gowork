package server

import (
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"

	"example.com/app/internal/pkg/response"
)

// serialize 是交给 Fuego 的序列化钩子（fuego.WithSerializer）：框架每写出一条成功响应，
// 都要经过这里。
//
// 直接写出业务数据本身，不再套 code/message/data 信封——这是 GoodJob 契约的要求：
// 前端按 HTTP 状态码判断成败，响应体就是业务对象（例如 {token, csrfToken, user}）。
//
// 刻意不做内容协商：框架默认会按 Accept 头把 JSON 改成 HTML / XML / 纯文本，
// 那会让「所有接口只返回 JSON」这条契约取决于请求头。
func serialize(w http.ResponseWriter, r *http.Request, v any) error {
	// 文档路由（/openapi.json）也走 Flow，但它不是业务接口：Swagger UI 按 OpenAPI
	// 规范解析响应体，必须原样写。判据用类型而不是路径——路径来自配置，
	// 序列化器不该知道它。
	if spec, ok := v.(openapi3.T); ok {
		return response.WriteBody(w, spec)
	}
	return response.WriteBody(w, v)
}
