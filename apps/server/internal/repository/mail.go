package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
)

// MailRepository 是邮件中心（TODO D5）的数据访问接口。
//
// 读：账号按团队取（团队共享配置）；邮件按邮箱/文件夹/实体过滤，可见性
// 只按团队——邮件是团队资产，不像待办那样只归个人。写：账号设置是整行
// Save；邮件同步是按唯一键 (mailbox_id, folder, uid) 幂等 upsert。
type MailRepository interface {
	// ---- 账号 ----

	// ListAccounts 取某团队的全部邮件账号。
	ListAccounts(ctx context.Context, teamID string) ([]model.MailAccount, error)
	// GetAccount 按主键取账号；查不到返回 errs.ErrNotFound。
	GetAccount(ctx context.Context, id string) (*model.MailAccount, error)
	// SaveAccount 整行覆盖一条账号设置。
	SaveAccount(ctx context.Context, acc *model.MailAccount) error
	// EachAccount 遍历全部账号（定时同步用；账号表规模很小，全表可接受）。
	EachAccount(ctx context.Context, fn func(acc *model.MailAccount)) error

	// ---- 同步 ----

	// GetSyncState 取某账号某文件夹的同步游标；无记录返回 0 值（false）。
	GetSyncState(ctx context.Context, mailboxID, folder string) (*model.MailSyncState, bool, error)
	// SaveSyncState 写入（或覆盖）同步游标。
	SaveSyncState(ctx context.Context, st *model.MailSyncState) error
	// UpsertMessages 按唯一键幂等写入一批邮件；新邮件打 exists=false 标记，
	// 已存在的更新正文/标志后打 exists=true。返回存在的 UID 集合供游标推进。
	UpsertMessages(ctx context.Context, msgs []*model.MailMessage) (existing map[uint32]bool, err error)
	// ResetFolder 清空某账号某文件夹的已存邮件（UIDVALIDITY 变化后全量重拉）。
	ResetFolder(ctx context.Context, mailboxID, folder string) error
	// DeleteFolderMessages 删除某账号某文件夹的已存邮件（文件夹不再同步时）。
	DeleteFolderMessages(ctx context.Context, mailboxID, folder string) error
	// MaxStoredUID 取某账号某文件夹已存邮件的最大 UID；空文件夹返回 0（false）。
	MaxStoredUID(ctx context.Context, mailboxID, folder string) (uint32, bool, error)

	// ---- 查询 ----

	// ListMessages 按过滤条件取邮件列表（不含正文大字段，列表不传 body）。
	ListMessages(ctx context.Context, q MailMessageQuery) ([]model.MailMessage, int, error)
	// GetMessage 按主键取一封（含正文）；查不到返回 errs.ErrNotFound。
	GetMessage(ctx context.Context, id string) (*model.MailMessage, error)
	// SetRead 更新已读标志。
	SetRead(ctx context.Context, id string, read bool) error
	// FolderStats 按账号聚合各文件夹的（总数, 未读数）。
	FolderStats(ctx context.Context, mailboxID string) ([]MailFolderStat, error)
	// AccountStats 聚合某账号的收/发总数与未读数。
	AccountStats(ctx context.Context, mailboxID string) (MailAccountStat, error)
}

// MailMessageQuery 是邮件列表的过滤条件。
type MailMessageQuery struct {
	TeamID        string // 团队过滤（可见性边界）
	MailboxID     string // 账号；空 = 全部账号
	EntityID      string // 关联业务实体；空 = 不过滤
	Direction     string // in | out；空 = 不过滤
	Kind          string // 归一化文件夹类别；空 = 不过滤
	Folder        string // 文件夹原始名；空 = 不过滤
	Keyword       string // 主题/发件人模糊匹配；空 = 不过滤
	Offset, Limit int
}

// MailFolderStat 是单个文件夹的计数。
type MailFolderStat struct {
	Folder string `json:"folder"`
	Kind   string `json:"kind"`
	Total  int64  `json:"total"`
	Unread int64  `json:"unread"`
}

// MailAccountStat 是账号级计数。
type MailAccountStat struct {
	Total    int64 `json:"total"`
	Unread   int64 `json:"unread"`
	Outgoing int64 `json:"outgoing"`
	Incoming int64 `json:"incoming"`
}

type mailRepository struct{ db *gorm.DB }

// NewMailRepository 构造邮件中心仓储。
func NewMailRepository(db *gorm.DB) MailRepository { return &mailRepository{db: db} }

func (r *mailRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

func (r *mailRepository) ListAccounts(ctx context.Context, teamID string) ([]model.MailAccount, error) {
	var list []model.MailAccount
	err := r.conn(ctx).Where("team_id = ?", teamID).Order("created_at ASC").Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询团队 %s 的邮件账号: %w", teamID, err)
	}
	return list, nil
}

func (r *mailRepository) GetAccount(ctx context.Context, id string) (*model.MailAccount, error) {
	var acc model.MailAccount
	err := r.conn(ctx).Where("id = ?", id).First(&acc).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errs.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("查询邮件账号 %s: %w", id, err)
	}
	return &acc, nil
}

func (r *mailRepository) SaveAccount(ctx context.Context, acc *model.MailAccount) error {
	if err := r.conn(ctx).Save(acc).Error; err != nil {
		return fmt.Errorf("保存邮件账号 %s: %w", acc.ID, err)
	}
	return nil
}

func (r *mailRepository) EachAccount(ctx context.Context, fn func(acc *model.MailAccount)) error {
	var list []model.MailAccount
	if err := r.conn(ctx).Order("created_at ASC").Find(&list).Error; err != nil {
		return fmt.Errorf("遍历邮件账号: %w", err)
	}
	for i := range list {
		fn(&list[i])
	}
	return nil
}

func (r *mailRepository) GetSyncState(ctx context.Context, mailboxID, folder string) (*model.MailSyncState, bool, error) {
	var st model.MailSyncState
	err := r.conn(ctx).Where("mailbox_id = ? AND folder = ?", mailboxID, folder).First(&st).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("查询邮件同步游标 %s/%s: %w", mailboxID, folder, err)
	}
	return &st, true, nil
}

func (r *mailRepository) SaveSyncState(ctx context.Context, st *model.MailSyncState) error {
	if err := r.conn(ctx).Save(st).Error; err != nil {
		return fmt.Errorf("保存邮件同步游标 %s/%s: %w", st.MailboxID, st.Folder, err)
	}
	return nil
}

func (r *mailRepository) UpsertMessages(ctx context.Context, msgs []*model.MailMessage) (map[uint32]bool, error) {
	if len(msgs) == 0 {
		return map[uint32]bool{}, nil
	}
	existing := make(map[uint32]bool, len(msgs))
	now := time.Now()
	for _, m := range msgs {
		var old model.MailMessage
		err := r.conn(ctx).
			Where("mailbox_id = ? AND folder = ? AND uid = ?", m.MailboxID, m.Folder, m.UID).
			First(&old).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			m.CreatedAt = now
			m.UpdatedAt = now
			if err := r.conn(ctx).Create(m).Error; err != nil {
				return nil, fmt.Errorf("写入邮件 %s/%s uid=%d: %w", m.MailboxID, m.Folder, m.UID, err)
			}
		case err != nil:
			return nil, fmt.Errorf("查询邮件 %s/%s uid=%d: %w", m.MailboxID, m.Folder, m.UID, err)
		default:
			// 已存在：保留 ID / 标志 / 归属与实体关联，只刷新可变字段。
			existing[m.UID] = true
			m.ID = old.ID
			m.Read = old.Read
			m.OwnerID = old.OwnerID
			m.TeamID = old.TeamID
			m.EntityID = old.EntityID
			m.CreatedAt = old.CreatedAt
			m.UpdatedAt = now
			if err := r.conn(ctx).Save(m).Error; err != nil {
				return nil, fmt.Errorf("更新邮件 %s/%s uid=%d: %w", m.MailboxID, m.Folder, m.UID, err)
			}
		}
	}
	return existing, nil
}

func (r *mailRepository) ResetFolder(ctx context.Context, mailboxID, folder string) error {
	if err := r.DeleteFolderMessages(ctx, mailboxID, folder); err != nil {
		return err
	}
	if err := r.conn(ctx).
		Where("mailbox_id = ? AND folder = ?", mailboxID, folder).
		Delete(&model.MailSyncState{}).Error; err != nil {
		return fmt.Errorf("清空同步游标 %s/%s: %w", mailboxID, folder, err)
	}
	return nil
}

func (r *mailRepository) DeleteFolderMessages(ctx context.Context, mailboxID, folder string) error {
	if err := r.conn(ctx).
		Where("mailbox_id = ? AND folder = ?", mailboxID, folder).
		Delete(&model.MailMessage{}).Error; err != nil {
		return fmt.Errorf("清空邮件 %s/%s: %w", mailboxID, folder, err)
	}
	return nil
}

func (r *mailRepository) MaxStoredUID(ctx context.Context, mailboxID, folder string) (uint32, bool, error) {
	var max *uint32
	err := r.conn(ctx).
		Model(&model.MailMessage{}).
		Select("MAX(uid)").
		Where("mailbox_id = ? AND folder = ?", mailboxID, folder).
		Scan(&max).Error
	if err != nil {
		return 0, false, fmt.Errorf("查询邮件最大 UID %s/%s: %w", mailboxID, folder, err)
	}
	if max == nil {
		return 0, false, nil
	}
	return *max, true, nil
}

func (r *mailRepository) ListMessages(ctx context.Context, q MailMessageQuery) ([]model.MailMessage, int, error) {
	conn := r.conn(ctx).Model(&model.MailMessage{}).Where("team_id = ?", q.TeamID)
	if q.MailboxID != "" {
		conn = conn.Where("mailbox_id = ?", q.MailboxID)
	}
	if q.EntityID != "" {
		conn = conn.Where("entity_id = ?", q.EntityID)
	}
	if q.Direction != "" {
		conn = conn.Where("direction = ?", q.Direction)
	}
	if q.Kind != "" {
		conn = conn.Where("kind = ?", q.Kind)
	}
	if q.Folder != "" {
		conn = conn.Where("folder = ?", q.Folder)
	}
	if q.Keyword != "" {
		kw := "%" + q.Keyword + "%"
		conn = conn.Where("subject LIKE ? OR from_addr LIKE ?", kw, kw)
	}
	var total int64
	if err := conn.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("统计邮件总数: %w", err)
	}
	var list []model.MailMessage
	err := conn.
		Omit("body").
		Order("sent_at DESC, uid DESC").
		Offset(q.Offset).Limit(q.Limit).
		Find(&list).Error
	if err != nil {
		return nil, 0, fmt.Errorf("查询邮件列表: %w", err)
	}
	return list, int(total), nil
}

func (r *mailRepository) GetMessage(ctx context.Context, id string) (*model.MailMessage, error) {
	var msg model.MailMessage
	err := r.conn(ctx).Where("id = ?", id).First(&msg).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errs.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("查询邮件 %s: %w", id, err)
	}
	return &msg, nil
}

func (r *mailRepository) SetRead(ctx context.Context, id string, read bool) error {
	res := r.conn(ctx).Model(&model.MailMessage{}).
		Where("id = ?", id).
		Updates(map[string]any{"read": read, "updated_at": time.Now()})
	if res.Error != nil {
		return fmt.Errorf("更新邮件已读标志 %s: %w", id, res.Error)
	}
	if res.RowsAffected == 0 {
		return errs.ErrNotFound
	}
	return nil
}

func (r *mailRepository) FolderStats(ctx context.Context, mailboxID string) ([]MailFolderStat, error) {
	var stats []MailFolderStat
	err := r.conn(ctx).
		Model(&model.MailMessage{}).
		Select("folder, MAX(kind) AS kind, COUNT(*) AS total, SUM(CASE WHEN read THEN 0 ELSE 1 END) AS unread").
		Where("mailbox_id = ?", mailboxID).
		Group("folder").
		Order("folder ASC").
		Scan(&stats).Error
	if err != nil {
		return nil, fmt.Errorf("聚合邮件文件夹 %s: %w", mailboxID, err)
	}
	return stats, nil
}

func (r *mailRepository) AccountStats(ctx context.Context, mailboxID string) (MailAccountStat, error) {
	var st MailAccountStat
	err := r.conn(ctx).
		Model(&model.MailMessage{}).
		Select("COUNT(*) AS total, SUM(CASE WHEN read THEN 0 ELSE 1 END) AS unread, "+
			"SUM(CASE WHEN direction = 'out' THEN 1 ELSE 0 END) AS outgoing, "+
			"SUM(CASE WHEN direction = 'in' THEN 1 ELSE 0 END) AS incoming").
		Where("mailbox_id = ?", mailboxID).
		Scan(&st).Error
	if err != nil {
		return MailAccountStat{}, fmt.Errorf("聚合邮件账号 %s: %w", mailboxID, err)
	}
	return st, nil
}
