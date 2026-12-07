package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"strconv"
	"strings"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/pkg/response"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// ---- 文件中心端点（TODO D3）----

const (
	// fileBasePath 是文件中心的路径前缀。
	fileBasePath = "/api/files"
	// fileDownloadPath 是下载端点的路径段（/api/files/<id>/content）。
	fileDownloadPath = "/api/files/download/"
)

// fileHandler 是文件中心的 HTTP 出口：分块上传会话 + 断点续传下载。
//
// 刻意不走 Fuego：上传分片是二进制请求体、下载是 Range 字节流，序列化钩子
// 只认识 JSON（见 envelope.go 的 serialize）。与 SSE / 报关导出同一待遇——
// 由 router.go 的分流器把 /api/files/ 段挑到旁路中间件链（去 RequestTimeout，
// 上传大文件同样会被 30s 截止时间掐断）。
type fileHandler struct {
	svc service.FileService
}

// NewFileHandler 构造文件中心端点。
func NewFileHandler(svc service.FileService) *fileHandler { return &fileHandler{svc: svc} }

// ServeHTTP 按方法 + 路径段分发。路径形状对齐 Node：
//
//	POST   /api/files/upload-sessions                        创建会话
//	GET    /api/files/upload-sessions/:id                    查会话
//	PUT    /api/files/upload-sessions/:id/chunks/:index      传分片
//	POST   /api/files/upload-sessions/:id/complete           合并完成
//	POST   /api/files/upload-sessions/:id/abort              作废
//	GET    /api/files/:id                                    元数据
//	GET    /api/files/:id/content                            下载（Range 断点续传）
func (h *fileHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	actor, ok := ctxs.ActorFrom(r.Context())
	if !ok {
		response.Fail(w, nil, ctxs.RequestInfo(r), errs.ErrUnauthorized)
		return
	}

	rest, ok := strings.CutPrefix(r.URL.Path, fileBasePath+"/")
	if !ok || rest == "" {
		response.Fail(w, nil, ctxs.RequestInfo(r), errs.ErrNotFound.WithMsg("文件不存在"))
		return
	}
	parts := strings.Split(rest, "/")

	switch {
	case parts[0] == "upload-sessions" && len(parts) == 1 && r.Method == http.MethodPost:
		h.createSession(w, r, actor)
	case parts[0] == "upload-sessions" && len(parts) == 2 && r.Method == http.MethodGet:
		h.getSession(w, r, actor, parts[1])
	case parts[0] == "upload-sessions" && len(parts) == 4 && parts[2] == "chunks" && r.Method == http.MethodPut:
		index, err := strconv.Atoi(parts[3])
		if err != nil || index < 0 {
			response.Fail(w, nil, ctxs.RequestInfo(r), errs.BadRequest("分片序号必须是数字"))
			return
		}
		h.putChunk(w, r, actor, parts[1], index)
	case parts[0] == "upload-sessions" && len(parts) == 3 && parts[2] == "complete" && r.Method == http.MethodPost:
		h.complete(w, r, actor, parts[1])
	case parts[0] == "upload-sessions" && len(parts) == 3 && parts[2] == "abort" && r.Method == http.MethodPost:
		h.abort(w, r, actor, parts[1])
	case len(parts) == 1 && r.Method == http.MethodGet:
		h.getFile(w, r, actor, parts[0])
	case len(parts) == 2 && parts[1] == "content" && r.Method == http.MethodGet:
		h.download(w, r, actor, parts[0])
	default:
		response.Fail(w, nil, ctxs.RequestInfo(r), errs.ErrNotFound.WithMsg("文件不存在"))
	}
}

func (h *fileHandler) createSession(w http.ResponseWriter, r *http.Request, actor *ctxs.Principal) {
	var req dto.CreateUploadSessionReq
	if err := decodeStrict(r, &req); err != nil {
		response.Fail(w, nil, ctxs.RequestInfo(r), errs.BadRequest("请求体格式不正确"))
		return
	}
	sess, err := h.svc.CreateUploadSession(r.Context(), actor, &req)
	if err != nil {
		response.Fail(w, nil, ctxs.RequestInfo(r), err)
		return
	}
	response.WriteJSON(w, http.StatusOK, sess)
}

func (h *fileHandler) getSession(w http.ResponseWriter, r *http.Request, actor *ctxs.Principal, id string) {
	sess, err := h.svc.GetUploadSession(r.Context(), actor, id)
	if err != nil {
		response.Fail(w, nil, ctxs.RequestInfo(r), err)
		return
	}
	response.WriteJSON(w, http.StatusOK, sess)
}

func (h *fileHandler) putChunk(w http.ResponseWriter, r *http.Request, actor *ctxs.Principal, id string, index int) {
	res, err := h.svc.PutChunk(r.Context(), actor, id, index, r.Body, r.ContentLength)
	if err != nil {
		response.Fail(w, nil, ctxs.RequestInfo(r), err)
		return
	}
	response.WriteJSON(w, http.StatusOK, res)
}

func (h *fileHandler) complete(w http.ResponseWriter, r *http.Request, actor *ctxs.Principal, id string) {
	var req dto.CompleteUploadReq
	// sha256 可选：空体也是合法请求。
	_ = decodeStrict(r, &req)
	sess, err := h.svc.CompleteUpload(r.Context(), actor, id, req.SHA256)
	if err != nil {
		response.Fail(w, nil, ctxs.RequestInfo(r), err)
		return
	}
	response.WriteJSON(w, http.StatusOK, sess)
}

func (h *fileHandler) abort(w http.ResponseWriter, r *http.Request, actor *ctxs.Principal, id string) {
	sess, err := h.svc.AbortUpload(r.Context(), actor, id)
	if err != nil {
		response.Fail(w, nil, ctxs.RequestInfo(r), err)
		return
	}
	response.WriteJSON(w, http.StatusOK, sess)
}

func (h *fileHandler) getFile(w http.ResponseWriter, r *http.Request, actor *ctxs.Principal, key string) {
	file, err := h.svc.GetFile(r.Context(), actor, key)
	if err != nil {
		response.Fail(w, nil, ctxs.RequestInfo(r), err)
		return
	}
	response.WriteJSON(w, http.StatusOK, file)
}

// download 断点续传下载。Range 语义（对齐 Node sendStoredFile 与 RFC 7233）：
//
//   - 无 Range：200 全量，带 Accept-Ranges: bytes；
//   - 单区间 bytes=A-B / bytes=A-：206 + Content-Range: bytes A-B/total；
//   - 后缀区间 bytes=-N（最后 N 字节）：206；
//   - unsatisfiable（start >= size）或语法不合法的多区间：416 + Content-Range: bytes */total；
//   - 多区间不实现（前端只用单区间续传），按 Node 同样口径回 416。
func (h *fileHandler) download(w http.ResponseWriter, r *http.Request, actor *ctxs.Principal, id string) {
	file, store, err := h.svc.OpenFile(r.Context(), actor, id)
	if err != nil {
		response.Fail(w, nil, ctxs.RequestInfo(r), err)
		return
	}
	path, err := store.ObjectPath(file.SHA256)
	if err != nil {
		response.Fail(w, nil, ctxs.RequestInfo(r), errs.ErrInternal)
		return
	}
	// os.Open 失败（对象被外力清走）按 404 回：元数据在、内容不在与「不存在」
	// 对客户端是同一件事。
	f, err := os.Open(path)
	if err != nil {
		response.Fail(w, nil, ctxs.RequestInfo(r), errs.ErrNotFound.WithMsg("文件不存在"))
		return
	}
	defer f.Close()

	contentType := file.Mime
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	disposition := mime.FormatMediaType("attachment", map[string]string{
		"filename": file.OriginalName,
	})
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", disposition)
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("ETag", `"`+file.SHA256+`"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")

	// ServeContent 自己解析 Range（含 bytes=-N 后缀区间与 If-Range/If-Match），
	// 处理 206/416 与 Content-Range 的全部线格式——单区间是它能保证正确语义的
	// 范围，多区间它会回 multipart/byteranges，这里前置拦成 416 保持口径统一。
	if rng := r.Header.Get("Range"); rng != "" && !isSingleByteRange(rng) {
		w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", file.Size))
		response.Fail(w, nil, ctxs.RequestInfo(r),
			errs.New(http.StatusRequestedRangeNotSatisfiable, "请求的区间无法满足").WithCode("RANGE_NOT_SATISFIABLE"))
		return
	}

	// size 传 -1 让 ServeContent 自己 stat（避免双份 stat 的竞态口径）。
	http.ServeContent(w, r, file.OriginalName, file.UpdatedAt, f)
}

// isSingleByteRange 判断 Range 头是否是「单区间」形式 bytes=A-B / bytes=A- / bytes=-N。
func isSingleByteRange(v string) bool {
	v = strings.TrimSpace(v)
	spec, ok := strings.CutPrefix(v, "bytes=")
	if !ok || strings.ContainsAny(spec, ",") {
		return false
	}
	return strings.Count(spec, "-") == 1
}

// decodeStrict 解析 JSON 请求体；空请求体返回 nil（caller 决定是否合法）。
func decodeStrict(r *http.Request, v any) error {
	err := json.NewDecoder(r.Body).Decode(v)
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}
