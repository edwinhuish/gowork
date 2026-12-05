// 本文件守住 errorHandler 的分工：错误「是什么」在这里定，「怎么写出去」在序列化器。
//
// 对外错误体只有 {message, code?}，没有数字码表。这里断言的是状态码映射：
// 框架抛出的带状态码错误（缺参、转换失败、HTTPError）必须落回正确的 4xx，而不是被折成 500。
package server

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/go-fuego/fuego"

	"example.com/app/internal/pkg/errs"
)

func TestErrorHandler(t *testing.T) {
	t.Run("业务错误原样返回", func(t *testing.T) {
		in := errs.ErrConflict.WithMsg("标题已存在")
		if got := errorHandler(context.Background(), in); got != error(in) {
			t.Errorf("返回值被替换了：%v，期望原样返回", got)
		}
	})

	t.Run("框架的 BadRequestError 翻成 400", func(t *testing.T) {
		got := errorHandler(context.Background(),
			fuego.BadRequestError{Title: "bad query param"})
		assertErrStatus(t, got, http.StatusBadRequest)
	})

	t.Run("框架的 HTTPError 按状态码映射", func(t *testing.T) {
		cases := []struct {
			status int
			want   int
		}{
			{http.StatusBadRequest, http.StatusBadRequest},
			{http.StatusUnauthorized, http.StatusUnauthorized},
			{http.StatusForbidden, http.StatusForbidden},
			{http.StatusNotFound, http.StatusNotFound},
			{http.StatusConflict, http.StatusConflict},
			{http.StatusTooManyRequests, http.StatusTooManyRequests},
			{http.StatusGatewayTimeout, http.StatusGatewayTimeout},
			// 映射里没有对应项的状态码一律当内部错误：宁可 500，也不造一个表外的状态。
			{http.StatusTeapot, http.StatusInternalServerError},
		}

		for _, c := range cases {
			got := errorHandler(context.Background(),
				fuego.HTTPError{Status: c.status, Title: "framework"})
			assertErrStatus(t, got, c.want)
		}
	})

	t.Run("5xx 保留原始错误", func(t *testing.T) {
		cause := errors.New("driver exploded")
		got := errorHandler(context.Background(),
			fuego.HTTPError{Status: http.StatusInternalServerError, Err: cause})

		assertErrStatus(t, got, http.StatusInternalServerError)
		// response.Fail 只对 5xx 记日志；cause 丢了就等于丢了唯一能定位问题的信息。
		if !errors.Is(got, cause) {
			t.Errorf("原始错误没被挂回去：%v", got)
		}
	})

	t.Run("未知错误原样交给序列化器", func(t *testing.T) {
		in := errors.New("boom")
		got := errorHandler(context.Background(), in)
		if got != in {
			t.Errorf("未知错误被提前转换了：%v（应交给 response.Fail 折叠成 500）", got)
		}
	})
}

func assertErrStatus(t *testing.T, err error, want int) {
	t.Helper()

	e, ok := errs.From(err)
	if !ok {
		t.Fatalf("err = %v，期望业务错误", err)
	}
	if e.StatusCode() != want {
		t.Errorf("状态码 = %d（%s），期望 %d", e.StatusCode(), e.Msg, want)
	}
}
