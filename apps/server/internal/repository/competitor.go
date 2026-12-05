package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
)

// CompetitorRepository 是竞争对手读模型的数据访问接口（仅服务 GET /api/competitors）。
type CompetitorRepository interface {
	// ListByTeam 取某团队的全部竞争对手，顺序对齐 Node loadCompetitors。
	ListByTeam(ctx context.Context, teamID string) ([]model.Competitor, error)
}

type competitorRepository struct {
	db *gorm.DB
}

// NewCompetitorRepository 构造竞争对手仓储。
func NewCompetitorRepository(db *gorm.DB) CompetitorRepository {
	return &competitorRepository{db: db}
}

func (r *competitorRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

// ListByTeam 复刻 Node 的 `ORDER BY threat_level = 'high' DESC, updated_at DESC`：
// 高威胁优先，同组内按更新时间倒序。
func (r *competitorRepository) ListByTeam(ctx context.Context, teamID string) ([]model.Competitor, error) {
	var list []model.Competitor
	err := r.conn(ctx).
		Where("team_id = ?", teamID).
		Order("threat_level = 'high' DESC, updated_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询团队 %s 的竞争对手: %w", teamID, err)
	}
	return list, nil
}
