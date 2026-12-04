package bootstrap

import (
	"context"
	"errors"
	"fmt"

	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/pkg/role"
	"example.com/app/internal/repository"
	"example.com/app/internal/service"
)

// seed 写入开发所需的初始账号。
//
// 只在 database.seed=true 时执行，且以「账号已存在」为幂等条件：
// 反复重启不会重复插入，也不会把改过的密码重置回默认值。
//
// 连接既有系统库时 legacy=true 会强制 seed=false（config.Validate 拒绝启动），
// 所以这里的写入只会发生在模板自己的库上。
func (a *App) seed(
	ctx context.Context, users repository.UserRepository, auth service.AuthService,
) error {
	email := a.Config.App.SeedAdminEmail

	if _, err := users.FindByEmail(ctx, email); err == nil {
		a.Log.Info("初始账号已存在，跳过种子数据", "email", email)
		return nil
	} else if !errors.Is(err, errs.ErrNotFound) {
		return fmt.Errorf("查询初始账号: %w", err)
	}

	hash, err := auth.HashPassword(a.Config.App.SeedAdminPassword)
	if err != nil {
		return err
	}

	admin := &model.User{
		ID:           "seed-admin",
		Name:         "管理员",
		Email:        email,
		PasswordHash: hash,
		Role:         role.Admin,
		Status:       model.UserStatusActive,
		AuthVersion:  1,
	}
	if err := users.Create(ctx, admin); err != nil {
		return fmt.Errorf("创建初始账号: %w", err)
	}

	a.Log.Warn("已创建初始管理员账号，请尽快修改密码", "email", email)
	return nil
}
