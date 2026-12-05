package dto

// WecomMessageResponse 是企微消息列表里的一行。
//
// 只透出前端实际读取的三个字段（models.ts 的 WecomMessage），customerId / ownerId /
// teamId / createdAt 不返回。每个键恒存在、无 omitempty：summary / status 在库里可空，
// 空值兜底为 ""（前端把它们当 string 用）。
type WecomMessageResponse struct {
	ID      string `json:"id"`
	Summary string `json:"summary"`
	Status  string `json:"status"`
}

// WecomMessageListResponse 是 GET /api/wecom/messages 的响应体：{messages: [...]}。
// 永远是数组，空表为 []。
type WecomMessageListResponse struct {
	Messages []WecomMessageResponse `json:"messages"`
}
