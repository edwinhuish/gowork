package service

import (
	"context"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/repository"
)

// UserService 提供账号管理相关的读取能力。
type UserService interface {
	// ListAccounts 返回账号管理列表；调用方负责校验「账号管理权限」。
	ListAccounts(ctx context.Context) ([]dto.AccountUser, error)
}

type userService struct {
	users repository.UserRepository
}

// NewUserService 构造账号服务。
func NewUserService(users repository.UserRepository) UserService {
	return &userService{users: users}
}

// ListAccounts 把 users 表映射为 accountUser 列表。
func (s *userService) ListAccounts(ctx context.Context) ([]dto.AccountUser, error) {
	users, err := s.users.List(ctx)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	out := make([]dto.AccountUser, 0, len(users))
	for i := range users {
		out = append(out, toAccountUser(&users[i], now))
	}
	return out, nil
}
