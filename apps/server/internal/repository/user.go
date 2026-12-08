package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
)

// UserRepository 是账号的数据访问接口。
//
// 不嵌入 Base[model.User]：那张表是 varchar(64) 主键、没有软删除，
// Base 的 FindByID / DeleteByID 都假设自增整数主键加 deleted_at 标记。
type UserRepository interface {
	Create(ctx context.Context, u *model.User) error
	FindByID(ctx context.Context, id string) (*model.User, error)
	// FindByEmail 按登录标识查账号。邮箱在库里大小写敏感（utf8mb4 的排序规则
	// 也可能因部署而异），这里统一转小写后再比对，落库时同理。
	FindByEmail(ctx context.Context, email string) (*model.User, error)
	List(ctx context.Context) ([]model.User, error)
	// ListByIDs 按 id 批量取账号，供客户列表补 ownerName / operatorName。
	// 空入参直接返回空切片，不会退化成「取全部」。
	ListByIDs(ctx context.Context, ids []string) ([]model.User, error)
	// ListActiveByTeam 按团队取在职（status=active）账号，供公海负责人下拉。
	// 与 Node prospectAssigneesFor 一致：只按 status 过滤、不排序（保持库返回顺序）。
	ListActiveByTeam(ctx context.Context, teamID string) ([]model.User, error)
	// UpdateReportNote 更新某账号的经营快照备注（TODO D1）。
	UpdateReportNote(ctx context.Context, userID, note string) error
}

type userRepository struct {
	db *gorm.DB
}

// NewUserRepository 构造账号仓储。
func NewUserRepository(db *gorm.DB) UserRepository {
	return &userRepository{db: db}
}

// conn 取这次操作该用的连接：ctx 里带着事务就用事务，否则用池子。
func (r *userRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

func (r *userRepository) Create(ctx context.Context, u *model.User) error {
	u.Email = strings.ToLower(u.Email)
	if err := r.conn(ctx).Create(u).Error; err != nil {
		return fmt.Errorf("创建账号 %s: %w", u.Email, err)
	}
	return nil
}

func (r *userRepository) FindByID(ctx context.Context, id string) (*model.User, error) {
	var u model.User
	err := r.conn(ctx).Where("id = ?", id).First(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errs.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("查询账号 id=%s: %w", id, err)
	}
	return &u, nil
}

func (r *userRepository) FindByEmail(ctx context.Context, email string) (*model.User, error) {
	var u model.User
	err := r.conn(ctx).Where("email = ?", strings.ToLower(email)).First(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errs.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("按邮箱查询账号 %s: %w", email, err)
	}
	return &u, nil
}

func (r *userRepository) List(ctx context.Context) ([]model.User, error) {
	var list []model.User
	if err := r.conn(ctx).Order("id ASC").Find(&list).Error; err != nil {
		return nil, fmt.Errorf("查询账号列表: %w", err)
	}
	return list, nil
}

func (r *userRepository) ListByIDs(ctx context.Context, ids []string) ([]model.User, error) {
	if len(ids) == 0 {
		return []model.User{}, nil
	}
	var list []model.User
	if err := r.conn(ctx).Where("id IN ?", ids).Find(&list).Error; err != nil {
		return nil, fmt.Errorf("按 id 批量查询账号: %w", err)
	}
	return list, nil
}

// ListActiveByTeam 取指定团队的在职账号。
//
// 对齐 Node prospectAssigneesFor：getStore().users.filter(status==="active" && teamId===user.teamId)，
// 不排序，保持库返回顺序（对拍时需要两边顺序一致）。
func (r *userRepository) ListActiveByTeam(ctx context.Context, teamID string) ([]model.User, error) {
	var list []model.User
	if err := r.conn(ctx).
		Where("team_id = ? AND status = ?", teamID, model.UserStatusActive).
		Find(&list).Error; err != nil {
		return nil, fmt.Errorf("按团队查询在职账号 %s: %w", teamID, err)
	}
	return list, nil
}

// UpdateReportNote 写入经营快照备注；账号不存在时返回 errs.ErrNotFound。
func (r *userRepository) UpdateReportNote(ctx context.Context, userID, note string) error {
	res := r.conn(ctx).Model(&model.User{}).
		Where("id = ?", userID).
		Update("report_note", note)
	if res.Error != nil {
		return fmt.Errorf("更新账号 %s 的经营备注: %w", userID, res.Error)
	}
	if res.RowsAffected == 0 {
		return errs.ErrNotFound
	}
	return nil
}
