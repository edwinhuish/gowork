package repository

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
)

// AppSettingRepository 是 app_settings KV 表的数据访问接口（插件域设置持久化）。
type AppSettingRepository interface {
	// Get 取一个键的值；不存在返回 errs.ErrNotFound。
	Get(ctx context.Context, key string) (string, error)
	// Set 按 key upsert（value 覆盖，updatedAt 刷新）。
	Set(ctx context.Context, key, value string) error
}

type appSettingRepository struct{ db *gorm.DB }

// NewAppSettingRepository 构造 app_settings 仓储。
func NewAppSettingRepository(db *gorm.DB) AppSettingRepository {
	return &appSettingRepository{db: db}
}

func (r *appSettingRepository) Get(ctx context.Context, key string) (string, error) {
	var row model.AppSetting
	if err := r.db.WithContext(ctx).Where("setting_key = ?", key).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", errs.ErrNotFound
		}
		return "", err
	}
	return row.SettingValue, nil
}

func (r *appSettingRepository) Set(ctx context.Context, key, value string) error {
	now := time.Now()
	row := model.AppSetting{SettingKey: key, SettingValue: value, UpdatedAt: &now}
	return r.db.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "setting_key"}},
			DoUpdates: clause.AssignmentColumns([]string{"setting_value", "updated_at"}),
		}).
		Create(&row).Error
}
