package handler

import (
	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/service"
)

// UserHandler 是账号目录的 HTTP 适配层。
type UserHandler struct {
	users service.UserService
}

// NewUserHandler 构造账号 handler。
func NewUserHandler(users service.UserService) *UserHandler {
	return &UserHandler{users: users}
}

// List 处理 GET /api/users。路由上已挂了鉴权，返回 accountUser 列表。
func (h *UserHandler) List(c fuego.ContextNoBody) ([]dto.AccountUser, error) {
	accounts, err := h.users.ListAccounts(c.Request().Context())
	if err != nil {
		return nil, err
	}
	if accounts == nil {
		return []dto.AccountUser{}, nil
	}
	return accounts, nil
}
