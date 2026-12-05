package ctxs

import (
	"net/http"

	"example.com/app/internal/pkg/response"
)

// RequestInfo 收集写失败响应与记日志要用的请求信息。
//
// 放在 ctxs 而不是让每个调用方自己拼：拼装点一多，必有一处漏带。鉴权中间件、
// 错误序列化器、413 都从这里取。
func RequestInfo(r *http.Request) response.RequestInfo {
	return response.RequestInfo{
		Method: r.Method,
		Path:   r.URL.Path,
	}
}
