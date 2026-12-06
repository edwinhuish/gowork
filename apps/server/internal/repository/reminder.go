package repository

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
)

// ReminderRepository 是提醒读模型的数据访问接口（仅服务 GET /api/reminders 列表）。
//
// 可见性（canSeeOwner）是业务规则，放在 service 层；仓储只提供「按团队取全集」。
// Node loadReminders 用 `SELECT * FROM reminders` 不排序，这里同样不排序，
// 保持与 Node 一致的库返回顺序。
type ReminderRepository interface {
	// ListByTeam 取某团队的全部提醒规则，顺序对齐 Node loadReminders（不排序）。
	ListByTeam(ctx context.Context, teamID string) ([]model.Reminder, error)
	// ListAll 取全部团队的全部提醒规则（super_admin 全量），不排序。
	ListAll(ctx context.Context) ([]model.Reminder, error)
	// GetByID 按主键取一条；查不到返回 errs.ErrNotFound。
	GetByID(ctx context.Context, id string) (*model.Reminder, error)
	// Create 新建一条提醒规则。ID 由调用方生成后填进 model 再传入。
	Create(ctx context.Context, reminder *model.Reminder) error
	// Update 按主键整行覆盖（写路径先查后改，不用 Updates 避免零值被吞）。
	Update(ctx context.Context, reminder *model.Reminder) error
}

type reminderRepository struct {
	db *gorm.DB
}

// NewReminderRepository 构造提醒仓储。
func NewReminderRepository(db *gorm.DB) ReminderRepository {
	return &reminderRepository{db: db}
}

func (r *reminderRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

func (r *reminderRepository) ListByTeam(ctx context.Context, teamID string) ([]model.Reminder, error) {
	var list []model.Reminder
	err := r.conn(ctx).
		Where("team_id = ?", teamID).
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询团队 %s 的提醒规则: %w", teamID, err)
	}
	return list, nil
}

func (r *reminderRepository) ListAll(ctx context.Context) ([]model.Reminder, error) {
	var list []model.Reminder
	err := r.conn(ctx).Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询全部提醒规则: %w", err)
	}
	return list, nil
}

func (r *reminderRepository) GetByID(ctx context.Context, id string) (*model.Reminder, error) {
	var reminder model.Reminder
	err := r.conn(ctx).Where("id = ?", id).First(&reminder).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errs.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("查询提醒规则 %s: %w", id, err)
	}
	return &reminder, nil
}

func (r *reminderRepository) Create(ctx context.Context, reminder *model.Reminder) error {
	if err := r.conn(ctx).Create(reminder).Error; err != nil {
		return fmt.Errorf("写入提醒规则 %s: %w", reminder.ID, err)
	}
	return nil
}

func (r *reminderRepository) Update(ctx context.Context, reminder *model.Reminder) error {
	if err := r.conn(ctx).Save(reminder).Error; err != nil {
		return fmt.Errorf("更新提醒规则 %s: %w", reminder.ID, err)
	}
	return nil
}
