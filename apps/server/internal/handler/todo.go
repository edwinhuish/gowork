package handler

import (
	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// TodoHandler 处理待办相关端点。
type TodoHandler struct {
	todos service.TodoService
}

// NewTodoHandler 构造待办 handler。
func NewTodoHandler(todos service.TodoService) *TodoHandler {
	return &TodoHandler{todos: todos}
}

// List 处理 GET /api/todos：返回当前身份本人的待办。
func (h *TodoHandler) List(c fuego.ContextNoBody) (dto.TodoListResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.TodoListResponse{}, errs.ErrUnauthorized
	}
	todos, err := h.todos.List(c.Request().Context(), actor)
	if err != nil {
		return dto.TodoListResponse{}, err
	}
	return dto.TodoListResponse{Todos: todos}, nil
}
