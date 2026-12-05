package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
)

// LeadRepository 是线索读模型的数据访问接口。
//
// 目前只服务线索列表端点（纯读，含回收站）。写入路径等到实现增删改时再加。
// 可见性规则与回收站开关是业务规则，放在 service 层；仓储只提供「按团队取」这类原始查询。
type LeadRepository interface {
	// ListByTeam 取某团队的全部线索（含已进回收站的），按创建时间倒序。
	//
	// 回收站与未回收的拆分由 service 依据 deleted_at 过滤：Node 的 GET /api/leads
	// 是在内存里按 trash 开关二选一，取数本身不区分。
	ListByTeam(ctx context.Context, teamID string) ([]model.Lead, error)
}

type leadRepository struct {
	db *gorm.DB
}

// NewLeadRepository 构造线索仓储。
func NewLeadRepository(db *gorm.DB) LeadRepository {
	return &leadRepository{db: db}
}

// conn 取这次操作该用的连接：ctx 里带着事务就用事务，否则用池子。
func (r *leadRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

func (r *leadRepository) ListByTeam(ctx context.Context, teamID string) ([]model.Lead, error) {
	var list []model.Lead
	err := r.conn(ctx).Where("team_id = ?", teamID).Order("created_at DESC").Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询团队 %s 的线索: %w", teamID, err)
	}
	return list, nil
}
