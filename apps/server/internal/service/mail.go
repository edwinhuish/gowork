package service

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-message/mail"
	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"
	"github.com/google/uuid"

	"example.com/app/internal/config"
	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/authz"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// MailService 是邮件中心（TODO D5，契约 8e 节）：账号设置、IMAP 同步、SMTP 发件。
//
// 同步增量语义（Go 侧方案，与 Node 不做历史兼容）：
//   - 每账号每文件夹一行游标（mail_sync_state）：UIDVALIDITY + HighestUID；
//   - 同步先 STATUS：UIDVALIDITY 与游标一致 → 只拉 UID > HighestUID；
//     变化 → 清空该文件夹重拉全量（UID 在 UIDVALIDITY 变化后不再可比）；
//   - 落库按唯一键 (mailbox_id, folder, uid) 幂等 upsert；
//   - 首次同步回看 7 天（SINCE 内部日期），单文件夹单次最多拉 syncMaxFetch 封。
//
// IMAP/SMTP 未配置（账号与全局都缺）→ 503「邮件服务未配置」，不静默成功。
type MailService interface {
	ListAccounts(ctx context.Context, actor *ctxs.Principal) (*dto.MailAccountListResp, error)
	SaveAccount(ctx context.Context, actor *ctxs.Principal, req *dto.MailSaveAccountReq) (*dto.MailAccountItem, error)
	TriggerSync(ctx context.Context, actor *ctxs.Principal, accountID string) (*dto.MailTriggerResp, error)
	CheckConnection(ctx context.Context, actor *ctxs.Principal, accountID string) (*dto.MailTriggerResp, error)
	TestConnection(ctx context.Context, actor *ctxs.Principal, req *dto.MailTestConnectionReq) (*dto.MailTriggerResp, error)
	ListFolders(ctx context.Context, actor *ctxs.Principal, mailboxID string) (*dto.MailFoldersResp, error)
	ListMessages(ctx context.Context, actor *ctxs.Principal, q *dto.MailListQuery) (*dto.MailMessageListResp, error)
	GetMessage(ctx context.Context, actor *ctxs.Principal, id string) (*dto.MailMessageDetail, error)
	SetRead(ctx context.Context, actor *ctxs.Principal, id string, read bool) error
	Send(ctx context.Context, actor *ctxs.Principal, req *dto.MailSendReq) (*dto.MailMessageDetail, error)

	// SyncAccount 同步一个账号（手动触发与调度任务共用）。
	SyncAccount(ctx context.Context, acc *model.MailAccount) error
	// SyncAll 同步全部团队的全部启用账号（调度任务入口）。
	SyncAll(ctx context.Context)
}

// 同步参数。上限口径对齐 Node：邮件中心的目标是「找得到信」而不是全量镜像
// 邮箱——占库过大反而拖慢列表与同步。
const (
	mailLookbackDays = 7   // 首次同步回看天数
	mailSyncMaxFetch = 150 // 单文件夹单次同步最多拉取数
	mailBodyMaxBytes = 20000
	mailSnippetMax   = 240
)

// 外部 IO 超时：IMAP/SMTP 是外部服务，不设上限的调用会把调度器卡死。
const mailIOTimeout = 30 * time.Second

type mailService struct {
	repo repository.MailRepository
	cfg  config.Mail
	log  *slog.Logger
}

// NewMailService 构造邮件中心服务。
func NewMailService(repo repository.MailRepository, cfg config.Mail, log *slog.Logger) MailService {
	return &mailService{repo: repo, cfg: cfg, log: log}
}

// mailConn 是按「账号字段优先，全局配置回退」解析出的有效连接参数。
type mailConn struct {
	host               string
	port               int
	username, password string
	skipVerify         bool // 账号开了 InsecureTLS（自签证书场景）
}

func (s *mailService) imapConn(acc *model.MailAccount) mailConn {
	c := mailConn{host: acc.IMAPHost, port: acc.IMAPPort, username: acc.IMAPUsername, password: acc.IMAPPassword, skipVerify: acc.InsecureTLS}
	if c.port == 0 {
		c.port = s.cfg.IMAP.Port
	}
	if c.host == "" {
		c.host = s.cfg.IMAP.Host
		c.username = s.cfg.IMAP.Username
		c.password = s.cfg.IMAP.Password
	}
	return c
}

func (s *mailService) smtpConn(acc *model.MailAccount) mailConn {
	c := mailConn{host: acc.SMTPHost, port: acc.SMTPPort, username: acc.SMTPUsername, password: acc.SMTPPassword, skipVerify: acc.InsecureTLS}
	if c.port == 0 {
		c.port = s.cfg.SMTP.Port
	}
	if c.host == "" {
		c.host = s.cfg.SMTP.Host
		c.username = s.cfg.SMTP.Username
		c.password = s.cfg.SMTP.Password
	}
	return c
}

// errMailUnavailable 是「该账号的 IMAP/SMTP 未配置」的统一错误。
func errMailUnavailable(kind string) *errs.Error {
	return errs.New(503, kind+" 邮件服务未配置：请在账号设置里填写连接参数，或配置全局 mail 段").
		WithCode("MAIL_NOT_CONFIGURED")
}

func (s *mailService) ListAccounts(ctx context.Context, actor *ctxs.Principal) (*dto.MailAccountListResp, error) {
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return nil, err
	}
	teamID := actor.TeamID()
	if teamID == "" {
		return &dto.MailAccountListResp{Items: []dto.MailAccountItem{}}, nil
	}
	list, err := s.repo.ListAccounts(ctx, teamID)
	if err != nil {
		return nil, err
	}
	items := make([]dto.MailAccountItem, 0, len(list))
	for i := range list {
		acc := &list[i]
		items = append(items, dto.MailAccountItem{
			ID: acc.ID, Name: acc.Name, Email: acc.Email, Enabled: acc.Enabled, InsecureTLS: acc.InsecureTLS,
			HasIMAP: s.imapConn(acc).host != "", HasSMTP: s.smtpConn(acc).host != "",
			LastSyncAt: acc.LastSyncAt, LastSyncErr: acc.LastSyncErr, CreatedAt: acc.CreatedAt,
		})
	}
	return &dto.MailAccountListResp{Items: items}, nil
}

// SaveAccount 新建或整行覆盖账号设置。imapPassword/smtpPassword 空表示保留旧值
// （编辑表单不回传密码）；imapHost/smtpHost 空表示走全局配置。
func (s *mailService) SaveAccount(ctx context.Context, actor *ctxs.Principal, req *dto.MailSaveAccountReq) (*dto.MailAccountItem, error) {
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return nil, err
	}
	teamID := actor.TeamID()
	if teamID == "" {
		return nil, errs.ErrForbidden.WithMsg("当前身份未挂团队，无法配置邮件账号")
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	acc := &model.MailAccount{
		ID: req.ID, TeamID: teamID, OwnerID: actor.UserID,
		Name: req.Name, Email: req.Email, Enabled: enabled,
		IMAPHost: req.IMAPHost, IMAPPort: req.IMAPPort, IMAPUsername: req.IMAPUsername,
		SMTPHost: req.SMTPHost, SMTPPort: req.SMTPPort, SMTPUsername: req.SMTPUsername,
		IMAPPassword: req.IMAPPassword, SMTPPassword: req.SMTPPassword,
		InsecureTLS: req.InsecureTLS,
	}
	if req.ID != "" {
		old, err := s.repo.GetAccount(ctx, req.ID)
		if err != nil {
			return nil, err
		}
		if old.TeamID != teamID {
			return nil, errs.ErrNotFound.WithMsg("邮件账号不存在")
		}
		// 编辑不回传密码：空串保留旧值。
		if acc.IMAPPassword == "" {
			acc.IMAPPassword = old.IMAPPassword
		}
		if acc.SMTPPassword == "" {
			acc.SMTPPassword = old.SMTPPassword
		}
		acc.CreatedAt = old.CreatedAt
	}
	if err := s.repo.SaveAccount(ctx, acc); err != nil {
		return nil, err
	}
	return &dto.MailAccountItem{
		ID: acc.ID, Name: acc.Name, Email: acc.Email, Enabled: acc.Enabled, InsecureTLS: acc.InsecureTLS,
		HasIMAP: s.imapConn(acc).host != "", HasSMTP: s.smtpConn(acc).host != "",
		LastSyncAt: acc.LastSyncAt, LastSyncErr: acc.LastSyncErr, CreatedAt: acc.CreatedAt,
	}, nil
}

// TriggerSync 手动触发一次单账号同步。
func (s *mailService) TriggerSync(ctx context.Context, actor *ctxs.Principal, accountID string) (*dto.MailTriggerResp, error) {
	acc, err := s.accountForWrite(ctx, actor, accountID)
	if err != nil {
		return nil, err
	}
	if !acc.Enabled {
		return nil, errs.BadRequest("账号已停用，无法同步")
	}
	if err := s.SyncAccount(ctx, acc); err != nil {
		return nil, err
	}
	return &dto.MailTriggerResp{OK: true, Message: "同步完成"}, nil
}

// CheckConnection 检查已保存账号的 IMAP 连通性（STATUS INBOX）。
func (s *mailService) CheckConnection(ctx context.Context, actor *ctxs.Principal, accountID string) (*dto.MailTriggerResp, error) {
	acc, err := s.accountForWrite(ctx, actor, accountID)
	if err != nil {
		return nil, err
	}
	return s.probeIMAP(ctx, s.imapConn(acc))
}

// TestConnection 检查表单里（未保存）的连接参数；显式参数为空回退全局配置。
func (s *mailService) TestConnection(ctx context.Context, actor *ctxs.Principal, req *dto.MailTestConnectionReq) (*dto.MailTriggerResp, error) {
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return nil, err
	}
	c := s.imapConn(&model.MailAccount{
		IMAPHost: req.IMAPHost, IMAPPort: req.IMAPPort,
		IMAPUsername: req.IMAPUsername, IMAPPassword: req.IMAPPassword,
	})
	if req.IMAPPassword != "" {
		c.password = req.IMAPPassword
	}
	return s.probeIMAP(ctx, c)
}

func (s *mailService) accountForWrite(ctx context.Context, actor *ctxs.Principal, id string) (*model.MailAccount, error) {
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return nil, err
	}
	acc, err := s.repo.GetAccount(ctx, id)
	if err != nil {
		return nil, err
	}
	if acc.TeamID != actor.TeamID() {
		// 别的团队的账号按「不存在」回，不泄露资源存在性。
		return nil, errs.ErrNotFound.WithMsg("邮件账号不存在")
	}
	return acc, nil
}

// probeIMAP 建一次 IMAPS 连接并 STATUS INBOX，把 UIDVALIDITY 回给前端。
func (s *mailService) probeIMAP(ctx context.Context, c mailConn) (*dto.MailTriggerResp, error) {
	client, err := dialIMAP(ctx, c)
	if err != nil {
		return nil, mailConnectErr("IMAP", err)
	}
	defer client.Close()
	statusCmd := client.Status("INBOX", &imap.StatusOptions{UIDValidity: true})
	status, err := statusCmd.Wait()
	if err != nil {
		return nil, mailConnectErr("IMAP STATUS", err)
	}
	return &dto.MailTriggerResp{OK: true, Message: fmt.Sprintf("连接成功（INBOX UIDVALIDITY=%d）", status.UIDValidity)}, nil
}

// mailConnectErr 把连接/协议错误折成 502 业务错误。
func mailConnectErr(stage string, err error) *errs.Error {
	return errs.Wrap(err, 502, stage+" 失败："+connErrText(err)).WithCode("MAIL_CONNECT_FAILED")
}

// connErrText 抽出底层错误的简短文本，给 502 的文案用；不带类型前缀。
func connErrText(err error) string { return err.Error() }

// dialIMAP 建立 IMAPS（隐式 TLS）连接并登录；凭据缺失按未配置回。
func dialIMAP(ctx context.Context, c mailConn) (*imapclient.Client, error) {
	if c.host == "" {
		return nil, errMailUnavailable("IMAP")
	}
	if c.username == "" || c.password == "" {
		return nil, errs.New(503, "IMAP 未配置用户名或密码").WithCode("MAIL_NOT_CONFIGURED")
	}
	dialer := &net.Dialer{Timeout: mailIOTimeout}
	tlsCfg := &tls.Config{}
	if c.skipVerify {
		tlsCfg.InsecureSkipVerify = true
	}
	client, err := imapclient.DialTLS(smtpAddr(c.host, c.port),
		&imapclient.Options{TLSConfig: tlsCfg, Dialer: dialer})
	if err != nil {
		return nil, fmt.Errorf("连接 %s:%d: %w", c.host, c.port, err)
	}
	if err := client.Login(c.username, c.password).Wait(); err != nil {
		client.Close()
		return nil, fmt.Errorf("登录 %s: %w", c.username, err)
	}
	return client, nil
}

// ListFolders 返回某账号已同步到的文件夹计数。
func (s *mailService) ListFolders(ctx context.Context, actor *ctxs.Principal, mailboxID string) (*dto.MailFoldersResp, error) {
	acc, err := s.accountForWrite(ctx, actor, mailboxID)
	if err != nil {
		return nil, err
	}
	stats, err := s.repo.FolderStats(ctx, acc.ID)
	if err != nil {
		return nil, err
	}
	items := make([]dto.MailFolderItem, 0, len(stats))
	for _, st := range stats {
		items = append(items, dto.MailFolderItem{Folder: st.Folder, Kind: st.Kind, Total: st.Total, Unread: st.Unread})
	}
	return &dto.MailFoldersResp{Items: items}, nil
}

// ListMessages 邮件列表：按团队过滤（邮件是团队资产），limit/offset 分页。
func (s *mailService) ListMessages(ctx context.Context, actor *ctxs.Principal, q *dto.MailListQuery) (*dto.MailMessageListResp, error) {
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return nil, err
	}
	teamID := actor.TeamID()
	if teamID == "" {
		return &dto.MailMessageListResp{Items: []dto.MailMessageItem{}}, nil
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 50
	}
	rows, total, err := s.repo.ListMessages(ctx, repository.MailMessageQuery{
		TeamID: teamID, MailboxID: q.MailboxID, EntityID: q.EntityID,
		Direction: q.Direction, Kind: q.Kind, Folder: q.Folder, Keyword: q.Keyword,
		Offset: q.Offset, Limit: limit,
	})
	if err != nil {
		return nil, err
	}
	items := make([]dto.MailMessageItem, 0, len(rows))
	for i := range rows {
		items = append(items, toMailItem(&rows[i]))
	}
	return &dto.MailMessageListResp{Items: items, Total: total, Limit: limit, Offset: q.Offset}, nil
}

// GetMessage 邮件详情；跨团队按「不存在」回。
func (s *mailService) GetMessage(ctx context.Context, actor *ctxs.Principal, id string) (*dto.MailMessageDetail, error) {
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return nil, err
	}
	msg, err := s.repo.GetMessage(ctx, id)
	if err != nil {
		return nil, err
	}
	if msg.TeamID != actor.TeamID() {
		return nil, errs.ErrNotFound.WithMsg("邮件不存在")
	}
	return &dto.MailMessageDetail{MailMessageItem: toMailItem(msg), Body: msg.Body}, nil
}

// SetRead 标记/取消已读。
func (s *mailService) SetRead(ctx context.Context, actor *ctxs.Principal, id string, read bool) error {
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return err
	}
	msg, err := s.repo.GetMessage(ctx, id)
	if err != nil {
		return err
	}
	if msg.TeamID != actor.TeamID() {
		return errs.ErrNotFound.WithMsg("邮件不存在")
	}
	return s.repo.SetRead(ctx, id, read)
}

// Send 用账号 SMTP 发一封纯文本邮件；成功后把已发送邮件落库（direction=out）。
// append 到 IMAP Sent 失败只记日志——本地库已是事实源，服务器侧副本可有可无。
func (s *mailService) Send(ctx context.Context, actor *ctxs.Principal, req *dto.MailSendReq) (*dto.MailMessageDetail, error) {
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return nil, err
	}
	acc, err := s.repo.GetAccount(ctx, req.MailboxID)
	if err != nil {
		return nil, err
	}
	if acc.TeamID != actor.TeamID() {
		return nil, errs.ErrNotFound.WithMsg("邮件账号不存在")
	}
	c := s.smtpConn(acc)
	if c.host == "" {
		return nil, errMailUnavailable("SMTP")
	}
	from := acc.Email
	if from == "" {
		from = c.username
	}
	raw, merr := buildMIME(from, req.To, req.Subject, req.Body)
	if merr != nil {
		return nil, errs.Wrap(merr, 400, "构造邮件失败")
	}

	if err := smtpSend(c, from, req.To, raw); err != nil {
		return nil, errs.Wrap(err, 502, "SMTP 发送失败："+err.Error()).WithCode("MAIL_SEND_FAILED")
	}

	now := time.Now()
	msg := &model.MailMessage{
		ID:        "mail_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:24],
		MailboxID: acc.ID, Folder: "Sent",
		Kind: model.MailKindSent, Direction: model.MailDirectionOut,
		Subject: req.Subject, FromAddr: from, ToAddr: req.To,
		Snippet: mailSnippetOf(req.Body), Body: mailTruncateBody(req.Body),
		Read: true, SentAt: &now,
		OwnerID: actor.UserID, TeamID: actor.TeamID(), EntityID: req.EntityID,
	}
	if _, err := s.repo.UpsertMessages(ctx, []*model.MailMessage{msg}); err != nil {
		return nil, err
	}
	// 线索发信（TODO F4）的扩展点：可按 req.EntityID 找线索并写跟进留痕，
	// 本批次只保留入参形状，不做业务。

	s.appendSent(acc, raw)
	return &dto.MailMessageDetail{MailMessageItem: toMailItem(msg), Body: msg.Body}, nil
}

// smtpAddr 把 host:port 拼成可拨号的地址（IPv6 主机名加方括号）。IMAP 与 SMTP 共用。
func smtpAddr(host string, port int) string {
	if strings.Contains(host, ":") {
		return "[" + host + "]:" + strconv.Itoa(port)
	}
	return host + ":" + strconv.Itoa(port)
}

// smtpSend 建立隐式 TLS（465）或 STARTTLS（587，服务器支持时升级）连接发送。
func smtpSend(c mailConn, from, to string, raw []byte) error {
	addr := smtpAddr(c.host, c.port)
	tlsCfg := &tls.Config{}
	if c.skipVerify {
		tlsCfg.InsecureSkipVerify = true
	}
	var client *smtp.Client
	var err error
	if c.port == 465 {
		var conn net.Conn
		conn, err = tls.DialWithDialer(&net.Dialer{Timeout: mailIOTimeout}, "tcp", addr, tlsCfg)
		if err == nil {
			client = smtp.NewClient(conn)
		}
	} else {
		var conn net.Conn
		conn, err = (&net.Dialer{Timeout: mailIOTimeout}).Dial("tcp", addr)
		if err == nil {
			// STARTTLS（587 等）：握手后按能力协商升级 TLS；服务器不支持就明文发
			//（与许多客户端一致，端口 587 的部署通常要求支持）。
			client = smtp.NewClient(conn)
			if ok, _ := client.Extension("STARTTLS"); ok {
				tlsCfg.ServerName = c.host
				client, err = smtp.NewClientStartTLS(conn, tlsCfg)
				if err != nil {
					return fmt.Errorf("STARTTLS: %w", err)
				}
			}
		}
	}
	if err != nil {
		return fmt.Errorf("连接 %s: %w", addr, err)
	}
	defer client.Close()
	if c.username != "" && c.password != "" {
		if err := client.Auth(sasl.NewPlainClient("", c.username, c.password)); err != nil {
			return fmt.Errorf("认证失败: %w", err)
		}
	}
	if err := client.Mail(from, nil); err != nil {
		return fmt.Errorf("MAIL FROM: %w", err)
	}
	if err := client.Rcpt(to, nil); err != nil {
		return fmt.Errorf("RCPT TO: %w", err)
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("DATA: %w", err)
	}
	if _, err := w.Write(raw); err != nil {
		w.Close()
		return fmt.Errorf("写入正文: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("发送: %w", err)
	}
	_ = client.Quit()
	return nil
}

// appendSent 把已发送邮件 append 到 IMAP 的 Sent 文件夹（best effort）。
func (s *mailService) appendSent(acc *model.MailAccount, raw []byte) {
	c := s.imapConn(acc)
	if c.host == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), mailIOTimeout)
	defer cancel()
	client, err := dialIMAP(ctx, c)
	if err != nil {
		s.log.Warn("append 已发送邮件：IMAP 连接失败", "account", acc.ID, "err", err)
		return
	}
	defer client.Close()
	cmd := client.Append("Sent", int64(len(raw)),
		&imap.AppendOptions{Flags: []imap.Flag{imap.FlagSeen}, Time: time.Now()})
	if _, err := cmd.Write(raw); err != nil {
		s.log.Warn("append 已发送邮件失败", "account", acc.ID, "err", err)
		return
	}
	if err := cmd.Close(); err != nil {
		s.log.Warn("append 已发送邮件失败", "account", acc.ID, "err", err)
	}
}

// ---- 同步 ----

// SyncAll 同步全部启用且配置齐备的账号；单账号失败记日志，不阻断其它账号。
func (s *mailService) SyncAll(ctx context.Context) {
	if err := s.repo.EachAccount(ctx, func(acc *model.MailAccount) {
		if !acc.Enabled || s.imapConn(acc).host == "" {
			return
		}
		if err := s.SyncAccount(ctx, acc); err != nil {
			s.log.Warn("定时同步账号失败", "account", acc.ID, "err", err)
		}
	}); err != nil {
		s.log.Warn("定时同步读取账号失败", "err", err)
	}
}

// SyncAccount 同步一个账号：逐文件夹拉增量（或 UIDVALIDITY 变化后的全量）。
// 单文件夹失败只记日志并写 lastSyncErr，不阻断其它文件夹。
func (s *mailService) SyncAccount(ctx context.Context, acc *model.MailAccount) error {
	c := s.imapConn(acc)
	client, err := dialIMAP(ctx, c)
	if err != nil {
		s.recordSyncErr(ctx, acc, err)
		return mailConnectErr("IMAP", err)
	}
	defer client.Close()

	// 枚举文件夹：special-use 属性驱动归一化，不在名单里的（other）不同步，
	// 与 Node 的 SYNC_FOLDER_KINDS 一致。
	listCmd := client.List("", "*", &imap.ListOptions{ReturnSubscribed: true})
	folders, err := listCmd.Collect()
	if err != nil {
		s.recordSyncErr(ctx, acc, err)
		return mailConnectErr("IMAP LIST", err)
	}
	syncedAt := time.Now()
	var firstErr error
	for _, f := range folders {
		kind := normalizeFolder(f)
		switch kind {
		case model.MailKindInbox, model.MailKindSent, model.MailKindTrash, model.MailKindJunk:
		default:
			continue
		}
		if err := s.syncFolder(ctx, client, acc, f.Mailbox, kind, syncedAt); err != nil {
			s.log.Warn("同步文件夹失败", "account", acc.ID, "folder", f.Mailbox, "err", err)
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	if firstErr != nil {
		s.recordSyncErr(ctx, acc, firstErr)
		return firstErr
	}
	s.recordSyncOK(ctx, acc)
	return nil
}

// syncFolder 同步一个文件夹：STATUS → 游标比对 → UID SEARCH → FETCH → upsert → 游标推进。
func (s *mailService) syncFolder(ctx context.Context, client *imapclient.Client, acc *model.MailAccount, folder, kind string, syncedAt time.Time) error {
	status, err := client.Status(folder, &imap.StatusOptions{UIDValidity: true}).Wait()
	if err != nil {
		return fmt.Errorf("STATUS %s: %w", folder, err)
	}

	st, ok, err := s.repo.GetSyncState(ctx, acc.ID, folder)
	if err != nil {
		return err
	}
	if ok && st.UIDValidity != status.UIDValidity {
		// UIDVALIDITY 变了：旧 UID 不再可比，清空重拉。
		if err := s.repo.ResetFolder(ctx, acc.ID, folder); err != nil {
			return err
		}
		st, ok = &model.MailSyncState{MailboxID: acc.ID, Folder: folder}, false
	}
	var sinceUID uint32
	if ok {
		sinceUID = st.HighestUID
	}

	if _, err := client.Select(folder, &imap.SelectOptions{ReadOnly: true}).Wait(); err != nil {
		return fmt.Errorf("SELECT %s: %w", folder, err)
	}

	// 决定拉取范围：有游标拉 UID > highest；没有游标按内部日期回看 7 天。
	criteria := &imap.SearchCriteria{}
	if sinceUID > 0 {
		set := imap.UIDSetNum(imap.UID(sinceUID + 1))
		set.AddNum(imap.UID(0)) // 星号 = 最大 UID，覆盖「游标之后全部」
		criteria.UID = []imap.UIDSet{set}
	} else {
		criteria.Since = time.Now().AddDate(0, 0, -mailLookbackDays)
	}
	searchRes, err := client.UIDSearch(criteria, nil).Wait()
	if err != nil {
		return fmt.Errorf("UID SEARCH %s: %w", folder, err)
	}
	list := uidsToList(searchRes)
	// UID 单调：截「最新的」N 封。
	if len(list) > mailSyncMaxFetch {
		list = list[len(list)-mailSyncMaxFetch:]
	}
	if len(list) == 0 {
		return s.finishFolder(ctx, acc, folder, status.UIDValidity, sinceUID, syncedAt)
	}

	set := imap.UIDSetNum(imap.UID(list[0]))
	for _, u := range list[1:] {
		set.AddNum(imap.UID(u))
	}
	fetchCmd := client.Fetch(set, &imap.FetchOptions{
		UID:          true,
		Envelope:     true,
		Flags:        true,
		InternalDate: true,
		RFC822Size:   true,
		BodySection: []*imap.FetchItemBodySection{{
			Specifier: imap.PartSpecifierText,
			Peek:      true,
			Partial:   &imap.SectionPartial{Size: mailBodyMaxBytes},
		}},
	})
	var msgs []*model.MailMessage
	for {
		data := fetchCmd.Next()
		if data == nil {
			break
		}
		buf, ferr := data.Collect()
		if ferr != nil {
			return fmt.Errorf("FETCH %s: %w", folder, ferr)
		}
		msgs = append(msgs, bufToModelMessage(buf, acc, folder, kind, acc.OwnerID))
	}
	if err := fetchCmd.Close(); err != nil {
		return fmt.Errorf("FETCH %s: %w", folder, err)
	}

	if _, err := s.repo.UpsertMessages(ctx, msgs); err != nil {
		return err
	}
	// 游标推进到本批最大 UID——不是 STATUS 的最大值：没拉到的旧邮件下次还要能拉。
	maxUID := sinceUID
	for _, u := range list {
		if u > maxUID {
			maxUID = u
		}
	}
	return s.finishFolder(ctx, acc, folder, status.UIDValidity, maxUID, syncedAt)
}

func (s *mailService) finishFolder(ctx context.Context, acc *model.MailAccount, folder string, uidValidity, highestUID uint32, at time.Time) error {
	return s.repo.SaveSyncState(ctx, &model.MailSyncState{
		MailboxID: acc.ID, Folder: folder, UIDValidity: uidValidity, HighestUID: highestUID, LastSyncAt: at,
	})
}

func (s *mailService) recordSyncOK(ctx context.Context, acc *model.MailAccount) {
	now := time.Now()
	acc.LastSyncAt = &now
	acc.LastSyncErr = ""
	acc.UpdatedAt = now
	_ = s.repo.SaveAccount(ctx, acc)
}

func (s *mailService) recordSyncErr(ctx context.Context, acc *model.MailAccount, syncErr error) {
	now := time.Now()
	acc.LastSyncAt = &now
	acc.LastSyncErr = syncErr.Error()
	acc.UpdatedAt = now
	_ = s.repo.SaveAccount(ctx, acc)
}

// uidsToList 把 UID SEARCH 结果折成升序 UID 列表（动态集合按空处理）。
func uidsToList(res *imap.SearchData) []uint32 {
	if res == nil {
		return nil
	}
	uids := res.AllUIDs()
	out := make([]uint32, 0, len(uids))
	for _, u := range uids {
		out = append(out, uint32(u))
	}
	return out
}

// bufToModelMessage 把 FETCH 结果折成落库行。解析失败的正文按空处理，不让
// 一封怪信阻断整轮同步。
func bufToModelMessage(buf *imapclient.FetchMessageBuffer, acc *model.MailAccount, folder, kind, ownerID string) *model.MailMessage {
	env := buf.Envelope
	msg := &model.MailMessage{
		ID:        "mail_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:24],
		MailboxID: acc.ID,
		Folder:    folder,
		UID:       uint32(buf.UID),
		Kind:      kind,
		Direction: mailDirectionOf(kind, env, acc.Email),
		Size:      buf.RFC822Size,
		OwnerID:   ownerID,
		TeamID:    acc.TeamID,
	}
	if env != nil {
		msg.Subject = env.Subject
		msg.MessageID = env.MessageID
		if len(env.From) > 0 {
			msg.FromAddr = env.From[0].Addr()
		}
		addrs := make([]string, 0, len(env.To))
		for i := range env.To {
			if a := env.To[i].Addr(); a != "" {
				addrs = append(addrs, a)
			}
		}
		msg.ToAddr = strings.Join(addrs, ",")
		if !env.Date.IsZero() {
			t := env.Date
			msg.SentAt = &t
		}
	}
	if !buf.InternalDate.IsZero() && msg.SentAt == nil {
		t := buf.InternalDate
		msg.SentAt = &t
	}
	for _, fl := range buf.Flags {
		if fl == imap.FlagSeen {
			msg.Read = true
		}
	}
	// 附件探测：简单按 body structure 里带附件的部分（Node 用 attachment 部分
	// 是否存在）。这里复用 bodystructure 的 extended 信息；服务器不支持时退化为 false。
	msg.HasAttach = bodyHasAttachment(buf.BodyStructure)
	for _, sec := range buf.BodySection {
		text := decodeMailText(sec.Bytes)
		msg.Body = mailTruncateBody(text)
		msg.Snippet = mailSnippetOf(text)
		break // 只请求了一个 section
	}
	return msg
}

// mailDirectionOf 推断方向：sent/trash→out 之外，收件文件夹恒为 in；
// 服务器没给 envelope 地址信息时按文件夹类别定。
func mailDirectionOf(kind string, env *imap.Envelope, accountEmail string) string {
	switch kind {
	case model.MailKindSent:
		return model.MailDirectionOut
	case model.MailKindInbox, model.MailKindJunk, model.MailKindTrash:
		// trash 里可能是自己发的，按发件人是否本账号定。
		if env != nil && len(env.From) > 0 && strings.EqualFold(env.From[0].Addr(), accountEmail) {
			return model.MailDirectionOut
		}
		return model.MailDirectionIn
	default:
		return model.MailDirectionIn
	}
}

// bodyHasAttachment 粗判有无附件：遍历 body structure 树，存在
// disposition=attachment 或带文件名的部分即视为有。扩展数据不可用时回 false
// （宁缺勿错）。
func bodyHasAttachment(bs imap.BodyStructure) bool {
	if bs == nil {
		return false
	}
	has := false
	bs.Walk(func(_ []int, part imap.BodyStructure) bool {
		if has {
			return false
		}
		disp := part.Disposition()
		if disp != nil && strings.EqualFold(disp.Value, "attachment") {
			has = true
			return false
		}
		if sp, ok := part.(*imap.BodyStructureSinglePart); ok && sp.Filename() != "" {
			has = true
			return false
		}
		return true
	})
	return has
}

// decodeMailText 把 TEXT section 的字节按 UTF-8 处理：TEXT 抽取时服务器已按
// MIME 结构给出正文主体；非 UTF-8 字节原样保留（展示层负责再处理）。
func decodeMailText(raw []byte) string { return string(raw) }

// mailSnippetOf 取正文前 N 字符做摘要。
func mailSnippetOf(body string) string {
	body = strings.TrimSpace(body)
	r := []rune(body)
	if len(r) <= mailSnippetMax {
		return body
	}
	return string(r[:mailSnippetMax])
}

// mailTruncateBody 截断正文到上限字节（对齐 Node body 20k）。
func mailTruncateBody(body string) string {
	if len(body) <= mailBodyMaxBytes {
		return body
	}
	// 按 rune 边界截，避免切出半个 UTF-8 序列。
	cut := body[:mailBodyMaxBytes]
	for i := 0; i < 4 && len(cut) > 0; i++ {
		if utf8.ValidString(cut) {
			break
		}
		cut = cut[:len(cut)-1]
	}
	return cut
}

// normalizeFolder 把 IMAP 文件夹归一化成 inbox/sent/trash/junk/other。
// special-use 属性优先（RFC 6154）；INBOX 恒为 inbox；其余按常见拼写匹配。
func normalizeFolder(f *imap.ListData) string {
	for _, attr := range f.Attrs {
		switch attr {
		case imap.MailboxAttrSent:
			return model.MailKindSent
		case imap.MailboxAttrTrash:
			return model.MailKindTrash
		case imap.MailboxAttrJunk:
			return model.MailKindJunk
		case imap.MailboxAttrAll, imap.MailboxAttrArchive, imap.MailboxAttrDrafts, imap.MailboxAttrFlagged:
			return model.MailKindOther
		}
	}
	name := strings.ToLower(f.Mailbox)
	switch {
	case name == "inbox":
		return model.MailKindInbox
	case strings.Contains(name, "sent"):
		return model.MailKindSent
	case strings.Contains(name, "trash") || strings.Contains(name, "deleted"):
		return model.MailKindTrash
	case strings.Contains(name, "junk") || strings.Contains(name, "spam"):
		return model.MailKindJunk
	default:
		return model.MailKindOther
	}
}

// buildMIME 生成一封纯文本邮件的原始字节（UTF-8，quoted-printable 由
// go-message 自动处理）。
func buildMIME(from, to, subject, body string) ([]byte, error) {
	var buf bytes.Buffer
	var h mail.Header
	h.SetDate(time.Now())
	h.SetAddressList("From", []*mail.Address{{Address: from}})
	h.SetAddressList("To", []*mail.Address{{Address: to}})
	h.SetSubject(subject)
	w, err := mail.CreateSingleInlineWriter(&buf, h)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write([]byte(body)); err != nil {
		w.Close()
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// toMailItem 把落库行折成列表/详情共用的对外形状（不含正文）。
func toMailItem(m *model.MailMessage) dto.MailMessageItem {
	return dto.MailMessageItem{
		ID: m.ID, MailboxID: m.MailboxID, Folder: m.Folder, UID: m.UID,
		Kind: m.Kind, Direction: m.Direction,
		Subject: m.Subject, From: m.FromAddr, To: m.ToAddr,
		Snippet: m.Snippet, Read: m.Read, HasAttach: m.HasAttach,
		Size: m.Size, EntityID: m.EntityID, SentAt: m.SentAt,
	}
}

// NewMailSyncTask 是邮件同步的调度任务工厂（bootstrap 注册）。
func NewMailSyncTask(svc MailService, interval time.Duration) (string, time.Duration, func(context.Context)) {
	return "mail-sync", interval, svc.SyncAll
}
