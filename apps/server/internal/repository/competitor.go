package repository

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
)

// CompetitorRepository 是竞争对手的数据访问接口（列表 + 写端点，契约 6g.3）。
type CompetitorRepository interface {
	// ListByTeam 取某团队的全部竞争对手，顺序对齐 Node loadCompetitors。
	ListByTeam(ctx context.Context, teamID string) ([]model.Competitor, error)

	// GetByID 按主键取一条；不存在返回 errs.ErrNotFound。
	GetByID(ctx context.Context, id string) (*model.Competitor, error)

	// Create 插入一条竞争对手。
	Create(ctx context.Context, c *model.Competitor) error

	// Update 整行覆盖更新。
	Update(ctx context.Context, c *model.Competitor) error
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

func (r *competitorRepository) GetByID(ctx context.Context, id string) (*model.Competitor, error) {
	var c model.Competitor
	if err := r.conn(ctx).Where("id = ?", id).First(&c).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.ErrNotFound
		}
		return nil, err
	}
	return &c, nil
}

func (r *competitorRepository) Create(ctx context.Context, c *model.Competitor) error {
	if err := r.conn(ctx).Create(c).Error; err != nil {
		return fmt.Errorf("插入竞争对手: %w", err)
	}
	return nil
}

func (r *competitorRepository) Update(ctx context.Context, c *model.Competitor) error {
	if err := r.conn(ctx).Save(c).Error; err != nil {
		return fmt.Errorf("更新竞争对手: %w", err)
	}
	return nil
}
