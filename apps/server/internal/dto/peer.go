package dto

// PeerResponse 是同行池列表里的一行，对齐前端 models.ts 的 Peer。
//
// 序列化对齐 Node loadPeers：
//   - relations 由库里的逗号分隔字符串拆成数组，空/null → []（恒为数组，不是 null）；
//   - poolStatus 只认 "shared"，其余（含 NULL / 空串）一律 "private"；
//   - sharedBy / shareReason / sharedFromTeamId / adoptedFromPeerId 用 `|| ""` 兜底，恒为字符串；
//   - sharedAt 无值为空串 `""`；
//   - 其余可空列（country / industry / contact / phone / email / wechat / website / remark / source）
//     Node 不做兜底，NULL 原样输出，因此用指针序列化为 null；
//   - createdAt / updatedAt 是 Date 时转 ISO 字符串，否则原值（NULL → null）。
type PeerResponse struct {
	ID        string   `json:"id"`
	Company   string   `json:"company"`
	Country   *string  `json:"country"`
	Industry  *string  `json:"industry"`
	Relations []string `json:"relations"`

	Contact *string `json:"contact"`
	Phone   *string `json:"phone"`
	Email   *string `json:"email"`
	Wechat  *string `json:"wechat"`
	Website *string `json:"website"`
	Remark  *string `json:"remark"`
	Source  *string `json:"source"`

	OwnerID string `json:"ownerId"`
	TeamID  string `json:"teamId"`

	CreatedAt *string `json:"createdAt"`
	UpdatedAt *string `json:"updatedAt"`

	PoolStatus        string `json:"poolStatus"`
	SharedBy          string `json:"sharedBy"`
	SharedAt          string `json:"sharedAt"`
	ShareReason       string `json:"shareReason"`
	SharedFromTeamID  string `json:"sharedFromTeamId"`
	AdoptedFromPeerID string `json:"adoptedFromPeerId"`
}

// PeerListResponse 是 GET /api/peers 的响应体。
//
// 三个计数与列表来自同一批过滤结果，与 Node peerPoolCounts 一致：
//   - mineCount：当前身份可见（canSeeOwner）的同行数，不是「ownerId === 我」；
//   - sharedCount：全公司共享池的同行数（平台身份为 0）；
//   - sharedByMeCount：可见同行中「由我共享」的数量。
type PeerListResponse struct {
	Peers           []PeerResponse `json:"peers"`
	Scope           string         `json:"scope"`
	MineCount       int            `json:"mineCount"`
	SharedCount     int            `json:"sharedCount"`
	SharedByMeCount int            `json:"sharedByMeCount"`
}
