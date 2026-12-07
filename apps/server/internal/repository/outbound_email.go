package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"example.com/app/internal/model"
)

// OutboundEmailRepository 是发信台账与外联触点的数据访问接口（契约 6x 节）。
//
// 服务线索发信端点的幂等查重、风控限额与留痕：台账按 (owner_id, request_id)
// 幂等，触点按 (owner_id, prospect_candidate_id, request_id) 幂等。
// Find* 未命中返回 (nil, nil)——业务上的「没有重复」，不是错误。
type OutboundEmailRepository interface {
	// FindLogByRequest 按 (owner_id, request_id) 取发信台账（幂等查重）。
	FindLogByRequest(ctx context.Context, ownerID, requestID string) (*model.OutboundEmailLog, error)
	// CreateLog 新建台账行（先落 pending 账，再派发 SMTP）。ID 由调用方生成后填进 model。
	CreateLog(ctx context.Context, log *model.OutboundEmailLog) error
	// UpdateLog 整行保存台账（pending → sent / uncertain 的状态推进）。
	UpdateLog(ctx context.Context, log *model.OutboundEmailLog) error
	// ListSentLogsSince 取某业务员某时间以来派发成功的台账（风控限额的数据源；
	// Node 的三条限额都在这份列表上内存过滤）。dispatch_status 为空按 sent 兜底。
	ListSentLogsSince(ctx context.Context, ownerID string, since time.Time) ([]model.OutboundEmailLog, error)
	// FindTouchpoint 按 (owner_id, request_id) 取触点（重放判定）。requestId 传入
	// 含 `send:` 前缀的完整触点编号。
	FindTouchpoint(ctx context.Context, ownerID, requestID string) (*model.ProspectTouchpoint, error)
	// CreateTouchpoint 新建触点。ID 由调用方生成后填进 model。
	CreateTouchpoint(ctx context.Context, tp *model.ProspectTouchpoint) error
}

type outboundEmailRepository struct {
	db *gorm.DB
}

// NewOutboundEmailRepository 构造发信台账仓储。
func NewOutboundEmailRepository(db *gorm.DB) OutboundEmailRepository {
	return &outboundEmailRepository{db: db}
}

// conn 取这次操作该用的连接：ctx 里带着事务就用事务，否则用池子。
func (r *outboundEmailRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

func (r *outboundEmailRepository) FindLogByRequest(ctx context.Context, ownerID, requestID string) (*model.OutboundEmailLog, error) {
	var log model.OutboundEmailLog
	err := r.conn(ctx).
		Where("owner_id = ? AND request_id = ?", ownerID, requestID).
		First(&log).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("查询发信台账: %w", err)
	}
	return &log, nil
}

func (r *outboundEmailRepository) CreateLog(ctx context.Context, log *model.OutboundEmailLog) error {
	if err := r.conn(ctx).Create(log).Error; err != nil {
		return fmt.Errorf("写入发信台账: %w", err)
	}
	return nil
}

func (r *outboundEmailRepository) UpdateLog(ctx context.Context, log *model.OutboundEmailLog) error {
	if err := r.conn(ctx).Save(log).Error; err != nil {
		return fmt.Errorf("更新发信台账 %s: %w", log.ID, err)
	}
	return nil
}

func (r *outboundEmailRepository) ListSentLogsSince(ctx context.Context, ownerID string, since time.Time) ([]model.OutboundEmailLog, error) {
	var list []model.OutboundEmailLog
	err := r.conn(ctx).
		Where("owner_id = ? AND sent_at >= ? AND (dispatch_status = ? OR dispatch_status = '')",
			ownerID, since, "sent").
		Order("sent_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询发信台账统计: %w", err)
	}
	return list, nil
}

func (r *outboundEmailRepository) FindTouchpoint(ctx context.Context, ownerID, requestID string) (*model.ProspectTouchpoint, error) {
	var tp model.ProspectTouchpoint
	err := r.conn(ctx).
		Where("owner_id = ? AND request_id = ?", ownerID, requestID).
		First(&tp).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("查询外联触点: %w", err)
	}
	return &tp, nil
}

func (r *outboundEmailRepository) CreateTouchpoint(ctx context.Context, tp *model.ProspectTouchpoint) error {
	if err := r.conn(ctx).Create(tp).Error; err != nil {
		return fmt.Errorf("写入外联触点: %w", err)
	}
	return nil
}
