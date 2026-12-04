// Package dto 定义应用层的数据传输契约（请求 / 响应 / 查询条件）。
//
// service 层只依赖 dto，不感知 HTTP 框架；handler 只做绑定与转发。
// dto 刻意不 import model：契约层与持久化层解耦，改表结构不会连带改接口。
//
// 分页参数（PageQuery / PageResult）随示例模块一起删除了；接真实业务列表时
// 按当时的契约形状重新定义，不要从历史里捞。
package dto

// HealthStatus 是存活检查的响应体。
//
// Time 用字符串而不是 time.Time：健康检查是给机器看的，
// RFC3339 的字符串比再引入一层时间序列化规则更省事。
type HealthStatus struct {
	Status string `json:"status"`
	Time   string `json:"time"`
}
