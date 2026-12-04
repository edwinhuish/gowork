package model

import "time"

// 账号状态的取值。真实库是 varchar(20)，不是整数开关。
const (
	// UserStatusActive 可登录。
	UserStatusActive = "active"
	// UserStatusDisabled 停用：账号保留，但拒绝登录。
	UserStatusDisabled = "disabled"
)

// User 对应既有系统的 users 表。
//
// 这张表不由本服务创建（连接既有库时 auto_migrate 必须关闭），所以字段严格
// 按真实列定义写，不套用 Base：主键是 varchar(64) 而不是自增整数，且表里
// 既没有 updated_at 也没有 deleted_at —— 删除是硬删除。
//
// 表里还有一批邮件（SMTP/IMAP/DKIM）配置列，本服务不读写它们：它们都有默认值
// 或可空，缺省时不参与 INSERT，因此不必映射进模型。
type User struct {
	ID string `gorm:"column:id;type:varchar(64);primaryKey" json:"id"`
	// Name 是展示名（历史上叫 nickname）。
	Name string `gorm:"column:name;type:varchar(100);not null" json:"name"`
	// Email 是登录标识；库里有唯一索引，比对时统一转小写。
	Email string `gorm:"column:email;type:varchar(180);not null;uniqueIndex" json:"email"`
	// PasswordHash 存 scrypt 摘要（scrypt$salt$hash），任何情况下都不出口。
	PasswordHash string `gorm:"column:password_hash;type:varchar(255);not null" json:"-"`
	// Role 的取值定义在 pkg/role，这里只是一个字符串列。
	Role string `gorm:"column:role;type:varchar(20);not null" json:"role"`
	// TeamID 是所属团队；真实列非空，没有默认值，写入时必须显式给值（可为空串）。
	TeamID string `gorm:"column:team_id;type:varchar(64);not null" json:"team_id"`
	// Avatar 是头像（emoji 之类的短串），可空。
	Avatar string `gorm:"column:avatar;type:varchar(8)" json:"avatar,omitempty"`
	// Status 见 UserStatusXxx；真实列的默认值是 active。
	Status string `gorm:"column:status;type:varchar(20);not null;default:active" json:"status"`
	// AuthVersion 参与会话失效：改密码时自增，旧令牌随之作废。
	AuthVersion int       `gorm:"column:auth_version;type:int;not null;default:1" json:"auth_version"`
	CreatedAt   time.Time `gorm:"column:created_at" json:"created_at"`
	// ExpiresAt 是账号有效期，为空表示不过期。列是 datetime(3)，可空。
	ExpiresAt *time.Time `gorm:"column:expires_at" json:"expires_at,omitempty"`
}

// TableName 指向既有系统的账号表。
func (User) TableName() string { return "users" }

// IsActive 报告账号是否处于可登录状态。
func (u *User) IsActive() bool { return u.Status == UserStatusActive }

// IsExpired 报告账号在 now 时刻是否已过有效期。ExpiresAt 为空表示永不过期。
func (u *User) IsExpired(now time.Time) bool {
	return u.ExpiresAt != nil && !now.Before(*u.ExpiresAt)
}
