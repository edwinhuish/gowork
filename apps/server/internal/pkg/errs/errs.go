// Package errs 定义业务错误与错误包装。
//
// 对外契约（GoodJob 原后端）只有两种字段：HTTP 状态码决定成败，错误体是
// {"message":"...","code":"可选机器码"}。所以这里的错误由「状态码 + 文案 + 可选机器码」
// 三件事构成，不再维护一张数字码表——那套码表是模板遗留，前端不消费。
//
// 机器码（Code）是字符串，只用于少数需要前端分支的状态（账号过期、凭据错误），
// 其余错误只有文案。
package errs

import (
	"errors"
	"fmt"
	"net/http"
)

// 机器码：前端按它做分支的状态。其余错误不带码。
const (
	// CodeInvalidCredentials 账号或密码错误。
	CodeInvalidCredentials = "INVALID_CREDENTIALS"
	// CodeTeamExpired 账号或所属团队已过有效期。
	CodeTeamExpired = "TEAM_EXPIRED"
)

// Error 是带 HTTP 状态码的业务错误。实现 Unwrap 后，errors.Is / errors.As 仍可判断底层错误。
type Error struct {
	// Status 是 HTTP 状态码。
	Status int
	// Msg 是给用户看的文案。
	Msg string
	// Code 是可选的机器码，前端按它做分支；为空时不出现在响应体里。
	Code string
	err  error
}

// New 用状态码与文案构造错误。
func New(status int, msg string) *Error { return &Error{Status: status, Msg: msg} }

func (e *Error) Error() string {
	if e.err != nil {
		return fmt.Sprintf("%d: %s: %v", e.Status, e.Msg, e.err)
	}
	return fmt.Sprintf("%d: %s", e.Status, e.Msg)
}

// Unwrap 暴露底层错误，供 errors.Is 使用。
func (e *Error) Unwrap() error { return e.err }

// StatusCode 让 *Error 满足 fuego.ErrorWithStatus（见 server.errorHandler 里的编译期断言）。
//
// 实现了这个接口，业务错误在 Fuego 的错误管道里就是一等公民：即使有人换掉自定义
// 错误处理器、回落到框架默认的那一个，状态码也不会一律变成 500。
func (e *Error) StatusCode() int { return e.Status }

// WithMsg 返回替换文案后的副本，避免修改包级变量。
func (e *Error) WithMsg(msg string) *Error {
	cp := *e
	cp.Msg = msg
	return &cp
}

// WithCode 返回设置机器码后的副本。
func (e *Error) WithCode(code string) *Error {
	cp := *e
	cp.Code = code
	return &cp
}

// Wrap 保留状态码并挂上底层错误，用于日志追溯。
func Wrap(err error, status int, msg string) *Error {
	return &Error{Status: status, Msg: msg, err: err}
}

// From 尝试把任意错误还原成 *Error，非业务错误返回 ok=false。
func From(err error) (*Error, bool) {
	var e *Error
	if errors.As(err, &e) {
		return e, true
	}
	return nil, false
}

// 常用错误。需要不同文案或机器码时用 WithMsg / WithCode 复制一份，不要改这里的值。
var (
	ErrNotFound        = New(http.StatusNotFound, "资源不存在")
	ErrUnauthorized    = New(http.StatusUnauthorized, "登录状态已失效，请重新登录")
	ErrForbidden       = New(http.StatusForbidden, "没有操作权限")
	ErrConflict        = New(http.StatusConflict, "数据已存在或状态冲突")
	ErrTooManyRequests = New(http.StatusTooManyRequests, "请求过于频繁，请稍后再试")
	ErrTimeout         = New(http.StatusGatewayTimeout, "请求处理超时，请稍后重试")
	// ErrInternal 的文案是**唯一**允许出现在 5xx 响应里的那句：具体原因进日志。
	// response.Fail 会用它覆盖任何映射到 500 的文案，所以业务侧写「查询账号失败」
	// 之类的细节也不会透到客户端。
	ErrInternal = New(http.StatusInternalServerError, "服务器内部错误")
)

// BadRequest 构造参数错误。
func BadRequest(msg string) *Error { return New(http.StatusBadRequest, msg) }

// FromStatus 把 HTTP 状态码翻成本项目对应的业务错误（文案取包内默认值）。
//
// 用于「框架或第三方库已经决定了状态码、但没给业务错误」的场合（典型是 Fuego 的
// 参数校验错误）：按状态码映射比折成 500 更接近事实，也比把英文 title 透给前端好。
func FromStatus(status int) *Error {
	switch status {
	case http.StatusBadRequest:
		return BadRequest("请求参数格式不正确")
	case http.StatusUnauthorized:
		return ErrUnauthorized
	case http.StatusForbidden:
		return ErrForbidden
	case http.StatusNotFound:
		return ErrNotFound
	case http.StatusConflict:
		return ErrConflict
	case http.StatusTooManyRequests:
		return ErrTooManyRequests
	case http.StatusGatewayTimeout:
		return ErrTimeout
	default:
		return ErrInternal
	}
}
