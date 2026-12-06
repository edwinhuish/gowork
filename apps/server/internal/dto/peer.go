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

// ---- 写端点入参与响应（契约 6g.3，Node routes/workspace.ts:1274-1568）----

// peerRelationEnum 是同行关系的合法值（Node z.enum(["互补","竞争","互相推荐"])）。
var peerRelationEnum = map[string]bool{"互补": true, "竞争": true, "互相推荐": true}

// ValidatePeerRelation 校验单个关系值。
func ValidatePeerRelation(v string) bool { return peerRelationEnum[v] }

// PeerCreateRequest 是 POST /api/peers 的入参：company 必填；relations 校验在 service 层。
type PeerCreateRequest struct {
	Company   string   `json:"company" binding:"required,min=1,max=200"`
	Country   *string  `json:"country,omitempty"`
	Industry  *string  `json:"industry,omitempty"`
	Relations []string `json:"relations,omitempty"`
	Contact   *string  `json:"contact,omitempty"`
	Phone     *string  `json:"phone,omitempty"`
	Email     *string  `json:"email,omitempty"`
	Wechat    *string  `json:"wechat,omitempty"`
	Website   *string  `json:"website,omitempty"`
	Remark    *string  `json:"remark,omitempty"`
	Source    *string  `json:"source,omitempty"`
}

// PeerUpdateRequest 是 PATCH /api/peers/{id} 的入参：全可选，未提交保留原值。
type PeerUpdateRequest struct {
	Company   *string  `json:"company,omitempty" binding:"omitempty,min=1,max=200"`
	Country   *string  `json:"country,omitempty"`
	Industry  *string  `json:"industry,omitempty"`
	Relations []string `json:"relations,omitempty"`
	Contact   *string  `json:"contact,omitempty"`
	Phone     *string  `json:"phone,omitempty"`
	Email     *string  `json:"email,omitempty"`
	Wechat    *string  `json:"wechat,omitempty"`
	Website   *string  `json:"website,omitempty"`
	Remark    *string  `json:"remark,omitempty"`
	Source    *string  `json:"source,omitempty"`
}

// PeerWriteResponse 是同行创建 / 编辑端点的响应体：{peer}。
type PeerWriteResponse struct {
	Peer PeerResponse `json:"peer"`
}

// PeerShareResponse 是单条推送端点的响应体：{peer, ...peerPoolCounts}，计数在顶层。
type PeerShareResponse struct {
	Peer            PeerResponse `json:"peer"`
	MineCount       int          `json:"mineCount"`
	SharedCount     int          `json:"sharedCount"`
	SharedByMeCount int          `json:"sharedByMeCount"`
}

// PeerImportRequest 是 POST /api/peers/import 的入参。
type PeerImportRequest struct {
	Peers          []PeerCreateRequest `json:"peers" binding:"required,min=1,max=500,dive"`
	SkipDuplicates *bool               `json:"skipDuplicates,omitempty"`
}

// PeerImportSkippedRow 是导入响应里被跳过的行（Node 只有 company 与 reason 两键）。
type PeerImportSkippedRow struct {
	Company string `json:"company"`
	Reason  string `json:"reason"`
}

// PeerImportResponse 是 POST /api/peers/import 的响应体。
type PeerImportResponse struct {
	Created int                    `json:"created"`
	Skipped []PeerImportSkippedRow `json:"skipped"`
	Peers   []PeerResponse         `json:"peers"`
}

// PeerShareRequest 是 POST /api/peers/{id}/share 与 share-bulk 共用的入参。
type PeerShareRequest struct {
	Reason *string `json:"reason,omitempty"`
}

// PeerShareBulkRequest 是 POST /api/peers/share-bulk 的入参。
type PeerShareBulkRequest struct {
	IDs    []string `json:"ids,omitempty"`
	All    bool     `json:"all"`
	Reason *string  `json:"reason,omitempty"`
}

// PeerShareSkippedRow 是 share-bulk 响应里被跳过的行。
type PeerShareSkippedRow struct {
	ID      string `json:"id"`
	Company string `json:"company"`
	Reason  string `json:"reason"`
}

// PeerShareBulkResponse 是 POST /api/peers/share-bulk 的响应体。
type PeerShareBulkResponse struct {
	PushedCount int                   `json:"pushedCount"`
	PushedIDs   []string              `json:"pushedIds"`
	Skipped     []PeerShareSkippedRow `json:"skipped"`
	MineCount   int                   `json:"mineCount"`
	SharedCount int                   `json:"sharedCount"`
	SharedByMe  int                   `json:"sharedByMeCount"`
}

// PeerAdoptResponse 是 POST /api/peers/{id}/adopt 的响应体：新收录的同行 + 刷新后的可见列表。
type PeerAdoptResponse struct {
	Peer            PeerResponse   `json:"peer"`
	Peers           []PeerResponse `json:"peers"`
	MineCount       int            `json:"mineCount"`
	SharedCount     int            `json:"sharedCount"`
	SharedByMeCount int            `json:"sharedByMeCount"`
}

// PeerDeleteResponse 是 DELETE /api/peers/{id} 的响应体。
type PeerDeleteResponse struct {
	Deleted string         `json:"deleted"`
	Peers   []PeerResponse `json:"peers"`
}
