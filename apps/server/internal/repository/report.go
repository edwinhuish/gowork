package repository

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"

	"example.com/app/internal/model"
)

// 本文件是报表与团队看板（TODO D1）的聚合查询层。
//
// 排行榜与徽章的计数/求和都下推成 SQL 聚合（gorm 条件聚合 / Raw，写法与
// mail.go 的 FolderStats 同款）；经营快照（executive）因为要逐商机的明细行
// （风险理由、市场分组、按币种分列），Node 本来就是内存派生，Go 侧用同一批
// 行在 service 里派生，保证「聚合数与 Node 一致」而不是两套口径各自算。
//
// 可见性不下推：谁能看谁在 service 层用 authz.CanSeeOwner 算出 ownerId 集合，
// 这里只按 owner_id IN 传参。时间窗一律传 time.Time / 字符串区间，与
// Node 的毫秒时间戳比较等价；时区差异已登记进 docs/contracts/api.md 8f 节。
//
// 仅 mysql 档：SQL 里用了 DATE_FORMAT / TIMESTAMPDIFF 等方言函数，
// service 层对非 mysql 方言直接 501，不会走到这里。

// ReportOwnerWindowStat 是单个 owner 在一个时间窗内的榜单聚合行。
type ReportOwnerWindowStat struct {
	OwnerID      string  `gorm:"column:owner_id"`
	WonAmount    float64 `gorm:"column:won_amount"`
	WonCount     int64   `gorm:"column:won_count"`
	NewCustomers int64   `gorm:"column:new_customers"`
	TotalDeals   int64   `gorm:"column:total_deals"`
	WonTotal     int64   `gorm:"column:won_total"`
	FollowUps    int64   `gorm:"column:follow_ups"`
}

// ReportBadgeStat 是徽章端点的本人聚合行。
type ReportBadgeStat struct {
	WonCount        int64   `gorm:"column:won_count"`
	TotalAmount     float64 `gorm:"column:total_amount"`
	BigDealCount    int64   `gorm:"column:big_deal_count"`
	SampleCount     int64   `gorm:"column:sample_count"`
	CustomerCount   int64   `gorm:"column:customer_count"`
	WeekFollowUps   int64   `gorm:"column:week_follow_ups"`
	MonthWonCount   int64   `gorm:"column:month_won_count"`
	FastCloserDeals int64   `gorm:"column:fast_closer_deals"`
}

// ReportRepository 是报表聚合的数据访问接口。
type ReportRepository interface {
	// LeaderboardWindow 聚合一批 owner 在 [from, to) 窗口内的榜单指标：
	// 窗口内成交金额/笔数、转化客户数、有效商机数（stage≠丢单且未归档）、
	// 累计成交数、跟进事件数。对应 Node buildEntry 的全部输入。
	LeaderboardWindow(ctx context.Context, ownerIDs []string, from, to time.Time) ([]ReportOwnerWindowStat, error)
	// BadgeStat 聚合本人名下的徽章指标；weekFrom 是「近 7 天」下界，
	// monthStart/monthEnd 是本月（服务器本地月）的 [start, end) 边界。
	BadgeStat(ctx context.Context, ownerID string, weekFrom, monthStart, monthEnd time.Time) (*ReportBadgeStat, error)
}

type reportRepository struct{ db *gorm.DB }

// NewReportRepository 构造报表聚合仓储。
func NewReportRepository(db *gorm.DB) ReportRepository { return &reportRepository{db: db} }

func (r *reportRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

// LeaderboardWindow 一条 SQL 算出窗口内全部榜单指标。
//
// 标量子查询按 d.owner_id 关联（GROUP BY 的分组键，ONLY_FULL_GROUP_BY 下合法）；
// 跟进事件数计 deal_events 里属于该 owner 全部商机的事件，不筛窗口内的 stage。
func (r *reportRepository) LeaderboardWindow(ctx context.Context, ownerIDs []string, from, to time.Time) ([]ReportOwnerWindowStat, error) {
	if len(ownerIDs) == 0 {
		return []ReportOwnerWindowStat{}, nil
	}
	var rows []ReportOwnerWindowStat
	err := r.conn(ctx).Raw(`
SELECT d.owner_id AS owner_id,
       COALESCE(SUM(CASE WHEN d.stage = '成交' AND d.stage_changed_at >= ? AND d.stage_changed_at < ? THEN d.amount ELSE 0 END), 0) AS won_amount,
       COALESCE(SUM(CASE WHEN d.stage = '成交' AND d.stage_changed_at >= ? AND d.stage_changed_at < ? THEN 1 ELSE 0 END), 0) AS won_count,
       (SELECT COUNT(*) FROM leads l
         WHERE l.owner_id = d.owner_id AND l.converted_customer_id <> ''
           AND l.created_at >= ? AND l.created_at < ?) AS new_customers,
       COALESCE(SUM(CASE WHEN d.stage <> '丢单' AND d.archived_at IS NULL THEN 1 ELSE 0 END), 0) AS total_deals,
       COALESCE(SUM(CASE WHEN d.stage = '成交' THEN 1 ELSE 0 END), 0) AS won_total,
       (SELECT COUNT(*) FROM deal_events e
         JOIN deals d2 ON d2.id = e.deal_id
         WHERE d2.owner_id = d.owner_id AND e.created_at >= ? AND e.created_at < ?) AS follow_ups
FROM deals d
WHERE d.owner_id IN ?
GROUP BY d.owner_id`,
		from, to, from, to, from, to, from, to, ownerIDs).
		Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("聚合排行榜窗口指标: %w", err)
	}
	return rows, nil
}

// BadgeStat 一条 SQL 算出全部徽章指标。
//
// fastCloser 的「创建时间」取该成交商机最早一条 created 事件的 created_at，
// 没有事件时回退 stage_changed_at；闪电成交 = 成交时间距创建 < 7 天。
func (r *reportRepository) BadgeStat(ctx context.Context, ownerID string, weekFrom, monthStart, monthEnd time.Time) (*ReportBadgeStat, error) {
	var st ReportBadgeStat
	err := r.conn(ctx).Raw(`
SELECT
  (SELECT COUNT(*) FROM deals d WHERE d.owner_id = ? AND d.stage = '成交') AS won_count,
  COALESCE((SELECT SUM(d.amount) FROM deals d WHERE d.owner_id = ? AND d.stage = '成交'), 0) AS total_amount,
  (SELECT COUNT(*) FROM deals d WHERE d.owner_id = ? AND d.stage = '成交' AND d.amount >= 50000) AS big_deal_count,
  (SELECT COUNT(*) FROM deals d WHERE d.owner_id = ? AND d.stage IN ('样品','谈判','成交')) AS sample_count,
  (SELECT COUNT(*) FROM customers c WHERE c.owner_id = ?) AS customer_count,
  (SELECT COUNT(*) FROM deal_events e JOIN deals d2 ON d2.id = e.deal_id
     WHERE d2.owner_id = ? AND e.created_at > ?) AS week_follow_ups,
  (SELECT COUNT(*) FROM deals d WHERE d.owner_id = ? AND d.stage = '成交'
     AND d.stage_changed_at >= ? AND d.stage_changed_at < ?) AS month_won_count,
  (SELECT COUNT(*) FROM deals d WHERE d.owner_id = ? AND d.stage = '成交'
     AND TIMESTAMPDIFF(SECOND,
         COALESCE((SELECT MIN(e.created_at) FROM deal_events e
                    WHERE e.deal_id = d.id AND e.event_type = 'created'),
                  d.stage_changed_at),
         d.stage_changed_at) < 7 * 86400) AS fast_closer_deals`,
		ownerID, ownerID, ownerID, ownerID, ownerID, ownerID, weekFrom,
		ownerID, monthStart, monthEnd, ownerID).
		Scan(&st).Error
	if err != nil {
		return nil, fmt.Errorf("聚合徽章指标 %s: %w", ownerID, err)
	}
	return &st, nil
}

// 编译期锚定模型：表名/列名的变更由 model 的 TableName 与这里联动发现。
var _ = model.Deal{}
