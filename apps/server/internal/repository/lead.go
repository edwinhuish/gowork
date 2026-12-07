package repository

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
)

// LeadRepository 是线索读写的数据访问接口。
//
// 读方法服务线索列表端点；写方法服务线索创建 / 更新 / 回收站 / 跟进记录
// （契约 6a 节）。可见性规则与回收站开关是业务规则，放在 service 层；
// 仓储只提供「按团队取」「按主键取」这类原始查询。
type LeadRepository interface {
	// ListByTeam 取某团队的全部线索（含已进回收站的），按创建时间倒序。
	//
	// 回收站与未回收的拆分由 service 依据 deleted_at 过滤：Node 的 GET /api/leads
	// 是在内存里按 trash 开关二选一，取数本身不区分。
	ListByTeam(ctx context.Context, teamID string) ([]model.Lead, error)
	// GetByID 按主键取一条线索，查不到返回 gorm.ErrRecordNotFound。
	GetByID(ctx context.Context, id string) (*model.Lead, error)
	// Create 新建一条线索。ID 由调用方生成后填进 model 再传入。
	Create(ctx context.Context, lead *model.Lead) error
	// Update 保存线索的全量字段（写路径已先按主键查出再改，按主键整行覆盖；
	// Updates 的零值检查会吞清空操作，见 repository/customer.go 的 Update 注释）。
	Update(ctx context.Context, lead *model.Lead) error
	// Delete 按主键删除线索，返回删除行数。
	Delete(ctx context.Context, id string) (int64, error)
	// CreateActivity 新建一条线索跟进记录。ID 由调用方生成后填进 model 再传入。
	CreateActivity(ctx context.Context, activity *model.LeadActivity) error
	// CreateSourceEvent 新建一条线索来源事件。ID 由调用方生成后填进 model 再传入。
	CreateSourceEvent(ctx context.Context, event *model.LeadSourceEvent) error
	// FindSourceEvent 按「操作人 + 渠道 + 外部 ID」取来源事件（线索幂等查重用）。
	// 未命中返回 (nil, nil)——这是业务上的「没有重复」，不是错误。
	FindSourceEvent(ctx context.Context, ownerID, channel, externalID string) (*model.LeadSourceEvent, error)
	// CountSourceEventsByLead 取某线索的来源事件条数（永久删除回执用）。
	CountSourceEventsByLead(ctx context.Context, leadID string) (int64, error)
	// DeleteSourceEventsByLead 删除某线索的全部来源事件，返回删除行数。
	DeleteSourceEventsByLead(ctx context.Context, leadID string) (int64, error)
	// DeleteActivitiesByLead 删除某线索的全部跟进记录，返回删除行数。
	DeleteActivitiesByLead(ctx context.Context, leadID string) (int64, error)
	// FindProspectSourceEvent 按渠道 + 外部 ID 找智能获客来源事件（转化拦截用）。
	// 与 FindSourceEvent 不同：不看 owner_id（PROSPECT 渠道的写入人是当时的操作人，
	// 转化时只按业务键定位）；未命中返回 (nil, nil)。
	FindProspectSourceEvent(ctx context.Context, channel, externalID string) (*model.LeadSourceEvent, error)
	// ListConversionSourceEvents 取某线索的搜客转化来源事件（发信资格的搜客血缘判定用），
	// 按 received_at 倒序。过滤口径与 Node leadLineage 一致：
	// lead_id + team_id + owner_id + channel=prospect_conversion。
	ListConversionSourceEvents(ctx context.Context, leadID, teamID, ownerID string) ([]model.LeadSourceEvent, error)
	// ListAssignments 取某团队的可展示指派记录（leadAssignmentRows 的数据源）。
	//
	// 只按团队取最近一次指派非空的线索；「tenantWide / 本人指派 / 本人名下」三选一的
	// 裁剪与 assignedBy 倒序排序是业务规则，放 service 层。
	ListAssignments(ctx context.Context, teamID string) ([]model.Lead, error)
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

func (r *leadRepository) GetByID(ctx context.Context, id string) (*model.Lead, error) {
	var lead model.Lead
	err := r.conn(ctx).Where("id = ?", id).First(&lead).Error
	if err != nil {
		return nil, err
	}
	return &lead, nil
}

func (r *leadRepository) Create(ctx context.Context, lead *model.Lead) error {
	if err := r.conn(ctx).Create(lead).Error; err != nil {
		return fmt.Errorf("写入线索: %w", err)
	}
	return nil
}

// Update 按主键整行覆盖。不要用 Updates（按非零列）：清空字段会被零值检查吞掉，
// 与 Node 的 Object.assign 语义不一致。
func (r *leadRepository) Update(ctx context.Context, lead *model.Lead) error {
	if err := r.conn(ctx).Save(lead).Error; err != nil {
		return fmt.Errorf("更新线索 %s: %w", lead.ID, err)
	}
	return nil
}

func (r *leadRepository) Delete(ctx context.Context, id string) (int64, error) {
	res := r.conn(ctx).Where("id = ?", id).Delete(&model.Lead{})
	if res.Error != nil {
		return 0, fmt.Errorf("删除线索 %s: %w", id, res.Error)
	}
	return res.RowsAffected, nil
}

func (r *leadRepository) CreateActivity(ctx context.Context, activity *model.LeadActivity) error {
	if err := r.conn(ctx).Create(activity).Error; err != nil {
		return fmt.Errorf("写入线索跟进记录: %w", err)
	}
	return nil
}

func (r *leadRepository) CreateSourceEvent(ctx context.Context, event *model.LeadSourceEvent) error {
	if err := r.conn(ctx).Create(event).Error; err != nil {
		return fmt.Errorf("写入线索来源事件: %w", err)
	}
	return nil
}

func (r *leadRepository) FindSourceEvent(ctx context.Context, ownerID, channel, externalID string) (*model.LeadSourceEvent, error) {
	var event model.LeadSourceEvent
	err := r.conn(ctx).
		Where("owner_id = ? AND channel = ? AND external_id = ?", ownerID, channel, externalID).
		First(&event).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("查询线索来源事件: %w", err)
	}
	return &event, nil
}

func (r *leadRepository) CountSourceEventsByLead(ctx context.Context, leadID string) (int64, error) {
	var n int64
	err := r.conn(ctx).Model(&model.LeadSourceEvent{}).
		Where("lead_id = ?", leadID).Count(&n).Error
	if err != nil {
		return 0, fmt.Errorf("统计线索来源事件: %w", err)
	}
	return n, nil
}

func (r *leadRepository) DeleteSourceEventsByLead(ctx context.Context, leadID string) (int64, error) {
	res := r.conn(ctx).Where("lead_id = ?", leadID).Delete(&model.LeadSourceEvent{})
	if res.Error != nil {
		return 0, fmt.Errorf("删除线索来源事件: %w", res.Error)
	}
	return res.RowsAffected, nil
}

func (r *leadRepository) DeleteActivitiesByLead(ctx context.Context, leadID string) (int64, error) {
	res := r.conn(ctx).Where("lead_id = ?", leadID).Delete(&model.LeadActivity{})
	if res.Error != nil {
		return 0, fmt.Errorf("删除线索跟进记录: %w", res.Error)
	}
	return res.RowsAffected, nil
}

func (r *leadRepository) FindProspectSourceEvent(ctx context.Context, channel, externalID string) (*model.LeadSourceEvent, error) {
	var event model.LeadSourceEvent
	err := r.conn(ctx).
		Where("channel = ? AND external_id = ?", channel, externalID).
		First(&event).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("查询智能获客来源事件: %w", err)
	}
	return &event, nil
}

func (r *leadRepository) ListConversionSourceEvents(ctx context.Context, leadID, teamID, ownerID string) ([]model.LeadSourceEvent, error) {
	var list []model.LeadSourceEvent
	err := r.conn(ctx).
		Where("lead_id = ? AND team_id = ? AND owner_id = ? AND channel = ?",
			leadID, teamID, ownerID, "prospect_conversion").
		Order("received_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询线索搜客转化来源事件: %w", err)
	}
	return list, nil
}

func (r *leadRepository) ListAssignments(ctx context.Context, teamID string) ([]model.Lead, error) {
	var list []model.Lead
	err := r.conn(ctx).
		Where("team_id = ? AND assigned_by <> ?", teamID, "").
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询团队 %s 的指派线索: %w", teamID, err)
	}
	return list, nil
}
