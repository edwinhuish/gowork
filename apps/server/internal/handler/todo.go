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

// Create 处理 POST /api/todos。
func (h *TodoHandler) Create(c fuego.ContextWithBody[dto.TodoCreateRequest]) (dto.TodoCreateResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.TodoCreateResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.TodoCreateResponse{}, err
	}
	result, err := h.todos.Create(c.Request().Context(), actor, body)
	if err != nil {
		return dto.TodoCreateResponse{}, err
	}
	return *result, nil
}

// Update 处理 PATCH /api/todos/{id}。
func (h *TodoHandler) Update(c fuego.ContextWithBody[dto.TodoUpdateRequest]) (dto.TodoUpdateResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.TodoUpdateResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.TodoUpdateResponse{}, err
	}
	result, err := h.todos.Update(c.Request().Context(), actor, c.PathParam("id"), body)
	if err != nil {
		return dto.TodoUpdateResponse{}, err
	}
	return *result, nil
}

// Complete 处理 POST /api/todos/{id}/complete。
func (h *TodoHandler) Complete(c fuego.ContextWithBody[dto.TodoCompleteRequest]) (dto.TodoUpdateResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.TodoUpdateResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.TodoUpdateResponse{}, err
	}
	result, err := h.todos.Complete(c.Request().Context(), actor, c.PathParam("id"), body)
	if err != nil {
		return dto.TodoUpdateResponse{}, err
	}
	return *result, nil
}

// ArchiveDue 处理 POST /api/todos/archive-due。
func (h *TodoHandler) ArchiveDue(c fuego.ContextNoBody) (dto.TodoArchiveDueResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.TodoArchiveDueResponse{}, errs.ErrUnauthorized
	}
	result, err := h.todos.ArchiveDue(c.Request().Context(), actor)
	if err != nil {
		return dto.TodoArchiveDueResponse{}, err
	}
	return *result, nil
}

// Restore 处理 POST /api/todos/{id}/restore。
func (h *TodoHandler) Restore(c fuego.ContextNoBody) (dto.TodoUpdateResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.TodoUpdateResponse{}, errs.ErrUnauthorized
	}
	result, err := h.todos.Restore(c.Request().Context(), actor, c.PathParam("id"))
	if err != nil {
		return dto.TodoUpdateResponse{}, err
	}
	return *result, nil
}

// Reorder 处理 POST /api/todos/reorder。
func (h *TodoHandler) Reorder(c fuego.ContextWithBody[dto.TodoReorderRequest]) (dto.TodoReorderResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.TodoReorderResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.TodoReorderResponse{}, err
	}
	result, err := h.todos.Reorder(c.Request().Context(), actor, body)
	if err != nil {
		return dto.TodoReorderResponse{}, err
	}
	return *result, nil
}

// Delete 处理 DELETE /api/todos/{id}。
func (h *TodoHandler) Delete(c fuego.ContextNoBody) (dto.TodoDeleteResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.TodoDeleteResponse{}, errs.ErrUnauthorized
	}
	result, err := h.todos.Delete(c.Request().Context(), actor, c.PathParam("id"))
	if err != nil {
		return dto.TodoDeleteResponse{}, err
	}
	return *result, nil
}
