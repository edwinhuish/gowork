package dto

// ProspectAssignee 是公海负责人下拉里的一行。
//
// 形状对齐 Node prospectAssigneesFor（packages/backend/src/routes/prospect-list.ts:111-115）：
//
//	({ id, name, role, teamId })
//
// 只透出四个字段，不是整份 UserResponse。teamId 恒有键（库里必有值）。
type ProspectAssignee struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Role   string `json:"role"`
	TeamID string `json:"teamId"`
}

// ProspectAssigneesResponse 对应 GET /api/prospect-list/assignees。
//
// 无权限（缺 lead.assign）时 Node 返回 { assignees: [] }，这里形状一致。
type ProspectAssigneesResponse struct {
	Assignees []ProspectAssignee `json:"assignees"`
}
