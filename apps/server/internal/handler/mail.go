package handler

import (
	"strconv"
	"strings"

	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/authz"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// MailHandler 处理邮件中心端点（TODO D5，契约 8e 节）。
//
// 邮件是团队资产：所有端点要求业务身份，可见性按 actor.TeamID 过滤；
// 跨团队的账号/邮件一律按「不存在」回，不泄露存在性。
type MailHandler struct {
	mail service.MailService
}

// NewMailHandler 构造邮件中心 handler。
func NewMailHandler(mail service.MailService) *MailHandler { return &MailHandler{mail: mail} }

// ListAccounts 处理 GET /api/mail-center/accounts。
func (h *MailHandler) ListAccounts(c fuego.ContextNoBody) (dto.MailAccountListResp, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.MailAccountListResp{}, errs.ErrUnauthorized
	}
	resp, err := h.mail.ListAccounts(c.Request().Context(), actor)
	if err != nil {
		return dto.MailAccountListResp{}, err
	}
	return *resp, nil
}

// SaveAccount 处理 POST /api/mail-center/accounts（新建）与
// PATCH /api/mail-center/accounts/{id}（编辑）——同一个请求体，ID 走路径。
func (h *MailHandler) SaveAccount(c fuego.ContextWithBody[dto.MailSaveAccountReq]) (dto.MailAccountItem, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.MailAccountItem{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.MailAccountItem{}, errs.BadRequest("请求体格式不正确")
	}
	// PATCH 路径上的 id 是准绳：体里的 id 忽略，避免两处不一致。
	if id := c.PathParam("id"); id != "" {
		body.ID = id
	}
	resp, err := h.mail.SaveAccount(c.Request().Context(), actor, &body)
	if err != nil {
		return dto.MailAccountItem{}, err
	}
	return *resp, nil
}

// TriggerSync 处理 POST /api/mail-center/accounts/{id}/sync：手动触发同步。
func (h *MailHandler) TriggerSync(c fuego.ContextNoBody) (dto.MailTriggerResp, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.MailTriggerResp{}, errs.ErrUnauthorized
	}
	resp, err := h.mail.TriggerSync(c.Request().Context(), actor, c.PathParam("id"))
	if err != nil {
		return dto.MailTriggerResp{}, err
	}
	return *resp, nil
}

// CheckConnection 处理 POST /api/mail-center/accounts/{id}/check。
func (h *MailHandler) CheckConnection(c fuego.ContextNoBody) (dto.MailTriggerResp, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.MailTriggerResp{}, errs.ErrUnauthorized
	}
	resp, err := h.mail.CheckConnection(c.Request().Context(), actor, c.PathParam("id"))
	if err != nil {
		return dto.MailTriggerResp{}, err
	}
	return *resp, nil
}

// TestConnection 处理 POST /api/mail-center/test-connection。
func (h *MailHandler) TestConnection(c fuego.ContextWithBody[dto.MailTestConnectionReq]) (dto.MailTriggerResp, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.MailTriggerResp{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.MailTriggerResp{}, errs.BadRequest("请求体格式不正确")
	}
	resp, err := h.mail.TestConnection(c.Request().Context(), actor, &body)
	if err != nil {
		return dto.MailTriggerResp{}, err
	}
	return *resp, nil
}

// ListFolders 处理 GET /api/mail-center/folders。
func (h *MailHandler) ListFolders(c fuego.ContextNoBody) (dto.MailFoldersResp, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.MailFoldersResp{}, errs.ErrUnauthorized
	}
	q := c.Request().URL.Query()
	resp, err := h.mail.ListFolders(c.Request().Context(), actor, q.Get("mailboxId"))
	if err != nil {
		return dto.MailFoldersResp{}, err
	}
	return *resp, nil
}

// ListMessages 处理 GET /api/mail-center/messages。
func (h *MailHandler) ListMessages(c fuego.ContextNoBody) (dto.MailMessageListResp, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.MailMessageListResp{}, errs.ErrUnauthorized
	}
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return dto.MailMessageListResp{}, err
	}
	q := c.Request().URL.Query()
	req := &dto.MailListQuery{
		MailboxID: q.Get("mailboxId"),
		EntityID:  q.Get("entityId"),
		Direction: q.Get("direction"),
		Kind:      q.Get("kind"),
		Folder:    q.Get("folder"),
		Keyword:   q.Get("q"),
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 200 {
			return dto.MailMessageListResp{}, errs.BadRequest("limit 必须是 1-200 的整数")
		}
		req.Limit = n
	}
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return dto.MailMessageListResp{}, errs.BadRequest("offset 必须是非负整数")
		}
		req.Offset = n
	}
	resp, err := h.mail.ListMessages(c.Request().Context(), actor, req)
	if err != nil {
		return dto.MailMessageListResp{}, err
	}
	return *resp, nil
}

// GetMessage 处理 GET /api/mail-center/messages/{id}。
func (h *MailHandler) GetMessage(c fuego.ContextNoBody) (dto.MailMessageDetail, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.MailMessageDetail{}, errs.ErrUnauthorized
	}
	resp, err := h.mail.GetMessage(c.Request().Context(), actor, c.PathParam("id"))
	if err != nil {
		return dto.MailMessageDetail{}, err
	}
	return *resp, nil
}

// MarkRead 处理 POST /api/mail-center/messages/{id}/read 与 .../unread。
// 两条路由共用本方法，按路径末段区分。
func (h *MailHandler) MarkRead(c fuego.ContextNoBody) (dto.MailTriggerResp, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.MailTriggerResp{}, errs.ErrUnauthorized
	}
	read := strings.HasSuffix(c.Request().URL.Path, "/read")
	if err := h.mail.SetRead(c.Request().Context(), actor, c.PathParam("id"), read); err != nil {
		return dto.MailTriggerResp{}, err
	}
	return dto.MailTriggerResp{OK: true}, nil
}

// Send 处理 POST /api/mail-center/send。
func (h *MailHandler) Send(c fuego.ContextWithBody[dto.MailSendReq]) (dto.MailMessageDetail, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.MailMessageDetail{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.MailMessageDetail{}, errs.BadRequest("请求体格式不正确")
	}
	resp, err := h.mail.Send(c.Request().Context(), actor, &body)
	if err != nil {
		return dto.MailMessageDetail{}, err
	}
	return *resp, nil
}
