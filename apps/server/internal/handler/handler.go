// Package handler 是 HTTP 适配层。
//
// 只做三件事：解析参数、调用 service、返回统一响应体。
// 任何业务判断都不应出现在这里——它决定的是「怎么把 HTTP 翻译成一次服务调用」，
// 而不是「这件事该不该做」。
//
// 本包依赖 Fuego 的上下文类型，用到的是：取请求、取响应、取路径参数、读请求体。
// 请求体走框架的绑定（c.Body()）并交给 validator；查询参数目前没有消费方，
// 接列表类接口时再按同一套 validator 约定补查询绑定。
package handler

import (
	"errors"
	"fmt"
	"mime"
	"net/http"
	"regexp"

	"github.com/go-fuego/fuego"
	"github.com/go-playground/validator/v10"

	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/pkg/response"
	"example.com/app/internal/server/ctxs"
)

// validate 是全包唯一（也是交给 Fuego 的那一个）校验器实例。
//
// 标签名必须显式改成 binding：validator 默认读 validate，不改的话 dto 上的
// binding 约束会被静默忽略，校验看上去「通过了」。两个实例各配一次标签名的做法
// 更危险——配错一个就有一半接口不校验，所以这里只留一个，见 Validator。
var validate = newValidator()

func newValidator() *validator.Validate {
	v := validator.New()
	v.SetTagName("binding")
	// whatsapp_phone：与 Node 的 zod 正则一致（^\+[1-9]\d{6,14}$）。
	// 注册成自定义标签而不是在 dto 里拼正则 struct tag，是因为 validator 的
	// 正则标签转义繁琐、报错文案也不可读。
	_ = v.RegisterValidation("whatsapp_phone", func(fl validator.FieldLevel) bool {
		return whatsappPhonePattern.MatchString(fl.Field().String())
	})
	// supplier_code：供应商编码字符集（Node supplierInputSchema 的 zod 正则）。
	// 大写化等清洗在 service 做，这里只拦「含非法字符」的输入。
	_ = v.RegisterValidation("supplier_code", func(fl validator.FieldLevel) bool {
		return supplierCodePattern.MatchString(fl.Field().String())
	})
	return v
}

// whatsappPhonePattern 校验「带国家码的手机号」，与 Node 的 zod schema 同一条正则。
// 注意它与 zod 的语义一致：空串由 omitempty 放行，不进这个正则。
var whatsappPhonePattern = regexp.MustCompile(`^\+[1-9]\d{6,14}$`)

// supplierCodePattern 供应商编码字符集：ASCII 字母、数字、点、下划线、连字符。
// 与 Node supplierInputSchema 的 zod regex 同一条；空串由 omitempty 放行。
var supplierCodePattern = regexp.MustCompile(`^[A-Za-z0-9._-]*$`)

// Validator 把本包的校验器交给 Fuego 复用（在 server 装配时注入）。
//
// 必须是同一个实例：Fuego 的 c.Body() 用它校验请求体，文档的 schema 生成又读
// 同一批 binding 标签——共用一个配置，才不会出现「文档要求 1~128 字、实际只校验
// 非空」这种漂移。将来接查询参数时也要走这同一个实例。
func Validator() *validator.Validate { return validate }

// readBody 读请求体：解码与校验都交给框架，错误翻成本项目的错误类型。
//
// 返回的可能是 *errs.Error（交给框架输出），也可能是 response.ErrResponseWritten
// （413 已经写出，不能再写第二次）。
func readBody[T any](c fuego.ContextWithBody[T]) (T, error) {
	var zero T

	if err := ensureJSONBody(c.Request()); err != nil {
		return zero, err
	}

	body, err := c.Body()
	// Fuego 在 body() 里无条件往响应头加 Server-Timing（不受 WithoutFlowHeaders
	// 控制）。本服务的对外响应头里没有它，这里删掉——否则只有带请求体的接口
	// 会凭空多一个头，网关与客户端的白名单就得分接口写。
	c.Response().Header().Del("Server-Timing")
	if err != nil {
		// 请求体超过 BodyLimit 时，读错误会带着「解析失败」的外观。
		if response.HandleTooLarge(c.Response(), ctxs.RequestInfo(c.Request()), err) {
			return zero, response.ErrResponseWritten
		}
		// Fuego 的校验错误是 HTTPError{Err: validator.ValidationErrors}，且实现了
		// Unwrap；validationMessage 顺着这条链取字段与标签，文案仍是中文。
		return zero, errs.BadRequest(validationMessage(err))
	}
	return body, nil
}

// ensureJSONBody 拒绝非 JSON 的请求体。
//
// Fuego 的 body() 按 Content-Type 选解码器：text/plain 分支走的是 `any(s).(B)`
// 类型断言，对结构体请求体会直接 panic；form / xml / yaml 各有自己的解析路径。
// 本服务对外只有 JSON，在这里提前拒掉，别把框架的分支暴露给调用方。
func ensureJSONBody(r *http.Request) error {
	ct := r.Header.Get("Content-Type")
	if ct == "" {
		// 不写 Content-Type 时 Fuego 默认按 JSON 解析，与改造前一致。
		return nil
	}
	mediaType, _, err := mime.ParseMediaType(ct)
	if err != nil || mediaType != "application/json" {
		return errs.BadRequest("请求体必须是 application/json")
	}
	return nil
}

// validationMessage 把校验错误翻译成可定位的中文提示。
//
// 直接把 validator 的英文原句抛给用户，会出现「Key: 'X.Field' Error:Field
// validation for 'Field' failed on the 'required' tag」这类没人看得懂的内容。
func validationMessage(err error) string {
	var ve validator.ValidationErrors
	if errors.As(err, &ve) && len(ve) > 0 {
		fe := ve[0]
		field := fe.Field()
		switch fe.Tag() {
		case "required":
			return fmt.Sprintf("参数 %s 不能为空", field)
		case "email":
			return fmt.Sprintf("参数 %s 不是合法的邮箱", field)
		case "max":
			return fmt.Sprintf("参数 %s 长度不能超过 %s", field, fe.Param())
		case "min":
			return fmt.Sprintf("参数 %s 长度不能少于 %s", field, fe.Param())
		case "gte":
			return fmt.Sprintf("参数 %s 不能小于 %s", field, fe.Param())
		default:
			return fmt.Sprintf("参数 %s 校验失败(%s)", field, fe.Tag())
		}
	}
	return "请求参数格式不正确"
}
