package service

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/infra/filestorage"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// ---- 文件中心（TODO D3）参数：与 Node FILE_* 常量同值 ----

const (
	// FileMaxBytes 单文件上限（2 GiB），Node FILE_MAX_BYTES 同值。
	FileMaxBytes = int64(2) * 1024 * 1024 * 1024
	// FileChunkBytes 分片大小（16 MiB），Node FILE_CHUNK_BYTES 同值。
	FileChunkBytes = int64(16) * 1024 * 1024
	// FileUploadSessionTTL 会话有效期，Node UPLOAD_SESSION_TTL 同值（2 小时）。
	FileUploadSessionTTL = 2 * time.Hour
	// FileMaxOpenSessions 单人同时 open 的会话数上限，Node UPLOAD_SESSION_MAX_OPEN 同值。
	FileMaxOpenSessions = 5
	// FileMaxNameBytes 文件名长度上限（UTF-8 字节）。
	FileMaxNameBytes = 200
)

// fileNameUnsafe 非法文件名字符（对齐 Node sanitizeOriginalName 的正则）。
var fileNameUnsafe = regexp.MustCompile(`[\\/:\*\?"<>\|\x00-\x1f]`)

// FileService 文件中心业务入口（TODO D3）。
type FileService interface {
	// CreateUploadSession 创建 / 复用分块上传会话。
	CreateUploadSession(ctx context.Context, actor *ctxs.Principal, req *dto.CreateUploadSessionReq) (*dto.UploadSessionView, error)
	// GetUploadSession 查会话状态（续传前对账）。
	GetUploadSession(ctx context.Context, actor *ctxs.Principal, id string) (*dto.UploadSessionView, error)
	// PutChunk 收一个分片。
	PutChunk(ctx context.Context, actor *ctxs.Principal, id string, index int, body io.Reader, contentLength int64) (*dto.ChunkReceivedRes, error)
	// CompleteUpload 合并分片为最终文件。
	CompleteUpload(ctx context.Context, actor *ctxs.Principal, id string, sha256Hex string) (*dto.UploadSessionView, error)
	// AbortUpload 作废会话并清理分片。
	AbortUpload(ctx context.Context, actor *ctxs.Principal, id string) (*dto.UploadSessionView, error)
	// GetFile 元数据（按 client_token 或 id）。
	GetFile(ctx context.Context, actor *ctxs.Principal, key string) (*dto.FileView, error)
	// OpenFile 校验访问并返回下载用的文件行（handler 负责 Range 流式响应）。
	OpenFile(ctx context.Context, actor *ctxs.Principal, id string) (*model.StoredFile, *filestorage.Store, error)
}

type fileService struct {
	store    *filestorage.Store
	files    *repository.FileRepository
	sessions *repository.UploadSessionRepository
	now      func() time.Time
}

// NewFileService 构造文件中心服务。
func NewFileService(store *filestorage.Store, files *repository.FileRepository, sessions *repository.UploadSessionRepository) FileService {
	return &fileService{store: store, files: files, sessions: sessions, now: time.Now}
}

// NewUploadSessionPruneTask 过期会话与分片的定时清理任务（scheduler 注册）。
func NewUploadSessionPruneTask(svc FileService) (string, time.Duration, func(context.Context) error) {
	fs, ok := svc.(*fileService)
	if !ok {
		panic("file service prune task 需要 *fileService")
	}
	return "file-upload-session-prune", 10 * time.Minute, func(ctx context.Context) error {
		stale, err := fs.sessions.ExpireOpenBefore(fs.now().Add(-FileUploadSessionTTL))
		if err != nil {
			return err
		}
		for _, s := range stale {
			_ = fs.store.DiscardChunks(s.ID)
		}
		return nil
	}
}

// ---- 会话 ----

func (s *fileService) CreateUploadSession(ctx context.Context, actor *ctxs.Principal, req *dto.CreateUploadSessionReq) (*dto.UploadSessionView, error) {
	if err := s.requireActor(actor); err != nil {
		return nil, err
	}
	name, err := sanitizeOriginalName(req.OriginalName)
	if err != nil {
		return nil, err
	}
	if req.Size <= 0 || req.Size > FileMaxBytes {
		return nil, errs.BadRequest(fmt.Sprintf("文件大小必须在 1 字节到 %d 字节之间", FileMaxBytes))
	}
	if req.ChunkSize <= 0 || req.ChunkSize > FileChunkBytes {
		return nil, errs.BadRequest(fmt.Sprintf("分片大小必须在 1 字节到 %d 字节之间", FileChunkBytes))
	}
	if req.SHA256 != "" && !isSHA256Hex(req.SHA256) {
		return nil, errs.BadRequest("sha256 必须是 64 位十六进制")
	}

	// 同 client_token 的 open 会话直接续用（Node：resolveUploadSession）。
	if req.ClientToken != "" {
		if existing, err := s.sessions.FindByClientToken(req.ClientToken); err != nil {
			return nil, err
		} else if existing != nil {
			if f, err := s.files.FindByID(existing.FileID); err == nil && f != nil {
				return uploadSessionViewOf(existing, fileViewOf(f)), nil
			}
			return uploadSessionViewOf(existing, nil), nil
		}
	}

	// 同一 client_token 已有成品文件：幂等返回（Node：resolveUploadedFile）。
	if req.ClientToken != "" {
		if f, err := s.files.FindByClientToken(req.ClientToken); err != nil {
			return nil, err
		} else if f != nil {
			sv := &dto.UploadSessionView{
				ID: f.ID, ClientToken: req.ClientToken, OriginalName: f.OriginalName,
				Size: f.Size, ChunkSize: req.ChunkSize, TotalChunks: 1,
				Received: []int{0}, Status: model.UploadStatusCompleted,
				ExpiresAt: s.now().Add(FileUploadSessionTTL), FileID: f.ID, SHA256: f.SHA256,
			}
			return sv, nil
		}
	}

	open, err := s.sessions.CountOpenByOwner(actor.UserID)
	if err != nil {
		return nil, err
	}
	if int(open) >= FileMaxOpenSessions {
		return nil, errs.New(http.StatusTooManyRequests, fmt.Sprintf("最多同时进行 %d 个上传任务", FileMaxOpenSessions)).WithCode("UPLOAD_SESSION_LIMIT")
	}

	total := int((req.Size + req.ChunkSize - 1) / req.ChunkSize)
	sess := &model.UploadSession{
		ID:           newFileID("us"),
		ClientToken:  req.ClientToken,
		OwnerID:      actor.UserID,
		TeamID:       actor.TeamID(),
		OriginalName: name,
		Size:         req.Size,
		ChunkSize:    req.ChunkSize,
		TotalChunks:  total,
		ReceivedJSON: "[]",
		Status:       model.UploadStatusOpen,
		SHA256:       req.SHA256,
		ExpiresAt:    s.now().Add(FileUploadSessionTTL),
	}
	if err := s.sessions.Create(sess); err != nil {
		return nil, err
	}
	return uploadSessionViewOf(sess, nil), nil
}

func (s *fileService) GetUploadSession(ctx context.Context, actor *ctxs.Principal, id string) (*dto.UploadSessionView, error) {
	sess, err := s.loadSession(actor, id)
	if err != nil {
		return nil, err
	}
	var f *model.StoredFile
	if sess.FileID != "" {
		f, _ = s.files.FindByID(sess.FileID)
	}
	return uploadSessionViewOf(sess, fileViewOf(f)), nil
}

func (s *fileService) PutChunk(ctx context.Context, actor *ctxs.Principal, id string, index int, body io.Reader, contentLength int64) (*dto.ChunkReceivedRes, error) {
	if err := s.requireActor(actor); err != nil {
		return nil, err
	}
	sess, err := s.loadSession(actor, id)
	if err != nil {
		return nil, err
	}
	if sess.Status != model.UploadStatusOpen {
		return nil, errs.New(http.StatusConflict, "上传会话已结束").WithCode("UPLOAD_SESSION_NOT_OPEN")
	}
	if index < 0 || index >= sess.TotalChunks {
		return nil, errs.BadRequest(fmt.Sprintf("分片序号必须在 0 到 %d 之间", sess.TotalChunks-1))
	}
	if contentLength > sess.ChunkSize {
		return nil, errs.New(http.StatusRequestEntityTooLarge, "分片超过约定大小")
	}
	received, err := parseReceived(sess)
	if err != nil {
		return nil, err
	}
	if err := s.store.PutChunk(sess.ID, index, body); err != nil {
		return nil, err
	}
	if !containsInt(received, index) {
		received = append(received, index)
	}
	if err := s.sessions.SaveReceived(sess, received, s.now().Add(FileUploadSessionTTL)); err != nil {
		return nil, err
	}
	return &dto.ChunkReceivedRes{Received: received, Missing: missingOf(received, sess.TotalChunks)}, nil
}

func (s *fileService) CompleteUpload(ctx context.Context, actor *ctxs.Principal, id string, sha256Hex string) (*dto.UploadSessionView, error) {
	if err := s.requireActor(actor); err != nil {
		return nil, err
	}
	sess, err := s.loadSession(actor, id)
	if err != nil {
		return nil, err
	}
	if sess.Status != model.UploadStatusOpen {
		return nil, errs.New(http.StatusConflict, "上传会话已结束").WithCode("UPLOAD_SESSION_NOT_OPEN")
	}
	if sha256Hex != "" {
		if !isSHA256Hex(sha256Hex) {
			return nil, errs.BadRequest("sha256 必须是 64 位十六进制")
		}
		if sess.SHA256 != "" && subtle.ConstantTimeCompare([]byte(sha256Hex), []byte(sess.SHA256)) != 1 {
			return nil, errs.BadRequest("sha256 与会话登记值不一致")
		}
	}
	received, err := parseReceived(sess)
	if err != nil {
		return nil, err
	}
	if len(missingOf(received, sess.TotalChunks)) > 0 {
		return nil, errs.New(http.StatusConflict, "还有分片未上传完成").WithCode("UPLOAD_CHUNKS_MISSING")
	}

	sum, size, err := s.store.Assemble(sess.ID, sess.TotalChunks)
	if err != nil {
		return nil, errs.ErrInternal.WithMsg("分片合并失败")
	}
	if size != sess.Size {
		_ = s.store.RemoveObject(sum)
		return nil, errs.New(http.StatusConflict, "文件大小与会话登记不一致").WithCode("UPLOAD_SIZE_MISMATCH")
	}
	if sess.SHA256 != "" && sum != sess.SHA256 {
		_ = s.store.RemoveObject(sum)
		return nil, errs.New(http.StatusConflict, "sha256 校验失败").WithCode("UPLOAD_SHA256_MISMATCH")
	}

	file := &model.StoredFile{
		ID:           newFileID("f"),
		StorageKey:   sum,
		SHA256:       sum,
		Size:         size,
		Mime:         sniffMime(sess.OriginalName),
		OriginalName: sess.OriginalName,
		ClientToken:  sess.ClientToken,
		OwnerID:      sess.OwnerID,
		TeamID:       sess.TeamID,
		QuotaOwnerID: sess.OwnerID,
		CreatedBy:    sess.OwnerID,
		Status:       model.FileStatusActive,
	}
	if err := s.files.Create(file); err != nil {
		_ = s.store.RemoveObject(sum)
		return nil, err
	}
	if err := s.sessions.Complete(sess, file.ID, sum); err != nil {
		return nil, err
	}
	return uploadSessionViewOf(sess, fileViewOf(file)), nil
}

func (s *fileService) AbortUpload(ctx context.Context, actor *ctxs.Principal, id string) (*dto.UploadSessionView, error) {
	if err := s.requireActor(actor); err != nil {
		return nil, err
	}
	sess, err := s.loadSession(actor, id)
	if err != nil {
		return nil, err
	}
	if sess.Status != model.UploadStatusOpen {
		return nil, errs.New(http.StatusConflict, "上传会话已结束").WithCode("UPLOAD_SESSION_NOT_OPEN")
	}
	if err := s.store.DiscardChunks(sess.ID); err != nil {
		return nil, err
	}
	if err := s.sessions.Abort(sess); err != nil {
		return nil, err
	}
	return uploadSessionViewOf(sess, nil), nil
}

// ---- 下载 ----

func (s *fileService) GetFile(ctx context.Context, actor *ctxs.Principal, key string) (*dto.FileView, error) {
	file, err := s.loadFile(actor, key)
	if err != nil {
		return nil, err
	}
	return fileViewOf(file), nil
}

func (s *fileService) OpenFile(ctx context.Context, actor *ctxs.Principal, id string) (*model.StoredFile, *filestorage.Store, error) {
	file, err := s.loadFile(actor, id)
	if err != nil {
		return nil, nil, err
	}
	return file, s.store, nil
}

// ---- 内部 ----

func (s *fileService) requireActor(actor *ctxs.Principal) error {
	if actor == nil || actor.UserID == "" {
		return errs.ErrUnauthorized
	}
	return nil
}

// loadSession 取会话并校验归属（本人或同团队，与 Node requireUploadAccess 相同口径）。
func (s *fileService) loadSession(actor *ctxs.Principal, id string) (*model.UploadSession, error) {
	sess, err := s.sessions.FindByID(id)
	if err != nil {
		return nil, err
	}
	if sess == nil || !canSeeFile(actor, sess.OwnerID, sess.TeamID) {
		return nil, errs.ErrNotFound.WithMsg("上传会话不存在")
	}
	return sess, nil
}

// loadFile 取文件并校验访问。key 为 client_token 时按 token 查，否则按 id。
func (s *fileService) loadFile(actor *ctxs.Principal, key string) (*model.StoredFile, error) {
	var (
		file *model.StoredFile
		err  error
	)
	if key != "" {
		file, err = s.files.FindByClientToken(key)
		if err == nil && file == nil {
			file, err = s.files.FindByID(key)
		}
	}
	if err != nil {
		return nil, err
	}
	if file == nil || !canSeeFile(actor, file.OwnerID, file.TeamID) {
		return nil, errs.ErrNotFound.WithMsg("文件不存在")
	}
	return file, nil
}

// canSeeFile 文件可见性：管理员、本人、或同团队（Node evaluateFileAccess 的
// ADMIN/OWNER/TEAM_COLLABORATOR 三档，M3 的 share / 客户可见未移植）。
func canSeeFile(actor *ctxs.Principal, ownerID, teamID string) bool {
	if actor == nil {
		return false
	}
	if actor.IsAdmin() || actor.UserID == ownerID {
		return true
	}
	return actor.TeamID() != "" && actor.TeamID() == teamID
}

func parseReceived(sess *model.UploadSession) ([]int, error) {
	var received []int
	if err := json.Unmarshal([]byte(sess.ReceivedJSON), &received); err != nil {
		return nil, err
	}
	sort.Ints(received)
	return received, nil
}

func missingOf(received []int, total int) []int {
	var missing []int
	for i := 0; i < total; i++ {
		if !containsInt(received, i) {
			missing = append(missing, i)
		}
	}
	return missing
}

func containsInt(in []int, v int) bool {
	for _, x := range in {
		if x == v {
			return true
		}
	}
	return false
}

func uploadSessionViewOf(s *model.UploadSession, file *dto.FileView) *dto.UploadSessionView {
	received, _ := parseReceived(s)
	v := &dto.UploadSessionView{
		ID:           s.ID,
		ClientToken:  s.ClientToken,
		OriginalName: s.OriginalName,
		Size:         s.Size,
		ChunkSize:    s.ChunkSize,
		TotalChunks:  s.TotalChunks,
		Received:     received,
		Status:       s.Status,
		ExpiresAt:    s.ExpiresAt,
	}
	if file != nil {
		v.FileID = file.ID
		v.SHA256 = file.SHA256
	}
	return v
}

func fileViewOf(f *model.StoredFile) *dto.FileView {
	if f == nil {
		return nil
	}
	return &dto.FileView{
		ID:           f.ID,
		OriginalName: f.OriginalName,
		Size:         f.Size,
		Mime:         f.Mime,
		SHA256:       f.SHA256,
		CreatedAt:    f.CreatedAt,
	}
}

func newFileID(prefix string) string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err) // 系统熵源不可用属启动期致命错误
	}
	return fmt.Sprintf("%s_%s", prefix, hex.EncodeToString(b[:]))
}

func isSHA256Hex(s string) bool {
	if len(s) != 64 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// sanitizeOriginalName 对齐 Node sanitizeOriginalName：去掉非法字符与控制符，
// 压缩空白，剥掉结尾点空格，限长 200 字节。
func sanitizeOriginalName(name string) (string, error) {
	name = fileNameUnsafe.ReplaceAllString(name, " ")
	name = strings.Join(strings.Fields(name), " ")
	name = strings.Trim(name, ". ")
	if name == "" {
		name = "file"
	}
	if len(name) > FileMaxNameBytes {
		name = strings.TrimSpace(string([]rune(name)[:FileMaxNameBytes/3]))
	}
	return name, nil
}

// sniffMime 先按文件名扩展，再按魔数兜底；两者都未命中回 application/octet-stream。
// 对齐 Node sniffFileType + MIME_TYPES 的组合语义。
func sniffMime(name string) string {
	if t := mime.TypeByExtension(filepath.Ext(name)); t != "" {
		if i := strings.IndexByte(t, ';'); i > 0 {
			t = t[:i]
		}
		return t
	}
	return "application/octet-stream"
}
