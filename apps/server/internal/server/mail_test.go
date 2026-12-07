package server_test

// 邮件中心（TODO D5，契约 8e 节）的端到端测试。
//
// 不 mock service：起真实的 loopback IMAP/SMTP 服务端（IMAP 用 go-imap/v2
// 自带的 imapserver 手写最小 Session；SMTP 用 go-smtp 的 Backend），IMAP 走
// 隐式 TLS，客户端走与生产完全相同的 imapclient / smtp 路径。

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"

	"example.com/app/internal/bootstrap"
	"example.com/app/internal/model"
)

// ---- TLS 证书 ----

// testCert 生成一张一次性自签证书（ECDSA P-256，生成很快）。
func testCert(t *testing.T) tls.Certificate {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("生成私钥: %v", err)
	}
	tmpl := x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "127.0.0.1"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("签发证书: %v", err)
	}
	// tls.X509KeyPair 需要 PEM 编码的密钥；证书可以直接给 DER。
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatalf("序列化私钥: %v", err)
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	pair, err := tls.X509KeyPair([]byte(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})), keyPEM)
	if err != nil {
		t.Fatalf("组装证书对: %v", err)
	}
	return pair
}

// ---- 内存 IMAP 服务器 ----

// memMailbox 是一个内存文件夹：消息按追加序保存，UID 单调递增。
type memMailbox struct {
	name        string
	attrs       []imap.MailboxAttr
	uidValidity uint32
	nextUID     uint32
	messages    []*memMessage // 与 UID 一一对应
}

type memMessage struct {
	uid   uint32
	raw   []byte
	flags []imap.Flag
	date  time.Time
}

// memIMAP 是最小可用的 IMAP 后端：登录固定账号，文件夹按名字索引。
type memIMAP struct {
	mu        sync.Mutex
	user, pwd string
	mailboxes map[string]*memMailbox
}

func newMemIMAP(user, pwd string) *memIMAP {
	return &memIMAP{user: user, pwd: pwd, mailboxes: map[string]*memMailbox{}}
}

// addMailbox 建（或重置）一个文件夹。
func (m *memIMAP) addMailbox(name string, attrs ...imap.MailboxAttr) *memMailbox {
	m.mu.Lock()
	defer m.mu.Unlock()
	mb := &memMailbox{name: name, attrs: attrs, uidValidity: uint32(time.Now().UnixNano()) & 0xffffff}
	m.mailboxes[name] = mb
	return mb
}

// append 投递一封邮件，返回 UID。调用方自己持有 mailbox 引用时先加锁。
func (m *memIMAP) append(mailbox string, raw []byte, seen bool) uint32 {
	m.mu.Lock()
	defer m.mu.Unlock()
	mb, ok := m.mailboxes[mailbox]
	if !ok {
		mb = m.addMailboxLocked(mailbox)
	}
	return appendToMailboxLocked(mb, raw, seen)
}

// appendToMailboxLocked 在已持锁状态下投递一封。
func appendToMailboxLocked(mb *memMailbox, raw []byte, seen bool) uint32 {
	mb.nextUID++
	msg := &memMessage{uid: mb.nextUID, raw: raw, date: time.Now()}
	if seen {
		msg.flags = append(msg.flags, imap.FlagSeen)
	}
	mb.messages = append(mb.messages, msg)
	return mb.nextUID
}

// addMailboxLocked 持锁建文件夹（供 append 复用）。
func (m *memIMAP) addMailboxLocked(name string) *memMailbox {
	mb := &memMailbox{name: name, uidValidity: uint32(time.Now().UnixNano()) & 0xffffff}
	m.mailboxes[name] = mb
	return mb
}

// setUIDValidity 强改 UIDVALIDITY（模拟服务器文件夹重建），并清空邮件。
func (m *memIMAP) setUIDValidity(mailbox string, v uint32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mailboxes[mailbox].uidValidity = v
	m.mailboxes[mailbox].messages = nil
	m.mailboxes[mailbox].nextUID = 0
}

// memSession 实现单连接的 Session。本项目客户端只用到 LIST/STATUS/SELECT/
// UID SEARCH/FETCH/APPEND，其余方法给最小实现。
type memSession struct {
	srv *memIMAP
	sel *memMailbox
}

func (s *memSession) Close() error { return nil }

func (s *memSession) Login(username, password string) error {
	if username != s.srv.user || password != s.srv.pwd {
		return fmt.Errorf("bad credentials")
	}
	return nil
}

func (s *memSession) Select(mailbox string, _ *imap.SelectOptions) (*imap.SelectData, error) {
	s.srv.mu.Lock()
	defer s.srv.mu.Unlock()
	mb, ok := s.srv.mailboxes[mailbox]
	if !ok {
		return nil, fmt.Errorf("no such mailbox: %s", mailbox)
	}
	s.sel = mb
	return &imap.SelectData{
		NumMessages: uint32(len(mb.messages)),
		UIDValidity: mb.uidValidity,
		UIDNext:     imap.UID(mb.nextUID + 1),
	}, nil
}

func (s *memSession) Create(string, *imap.CreateOptions) error              { return nil }
func (s *memSession) Delete(string) error                                   { return nil }
func (s *memSession) Rename(string, string, *imap.RenameOptions) error      { return nil }
func (s *memSession) Subscribe(string) error                                { return nil }
func (s *memSession) Unsubscribe(string) error                              { return nil }
func (s *memSession) Unselect() error                                       { return nil }
func (s *memSession) Poll(*imapserver.UpdateWriter, bool) error             { return nil }
func (s *memSession) Idle(*imapserver.UpdateWriter, <-chan struct{}) error  { return nil }
func (s *memSession) Expunge(*imapserver.ExpungeWriter, *imap.UIDSet) error { return nil }
func (s *memSession) Store(*imapserver.FetchWriter, imap.NumSet, *imap.StoreFlags, *imap.StoreOptions) error {
	return nil
}
func (s *memSession) Copy(imap.NumSet, string) (*imap.CopyData, error) {
	return nil, fmt.Errorf("unsupported")
}

func (s *memSession) List(w *imapserver.ListWriter, _ string, _ []string, _ *imap.ListOptions) error {
	s.srv.mu.Lock()
	defer s.srv.mu.Unlock()
	for _, mb := range s.srv.mailboxes {
		if err := w.WriteList(&imap.ListData{Attrs: mb.attrs, Delim: '/', Mailbox: mb.name}); err != nil {
			return err
		}
	}
	return nil
}

func (s *memSession) Status(mailbox string, _ *imap.StatusOptions) (*imap.StatusData, error) {
	s.srv.mu.Lock()
	defer s.srv.mu.Unlock()
	mb, ok := s.srv.mailboxes[mailbox]
	if !ok {
		return nil, fmt.Errorf("no such mailbox: %s", mailbox)
	}
	var maxUID uint32
	for _, msg := range mb.messages {
		if msg.uid > maxUID {
			maxUID = msg.uid
		}
	}
	n := uint32(len(mb.messages))
	return &imap.StatusData{
		Mailbox:     mailbox,
		NumMessages: &n,
		UIDNext:     imap.UID(mb.nextUID + 1),
		UIDValidity: mb.uidValidity,
	}, nil
}

func (s *memSession) Append(mailbox string, r imap.LiteralReader, opts *imap.AppendOptions) (*imap.AppendData, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	s.srv.mu.Lock()
	defer s.srv.mu.Unlock()
	mb, ok := s.srv.mailboxes[mailbox]
	if !ok {
		mb = s.srv.addMailboxLocked(mailbox)
	}
	uid := appendToMailboxLocked(mb, raw, false)
	if opts != nil {
		mb.messages[len(mb.messages)-1].flags = opts.Flags
	}
	return &imap.AppendData{UID: imap.UID(uid)}, nil
}

func (s *memSession) Search(kind imapserver.NumKind, criteria *imap.SearchCriteria, _ *imap.SearchOptions) (*imap.SearchData, error) {
	s.srv.mu.Lock()
	defer s.srv.mu.Unlock()
	mb := s.sel
	if mb == nil {
		return nil, fmt.Errorf("no mailbox selected")
	}
	res := &imap.SearchData{All: imap.UIDSet{}}
	if kind != imapserver.NumKindUID {
		return res, nil
	}
	uidSet := imap.UIDSet{}
	// 预解析 UID 集合，判断每封是否命中。
	for _, msg := range mb.messages {
		uid := imap.UID(msg.uid)
		if criteria.UID != nil {
			match := false
			for i := range criteria.UID {
				if criteria.UID[i].Contains(uid) {
					match = true
					break
				}
			}
			if !match {
				continue
			}
		}
		if !criteria.Since.IsZero() && msg.date.Before(criteria.Since) {
			continue
		}
		uidSet.AddNum(uid)
	}
	res.All = uidSet
	return res, nil
}

func (s *memSession) Fetch(w *imapserver.FetchWriter, numSet imap.NumSet, options *imap.FetchOptions) error {
	s.srv.mu.Lock()
	defer s.srv.mu.Unlock()
	mb := s.sel
	if mb == nil {
		return fmt.Errorf("no mailbox selected")
	}
	uidSet, ok := numSet.(imap.UIDSet)
	if !ok {
		return fmt.Errorf("only UID sets are supported")
	}
	for _, msg := range mb.messages {
		uid := imap.UID(msg.uid)
		if !uidSet.Contains(uid) {
			continue
		}
		// 客户端始终按 UID fetch：响应里的序号用 UID 本身（内存服务器不维护 seq 映射）。
		fw := w.CreateMessage(uint32(uid))
		if options.UID {
			fw.WriteUID(uid)
		}
		if options.Flags {
			fw.WriteFlags(msg.flags)
		}
		if options.InternalDate {
			fw.WriteInternalDate(msg.date)
		}
		if options.RFC822Size {
			fw.WriteRFC822Size(int64(len(msg.raw)))
		}
		if options.Envelope {
			fw.WriteEnvelope(parseEnvelope(msg.raw))
		}
		if len(options.BodySection) > 0 {
			bs := options.BodySection[0]
			body := extractBody(msg.raw)
			if bs.Partial != nil && int(bs.Partial.Size) < len(body) {
				body = body[:bs.Partial.Size]
			}
			wc := fw.WriteBodySection(bs, int64(len(body)))
			_, _ = wc.Write([]byte(body))
			_ = wc.Close()
		}
		fw.Close()
	}
	return nil
}

// parseEnvelope 从原始邮件里抽 Subject/From（简化：够测试用即可）。
func parseEnvelope(raw []byte) *imap.Envelope {
	env := &imap.Envelope{Date: time.Now(), Subject: headerValue(raw, "Subject")}
	if from := headerValue(raw, "From"); from != "" {
		local, domain, _ := strings.Cut(from, "@")
		env.From = []imap.Address{{Mailbox: local, Host: domain}}
	}
	if to := headerValue(raw, "To"); to != "" {
		local, domain, _ := strings.Cut(to, "@")
		env.To = []imap.Address{{Mailbox: local, Host: domain}}
	}
	return env
}

// headerValue 取首行头值；没有返回空。
func headerValue(raw []byte, key string) string {
	for _, line := range strings.Split(string(raw), "\r\n") {
		if k, v, ok := strings.Cut(line, ":"); ok && strings.EqualFold(strings.TrimSpace(k), key) {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// extractBody 取空行之后的正文。
func extractBody(raw []byte) string {
	parts := strings.SplitN(string(raw), "\r\n\r\n", 2)
	if len(parts) == 2 {
		return parts[1]
	}
	return string(raw)
}

// buildTestMail 造一封最简单的 RFC822 邮件原文。
func buildTestMail(from, to, subject, body string, seen bool) []byte {
	return []byte("From: " + from + "\r\n" +
		"To: " + to + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"Date: " + time.Now().Format(time.RFC1123Z) + "\r\n" +
		"\r\n" + body)
}

// startMemIMAP 起一个 loopback 隐式 TLS IMAP 服务，返回监听端口。
func startMemIMAP(t *testing.T, backend *memIMAP) (port int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen IMAP: %v", err)
	}
	srv := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return &memSession{srv: backend}, nil, nil
		},
		Caps: imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapUIDPlus: {}},
	})
	tlsLn := tls.NewListener(ln, &tls.Config{Certificates: []tls.Certificate{testCert(t)}})
	go func() { _ = srv.Serve(tlsLn) }()
	t.Cleanup(func() { _ = srv.Close() })
	return ln.Addr().(*net.TCPAddr).Port
}

// ---- 内存 SMTP 服务器 ----

// memSMTP 记录收到的邮件（信封 + 数据）。
type memSMTP struct {
	mu      sync.Mutex
	mailbox [][2]string // [from, to]
	bodies  [][]byte
}

func (m *memSMTP) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.mailbox)
}

// memSMTPBackend 实现 go-smtp 的 Backend。
type memSMTPBackend struct{ m *memSMTP }

func (b *memSMTPBackend) NewSession(*smtp.Conn) (smtp.Session, error) {
	return &memSMTPSession{m: b.m}, nil
}

// memSMTPSession 支持固定账号的 PLAIN 认证（生产路径 smtpSend 总带 Auth）。
type memSMTPSession struct {
	m    *memSMTP
	from string
	to   []string
}

func (s *memSMTPSession) Mail(from string, _ *smtp.MailOptions) error {
	s.from = from
	return nil
}
func (s *memSMTPSession) Rcpt(to string, _ *smtp.RcptOptions) error {
	s.to = append(s.to, to)
	return nil
}
func (s *memSMTPSession) Data(r io.Reader) error {
	raw, _ := io.ReadAll(r)
	s.m.mu.Lock()
	s.m.mailbox = append(s.m.mailbox, [2]string{s.from, strings.Join(s.to, ",")})
	s.m.bodies = append(s.m.bodies, raw)
	s.m.mu.Unlock()
	return nil
}
func (s *memSMTPSession) Reset()        {}
func (s *memSMTPSession) Logout() error { return nil }

// AuthMechanisms/Auth 是 go-smtp 的 AuthSession 扩展：只认 PLAIN，账号密码固定。
func (s *memSMTPSession) AuthMechanisms() []string { return []string{"PLAIN"} }
func (s *memSMTPSession) Auth(mech string) (sasl.Server, error) {
	if mech != "PLAIN" {
		return nil, fmt.Errorf("unsupported mechanism: %s", mech)
	}
	return sasl.NewPlainServer(func(_, username, password string) error {
		if username != "smtp-user" || password != "smtp-pass" {
			return fmt.Errorf("bad credentials")
		}
		return nil
	}), nil
}

// startMemSMTP 起一个 loopback SMTP（明文 + 允许非 TLS 认证）服务器，返回端口。
func startMemSMTP(t *testing.T, backend smtp.Backend) (port int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen SMTP: %v", err)
	}
	srv := smtp.NewServer(backend)
	srv.AllowInsecureAuth = true
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return ln.Addr().(*net.TCPAddr).Port
}

// ---- 配置与账号脚手架 ----

// seedMailAccount 写一条指向测试 IMAP/SMTP 的账号，并返回账号 id。
func seedMailAccount(t *testing.T, app *bootstrap.App, teamID string, imapPort, smtpPort int) string {
	t.Helper()
	id := "mbx-test"
	acc := &model.MailAccount{
		ID: id, TeamID: teamID, OwnerID: "test-admin",
		Name: "测试邮箱", Email: "smtp-user@example.com", Enabled: true,
		IMAPHost: "127.0.0.1", IMAPPort: imapPort, IMAPUsername: "imap-user", IMAPPassword: "imap-pass",
		SMTPHost: "127.0.0.1", SMTPPort: smtpPort, SMTPUsername: "smtp-user", SMTPPassword: "smtp-pass",
		InsecureTLS: true,
	}
	if err := app.DB.Create(acc).Error; err != nil {
		t.Fatalf("写入测试邮件账号: %v", err)
	}
	return id
}

// ---- 用例 ----

func TestMailSyncEndpoint(t *testing.T) {
	imapSrv := newMemIMAP("imap-user", "imap-pass")
	imapSrv.addMailbox("INBOX")
	imapSrv.addMailbox("Sent", imap.MailboxAttrSent)
	imapPort := startMemIMAP(t, imapSrv)
	smtpPort := startMemSMTP(t, &memSMTPBackend{m: &memSMTP{}})

	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")
	teamID := "team-mail"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	accID := seedMailAccount(t, app, teamID, imapPort, smtpPort)

	// ---- 首次同步：INBOX 两封 + Sent 一封 ----
	imapSrv.append("INBOX", buildTestMail("boss@example.com", "me@example.com", "报价确认", "第一封正文", false), false)
	imapSrv.append("INBOX", buildTestMail("client@example.com", "me@example.com", "Re: 报价确认", "第二封正文", true), false)
	imapSrv.append("Sent", buildTestMail("me@example.com", "client@example.com", "发出去的报价", "发送正文", false), false)

	status, _, doc := call(t, srv, "POST", "/api/mail-center/accounts/"+accID+"/sync", "", token)
	if status != 200 {
		t.Fatalf("首次同步状态码 = %d，期望 200（响应 %v）", status, doc)
	}
	if doc["ok"] != true {
		t.Errorf("同步响应 ok = %v，期望 true", doc["ok"])
	}

	// 列表应能查到 3 封（kind 过滤 + 关键词过滤）。
	status, _, doc = call(t, srv, "GET", "/api/mail-center/messages?mailboxId="+accID, "", token)
	if status != 200 {
		t.Fatalf("邮件列表状态码 = %d（响应 %v）", status, doc)
	}
	if doc["total"].(float64) != 3 {
		t.Fatalf("列表 total = %v，期望 3（响应 %v）", doc["total"], doc)
	}
	items := doc["items"].([]any)

	// 形状抽查：第一封（按 id 排序无关，任取一封断言字段齐全）。
	first := items[0].(map[string]any)
	for _, key := range []string{"id", "mailboxId", "folder", "kind", "direction", "subject", "from", "snippet", "read", "uid"} {
		if _, ok := first[key]; !ok {
			t.Errorf("邮件列表项缺字段 %s: %v", key, first)
		}
	}

	// kind=inbox 过滤应命中 2 封；kind=sent 命中 1 封。
	_, _, doc = call(t, srv, "GET", "/api/mail-center/messages?mailboxId="+accID+"&kind=inbox", "", token)
	if doc["total"].(float64) != 2 {
		t.Errorf("kind=inbox total = %v，期望 2", doc["total"])
	}
	_, _, doc = call(t, srv, "GET", "/api/mail-center/messages?mailboxId="+accID+"&kind=sent", "", token)
	if doc["total"].(float64) != 1 {
		t.Errorf("kind=sent total = %v，期望 1", doc["total"])
	}

	// ---- 增量：再投一封，再同步，不重不丢 ----
	imapSrv.append("INBOX", buildTestMail("boss@example.com", "me@example.com", "第三封", "增量正文", false), false)
	status, _, _ = call(t, srv, "POST", "/api/mail-center/accounts/"+accID+"/sync", "", token)
	if status != 200 {
		t.Fatalf("增量同步状态码 = %d", status)
	}
	_, _, doc = call(t, srv, "GET", "/api/mail-center/messages?mailboxId="+accID+"&kind=inbox", "", token)
	if doc["total"].(float64) != 3 {
		t.Fatalf("增量后 inbox total = %v，期望 3（重拉会丢、漏拉会少）", doc["total"])
	}

	// 重复同步（无新邮件）总数不变——幂等。
	call(t, srv, "POST", "/api/mail-center/accounts/"+accID+"/sync", "", token)
	_, _, doc = call(t, srv, "GET", "/api/mail-center/messages?mailboxId="+accID, "", token)
	if doc["total"].(float64) != 4 {
		t.Errorf("幂等同步后 total = %v，期望 4（重复同步不该产生重复行）", doc["total"])
	}

	// 详情：正文与摘要在详情里。
	_, _, doc = call(t, srv, "GET", "/api/mail-center/messages?mailboxId="+accID+"&kind=inbox", "", token)
	inboxMsgs := doc["items"].([]any)
	target := inboxMsgs[0].(map[string]any)
	id := target["id"].(string)
	status, _, doc = call(t, srv, "GET", "/api/mail-center/messages/"+id, "", token)
	if status != 200 {
		t.Fatalf("详情状态码 = %d（响应 %v）", status, doc)
	}
	if doc["body"] == "" {
		t.Errorf("详情缺 body: %v", doc)
	}

	// 标记已读/未读。
	status, _, _ = call(t, srv, "POST", "/api/mail-center/messages/"+id+"/read", "", token)
	if status != 200 {
		t.Errorf("标记已读状态码 = %d", status)
	}
	_, _, doc = call(t, srv, "GET", "/api/mail-center/messages/"+id, "", token)
	if doc["read"] != true {
		t.Errorf("read = %v，期望 true", doc["read"])
	}
}

func TestMailUIDValidityReset(t *testing.T) {
	imapSrv := newMemIMAP("imap-user", "imap-pass")
	imapSrv.addMailbox("INBOX")
	imapPort := startMemIMAP(t, imapSrv)
	_ = startMemSMTP(t, &memSMTPBackend{m: &memSMTP{}})

	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")
	teamID := "team-mail-uv"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	accID := seedMailAccount(t, app, teamID, imapPort, 1)

	imapSrv.append("INBOX", buildTestMail("a@x.com", "me@x.com", "旧UID的信", "旧正文", false), false)
	call(t, srv, "POST", "/api/mail-center/accounts/"+accID+"/sync", "", token)
	_, _, doc := call(t, srv, "GET", "/api/mail-center/messages?mailboxId="+accID, "", token)
	if doc["total"].(float64) != 1 {
		t.Fatalf("首次同步 total = %v，期望 1", doc["total"])
	}

	// 服务器文件夹重建：UIDVALIDITY 变化 + 邮件清空重投。
	imapSrv.setUIDValidity("INBOX", 999999)
	imapSrv.append("INBOX", buildTestMail("b@x.com", "me@x.com", "新UID的信", "新正文", false), false)
	status, _, _ := call(t, srv, "POST", "/api/mail-center/accounts/"+accID+"/sync", "", token)
	if status != 200 {
		t.Fatalf("UIDVALIDITY 变化后同步状态码 = %d", status)
	}
	_, _, doc = call(t, srv, "GET", "/api/mail-center/messages?mailboxId="+accID, "", token)
	if doc["total"].(float64) != 1 {
		t.Fatalf("UIDVALIDITY 变化后 total = %v，期望 1（旧 UID 空间的邮件必须被清掉，否则按新 UID 全量重拉会重复）", doc["total"])
	}
	subject := doc["items"].([]any)[0].(map[string]any)["subject"]
	if subject != "新UID的信" {
		t.Errorf("重拉后的信 subject = %v，期望 新UID的信", subject)
	}
}

func TestMailSendEndpoint(t *testing.T) {
	imapSrv := newMemIMAP("imap-user", "imap-pass")
	imapSrv.addMailbox("INBOX")
	sentBox := imapSrv.addMailbox("Sent", imap.MailboxAttrSent)
	imapPort := startMemIMAP(t, imapSrv)
	smtpSrv := &memSMTP{}
	smtpPort := startMemSMTP(t, &memSMTPBackend{m: smtpSrv})

	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")
	teamID := "team-mail-send"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	accID := seedMailAccount(t, app, teamID, imapPort, smtpPort)

	status, _, doc := call(t, srv, "POST", "/api/mail-center/send",
		fmt.Sprintf(`{"mailboxId":%q,"to":"dest@example.com","subject":"测试发件","body":"发件正文"}`, accID), token)
	if status != 200 {
		t.Fatalf("发件状态码 = %d（响应 %v）", status, doc)
	}
	if doc["direction"] != model.MailDirectionOut {
		t.Errorf("落库 direction = %v，期望 out", doc["direction"])
	}
	if doc["subject"] != "测试发件" {
		t.Errorf("落库 subject = %v", doc["subject"])
	}

	// SMTP 桩确实收到一封。
	if n := smtpSrv.count(); n != 1 {
		t.Fatalf("SMTP 桩收到 %d 封，期望 1", n)
	}
	smtpSrv.mu.Lock()
	env := smtpSrv.mailbox[0]
	smtpSrv.mu.Unlock()
	if env[0] != "smtp-user@example.com" || env[1] != "dest@example.com" {
		t.Errorf("SMTP 信封 = %v，期望 from=smtp-user@example.com to=dest@example.com", env)
	}

	// 已发送邮件也 append 到 IMAP Sent（best effort，桩里应出现）。
	imapSrv.mu.Lock()
	n := len(sentBox.messages)
	imapSrv.mu.Unlock()
	if n != 1 {
		t.Errorf("IMAP Sent 桩有 %d 封，期望 1（appendSent best effort）", n)
	}

	// 发件后的邮件应出现在 kind=sent 列表里。
	_, _, doc = call(t, srv, "GET", "/api/mail-center/messages?mailboxId="+accID+"&kind=sent", "", token)
	if doc["total"].(float64) != 1 {
		t.Errorf("kind=sent total = %v，期望 1", doc["total"])
	}
}

func TestMailAuthz(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, userID := login(t, srv, "admin@example.com", "admin123")
	teamID := "team-mail-authz"
	if err := app.DB.Model(&model.User{}).Where("id = ?", userID).Update("team_id", teamID).Error; err != nil {
		t.Fatalf("设置团队: %v", err)
	}
	accID := seedMailAccount(t, app, teamID, 1, 1)

	// 未登录一律 401。
	for _, tc := range []struct{ method, path string }{
		{"GET", "/api/mail-center/accounts"},
		{"POST", "/api/mail-center/accounts/" + accID + "/sync"},
		{"GET", "/api/mail-center/messages"},
	} {
		status, _, _ := call(t, srv, tc.method, tc.path, "", "")
		if status != 401 {
			t.Errorf("无令牌 %s %s 状态码 = %d，期望 401", tc.method, tc.path, status)
		}
	}

	// 跨团队账号按不存在回（404）。
	imapSrv2 := newMemIMAP("u", "p")
	imapSrv2.addMailbox("INBOX")
	otherPort := startMemIMAP(t, imapSrv2)
	other := &model.MailAccount{
		ID: "mbx-other", TeamID: "team-elsewhere", OwnerID: "x", Name: "别的团队", Email: "x@x.com",
		IMAPHost: "127.0.0.1", IMAPPort: otherPort, IMAPUsername: "u", IMAPPassword: "p", Enabled: true,
		InsecureTLS: true,
	}
	if err := app.DB.Create(other).Error; err != nil {
		t.Fatalf("写入跨团队账号: %v", err)
	}
	status, _, _ := call(t, srv, "POST", "/api/mail-center/accounts/mbx-other/sync", "", token)
	if status != 404 {
		t.Errorf("跨团队同步状态码 = %d，期望 404", status)
	}
	status, _, doc := call(t, srv, "GET", "/api/mail-center/messages?mailboxId=mbx-other", "", token)
	if status != 200 && status != 404 {
		t.Errorf("跨团队列表状态码 = %d，期望 200（空列表）或 404", status)
	}
	if status == 200 && doc["total"].(float64) != 0 {
		t.Errorf("跨团队列表 total = %v，期望 0（不得跨团队泄露）", doc["total"])
	}

	// 校验：缺 name/email 时 400。
	status, _, _ = call(t, srv, "POST", "/api/mail-center/accounts", `{"email":"a@b.com"}`, token)
	if status != 400 {
		t.Errorf("缺 name 建账号状态码 = %d，期望 400", status)
	}

	// 编辑账号：PATCH 保留密码（不回传密码也能改其它字段）。
	status, _, doc = call(t, srv, "PATCH", "/api/mail-center/accounts/"+accID,
		`{"name":"改名后的邮箱","email":"smtp-user@example.com"}`, token)
	if status != 200 {
		t.Fatalf("PATCH 账号状态码 = %d（响应 %v）", status, doc)
	}
	var saved model.MailAccount
	if err := app.DB.Where("id = ?", accID).First(&saved).Error; err != nil {
		t.Fatalf("读回账号: %v", err)
	}
	if saved.IMAPPassword != "imap-pass" {
		t.Errorf("PATCH 后 IMAP 密码 = %q，期望保留 imap-pass", saved.IMAPPassword)
	}
	if saved.Name != "改名后的邮箱" {
		t.Errorf("PATCH 后 name = %q", saved.Name)
	}
}
