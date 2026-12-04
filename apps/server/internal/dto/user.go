package dto

// UserItem 是账号列表的一行。
//
// 直接复用 UserInfo：登录响应里的 user、Profile 的返回体、列表里的每一行是同一个
// 形状，分头声明的结果是加字段时漏一处，同一个账号在两处接口里长得不一样，而编译
// 不会报错。状态已经是 UserInfo 里的字符串列，不再额外开一个 int8 字段。
type UserItem struct {
	UserInfo
}
