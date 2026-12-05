package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
)

// WecomMessageRepository 是企微消息的只读数据访问接口。
//
// 可见性（canSeeOwner）是业务规则，放在 service；仓储只提供「按团队取全集 / 取全量」。
// Node loadWecomMessages 用 `SELECT *` 不排序，这里同样不排序，保持库返回顺序。
type WecomMessageRepository interface {
	// ListByTeam 取某团队的全部企微消息，顺序对齐 Node loadWecomMessages（不排序）。
	ListByTeam(ctx context.Context, teamID string) ([]model.WecomMessage, error)
	// ListAll 取全部团队的企微消息（super_admin 全量），不排序。
	ListAll(ctx context.Context) ([]model.WecomMessage, error)
}

type wecomMessageRepository struct {
	db *gorm.DB
}

// NewWecomMessageRepository 构造企微消息仓储。
func NewWecomMessageRepository(db *gorm.DB) WecomMessageRepository {
	return &wecomMessageRepository{db: db}
}

func (r *wecomMessageRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

func (r *wecomMessageRepository) ListByTeam(ctx context.Context, teamID string) ([]model.WecomMessage, error) {
	var list []model.WecomMessage
	if err := r.conn(ctx).Where("team_id = ?", teamID).Find(&list).Error; err != nil {
		return nil, fmt.Errorf("查询团队 %s 的企微消息: %w", teamID, err)
	}
	return list, nil
}

func (r *wecomMessageRepository) ListAll(ctx context.Context) ([]model.WecomMessage, error) {
	var list []model.WecomMessage
	if err := r.conn(ctx).Find(&list).Error; err != nil {
		return nil, fmt.Errorf("查询全部企微消息: %w", err)
	}
	return list, nil
}
