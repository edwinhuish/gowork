package model

import "time"

// Peer 映射 peers 表（迁移自 GoodJob，表名与列名沿用 Node 原库）。
//
// 只做读模型：表由 Node 侧维护。
// 可空列一律用 *string：Node loadPeers 只对共享四列做了 `|| ""` 兜底，
// country/industry/contact 等原样输出，NULL 会序列化成 null。
type Peer struct {
	ID       string  `gorm:"column:id;primaryKey" json:"id"`
	Company  string  `gorm:"column:company" json:"company"`
	Country  *string `gorm:"column:country" json:"country"`
	Industry *string `gorm:"column:industry" json:"industry"`

	// Relations 在库里是逗号分隔字符串（如 "互补,竞争"），映射时拆成数组。
	// 列可空，用指针避免 NULL 扫进 string 报错。
	Relations *string `gorm:"column:relations" json:"relations"`

	Contact *string `gorm:"column:contact" json:"contact"`
	Phone   *string `gorm:"column:phone" json:"phone"`
	Email   *string `gorm:"column:email" json:"email"`
	Wechat  *string `gorm:"column:wechat" json:"wechat"`
	Website *string `gorm:"column:website" json:"website"`
	Remark  *string `gorm:"column:remark" json:"remark"`
	Source  *string `gorm:"column:source" json:"source"`

	OwnerID string `gorm:"column:owner_id" json:"ownerId"`
	TeamID  string `gorm:"column:team_id" json:"teamId"`

	CreatedAt *time.Time `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt *time.Time `gorm:"column:updated_at" json:"updatedAt"`

	// PoolStatus 只有 "shared" 与 "private" 两种语义，NULL/空串都当 "private"。
	PoolStatus *string `gorm:"column:pool_status" json:"poolStatus"`

	// 共享四列在 Node 里都有 `|| ""` 兜底，但列本身可空，用指针统一处理 NULL。
	SharedBy          *string    `gorm:"column:shared_by" json:"sharedBy"`
	SharedAt          *time.Time `gorm:"column:shared_at" json:"sharedAt"`
	ShareReason       *string    `gorm:"column:share_reason" json:"shareReason"`
	SharedFromTeamID  *string    `gorm:"column:shared_from_team_id" json:"sharedFromTeamId"`
	AdoptedFromPeerID *string    `gorm:"column:adopted_from_peer_id" json:"adoptedFromPeerId"`
}

// TableName 固定表名：Node 原库用的是复数 peers。
func (Peer) TableName() string { return "peers" }

// IsShared 判断是否处于跨团队共享池。
func (p *Peer) IsShared() bool { return p.PoolStatus != nil && *p.PoolStatus == "shared" }
