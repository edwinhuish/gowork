package errs_test

// 本文件把「状态码 → 业务错误」的映射钉住：这是契约的一部分。
//
// 对外错误体只有 {message, code?}，没有数字码表。真正需要断言的只有两件事：
// 状态码不丢，以及 FromStatus 把框架给出的状态码翻成对应的文案（而不是一律 500）。

import (
	"errors"
	"net/http"
	"testing"

	"example.com/app/internal/pkg/errs"

	"gorm.io/gorm"
)

// TestFromStatus 断言反向映射：框架决定的状态码要能落回本项目自己的错误。
func TestFromStatus(t *testing.T) {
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
		// 未知状态码宁可折成 500，也不凭空造一个映射。
		{http.StatusTeapot, http.StatusInternalServerError},
		{http.StatusInternalServerError, http.StatusInternalServerError},
	}

	for _, c := range cases {
		if got := errs.FromStatus(c.status).StatusCode(); got != c.want {
			t.Errorf("FromStatus(%d).StatusCode() = %d，期望 %d", c.status, got, c.want)
		}
	}
}

// TestFromUnwraps 断言业务错误穿过 fmt.Errorf 包装后仍能被识别。
//
// 仓储与 service 都会用 fmt.Errorf("...: %w") 加定位信息；一旦 From 认不出来，
// 400 会在最外层被折成 500，正常提示变成「服务器内部错误」。
func TestFromUnwraps(t *testing.T) {
	inner := errs.BadRequest("标题不能为空")
	wrapped := errors.Join(errors.New("上下文"), inner)

	e, ok := errs.From(wrapped)
	if !ok {
		t.Fatal("From 没有识别出被包装的业务错误")
	}
	if e.StatusCode() != http.StatusBadRequest || e.Msg != "标题不能为空" {
		t.Errorf("还原出的错误 = %d / %q，期望 400 / 标题不能为空", e.StatusCode(), e.Msg)
	}

	if _, ok := errs.From(errors.New("普通错误")); ok {
		t.Error("普通错误不该被认成业务错误")
	}
}

// TestWithMsgCopies 断言 WithMsg 返回副本，不改包级变量。
func TestWithMsgCopies(t *testing.T) {
	custom := errs.ErrNotFound.WithMsg("记录已被删除")
	if custom.Msg != "记录已被删除" {
		t.Errorf("副本文案 = %q", custom.Msg)
	}
	if errs.ErrNotFound.Msg != "资源不存在" {
		t.Errorf("包级变量的文案被改动了：%q", errs.ErrNotFound.Msg)
	}
	if custom.Code != errs.ErrNotFound.Code {
		t.Error("副本的机器码应与原值一致")
	}
}

// TestWithCodeCopies 断言 WithCode 设置机器码但不改原值。
func TestWithCodeCopies(t *testing.T) {
	custom := errs.ErrUnauthorized.WithCode(errs.CodeTeamExpired)
	if custom.Code != errs.CodeTeamExpired {
		t.Errorf("副本机器码 = %q", custom.Code)
	}
	if errs.ErrUnauthorized.Code != "" {
		t.Error("包级变量的机器码被改动了")
	}
}

// TestErrorImplementsStatusCode 断言 *Error 满足 Fuego 的 ErrorWithStatus。
func TestErrorImplementsStatusCode(t *testing.T) {
	var e any = errs.ErrForbidden
	type statusCoder interface{ StatusCode() int }
	sc, ok := e.(statusCoder)
	if !ok {
		t.Fatal("*errs.Error 不再实现 StatusCode()，Fuego 会把所有错误当 500")
	}
	if got := sc.StatusCode(); got != http.StatusForbidden {
		t.Errorf("StatusCode() = %d，期望 403", got)
	}
}

// TestMapConstraintError 守住两类数据库约束错误的统一翻译：
// 唯一冲突 → 409，外键失败 → 400；其余错误必须原样带回，不能被吞掉折成业务错误。
func TestMapConstraintError(t *testing.T) {
	t.Run("唯一冲突409", func(t *testing.T) {
		mapped, ok := errs.MapConstraintError(gorm.ErrDuplicatedKey)
		if !ok {
			t.Fatal("ErrDuplicatedKey 未被识别")
		}
		if mapped.Status != http.StatusConflict {
			t.Errorf("状态码 = %d，期望 409", mapped.Status)
		}
		if mapped.Msg == "" {
			t.Error("默认文案为空")
		}
		if !errors.Is(mapped, gorm.ErrDuplicatedKey) {
			t.Error("翻译后的错误应能 Unwrap 回 gorm.ErrDuplicatedKey")
		}
	})

	t.Run("外键失败400", func(t *testing.T) {
		mapped, ok := errs.MapConstraintError(gorm.ErrForeignKeyViolated)
		if !ok {
			t.Fatal("ErrForeignKeyViolated 未被识别")
		}
		if mapped.Status != http.StatusBadRequest {
			t.Errorf("状态码 = %d，期望 400", mapped.Status)
		}
	})

	t.Run("其它错误原样返回", func(t *testing.T) {
		raw := errors.New("connection refused")
		if mapped, ok := errs.MapConstraintError(raw); ok || mapped != nil {
			t.Errorf("普通错误不应被翻译，得到 %v, ok=%v", mapped, ok)
		}
		if mapped, ok := errs.MapConstraintError(nil); ok || mapped != nil {
			t.Errorf("nil 不应被翻译，得到 %v, ok=%v", mapped, ok)
		}
	})

	t.Run("自定义文案", func(t *testing.T) {
		mapped, ok := errs.MapConstraintError(gorm.ErrDuplicatedKey, errs.WithDuplicateMsg("订单号已被占用"))
		if !ok || mapped.Msg != "订单号已被占用" {
			t.Errorf("唯一冲突文案 = %q", mapped.Msg)
		}
		mapped, ok = errs.MapConstraintError(gorm.ErrForeignKeyViolated, errs.WithFKMsg("客户不存在"))
		if !ok || mapped.Msg != "客户不存在" {
			t.Errorf("外键文案 = %q", mapped.Msg)
		}
	})
}
