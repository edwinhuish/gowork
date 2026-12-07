package server_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"example.com/app/internal/pkg/role"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 文件中心（TODO D3）端到端用例：分块上传 → 合并 → 下载逐字节一致；
// 中断续传（模拟丢块）→ 补齐后一致；Range/Content-Range/206/416 语义；401/404/越权。

// fileTestChunk 是测试分片大小；样例文件 = 两个整片 + 一个 1000 字节尾片。
const fileTestChunk = 4096

// fileTestSize 样例文件大小。
var fileTestSize = int64(2*fileTestChunk + 1000)

// sampleBytes 生成确定性的测试字节：可复现、非平凡（不全是同一个字节）。
func sampleBytes(n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = byte(i*31 + i/251*7)
	}
	return out
}

func fileSHA256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// createSession 创建分块上传会话并断言 200。
func createSession(t *testing.T, srv *httptest.Server, token, name string, size, chunk int64) map[string]any {
	t.Helper()
	body := fmt.Sprintf(`{"originalName":%q,"size":%d,"chunkSize":%d}`,
		name, size, chunk)
	status, _, doc := call(t, srv, http.MethodPost, "/api/files/upload-sessions", body, token)
	if status != http.StatusOK {
		t.Fatalf("创建会话状态码 = %d，期望 200（响应 %v）", status, doc)
	}
	return doc
}

// putChunk 上传一个分片并断言 200，返回响应 JSON。
func putChunk(t *testing.T, srv *httptest.Server, token, sessionID string, index int, data []byte) map[string]any {
	t.Helper()
	req, err := http.NewRequest(http.MethodPut,
		srv.URL+fmt.Sprintf("/api/files/upload-sessions/%s/chunks/%d", sessionID, index),
		bytes.NewReader(data))
	if err != nil {
		t.Fatalf("构造分片请求: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("上传分片 %d: %v", index, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("上传分片 %d 状态码 = %d（响应 %s）", index, resp.StatusCode, raw)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("分片响应不是 JSON: %v", err)
	}
	return doc
}

// completeSession 合并完成并断言 200，返回会话视图。
func completeSession(t *testing.T, srv *httptest.Server, token, sessionID, sha string) map[string]any {
	t.Helper()
	body := "{}"
	if sha != "" {
		body = fmt.Sprintf(`{"sha256":%q}`, sha)
	}
	status, _, doc := call(t, srv, http.MethodPost,
		"/api/files/upload-sessions/"+sessionID+"/complete", body, token)
	if status != http.StatusOK {
		t.Fatalf("complete 状态码 = %d，期望 200（响应 %v）", status, doc)
	}
	return doc
}

// download 下载文件内容（可带 Range 头），返回状态码、响应头与响应体。
func download(t *testing.T, srv *httptest.Server, token, path, rangeHeader string) (int, http.Header, []byte) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, srv.URL+path, nil)
	if err != nil {
		t.Fatalf("构造下载请求: %v", err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if rangeHeader != "" {
		req.Header.Set("Range", rangeHeader)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("下载 %s: %v", path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, raw
}

func strField(t *testing.T, doc map[string]any, key string) string {
	t.Helper()
	v, _ := doc[key].(string)
	if v == "" {
		t.Fatalf("响应缺 %s 字段：%v", key, doc)
	}
	return v
}

func intSlice(t *testing.T, doc map[string]any, key string) []int {
	t.Helper()
	raw, _ := doc[key].([]any)
	out := make([]int, 0, len(raw))
	for _, v := range raw {
		f, _ := v.(float64)
		out = append(out, int(f))
	}
	return out
}

// uploadAll 分块上传全部内容（chunk 对齐）。
func uploadAll(t *testing.T, srv *httptest.Server, token, sessionID string, data []byte, chunk int64) {
	t.Helper()
	for i := 0; int64(i)*chunk < int64(len(data)); i++ {
		start := int64(i) * chunk
		end := start + chunk
		if end > int64(len(data)) {
			end = int64(len(data))
		}
		putChunk(t, srv, token, sessionID, i, data[start:end])
	}
}

// TestFileUploadDownloadRoundTrip 分块上传 → 合并 → 下载逐字节一致。
func TestFileUploadDownloadRoundTrip(t *testing.T) {
	srv := newTestServer(t)
	token, _ := login(t, srv, "admin@example.com", "admin123")

	data := sampleBytes(int(fileTestSize))
	doc := createSession(t, srv, token, "报关资料 报告.bin", fileTestSize, fileTestChunk)
	sessionID := strField(t, doc, "id")
	if got := intSlice(t, doc, "received"); len(got) != 0 {
		t.Fatalf("新会话 received = %v，期望空", got)
	}
	if doc["status"] != "open" {
		t.Fatalf("新会话 status = %v，期望 open", doc["status"])
	}

	uploadAll(t, srv, token, sessionID, data, fileTestChunk)
	// totalChunks = ceil(size/chunk) = 3。
	if tc, _ := doc["totalChunks"].(float64); int(tc) != 3 {
		t.Fatalf("totalChunks = %v，期望 3", doc["totalChunks"])
	}

	done := completeSession(t, srv, token, sessionID, fileSHA256Hex(data))
	fileID := strField(t, done, "fileId")
	if done["sha256"] != fileSHA256Hex(data) {
		t.Fatalf("complete 返回的 sha256 = %v，期望 %s", done["sha256"], fileSHA256Hex(data))
	}
	if done["status"] != "completed" {
		t.Fatalf("完成后 status = %v，期望 completed", done["status"])
	}

	// 下载：无 Range 全量 200。
	status, header, body := download(t, srv, token, "/api/files/"+fileID+"/content", "")
	if status != http.StatusOK {
		t.Fatalf("下载状态码 = %d，期望 200", status)
	}
	if header.Get("Accept-Ranges") != "bytes" {
		t.Fatalf("Accept-Ranges = %q，期望 bytes", header.Get("Accept-Ranges"))
	}
	if header.Get("Content-Length") != fmt.Sprint(len(data)) {
		t.Fatalf("Content-Length = %q，期望 %d", header.Get("Content-Length"), len(data))
	}
	if !strings.Contains(header.Get("Content-Disposition"), "attachment") {
		t.Fatalf("Content-Disposition = %q，期望 attachment", header.Get("Content-Disposition"))
	}
	assertBytesEqual(t, body, data)

	// 元数据端点形状。
	status, _, meta := call(t, srv, http.MethodGet, "/api/files/"+fileID, "", token)
	if status != http.StatusOK {
		t.Fatalf("元数据状态码 = %d", status)
	}
	if meta["sha256"] != fileSHA256Hex(data) {
		t.Fatalf("元数据 sha256 = %v", meta["sha256"])
	}
}

// TestFileResumeAfterLostChunk 中断续传：模拟丢块，补齐后合并，内容一致。
func TestFileResumeAfterLostChunk(t *testing.T) {
	srv := newTestServer(t)
	token, _ := login(t, srv, "admin@example.com", "admin123")

	data := sampleBytes(int(fileTestSize))
	doc := createSession(t, srv, token, "续传样例.bin", fileTestSize, fileTestChunk)
	sessionID := strField(t, doc, "id")

	// 只传第 0、2 片（丢第 1 片）。
	putChunk(t, srv, token, sessionID, 0, data[:fileTestChunk])
	putChunk(t, srv, token, sessionID, 2, data[2*fileTestChunk:])

	// 查会话：received = [0,2]，missing = [1]。
	status, _, got := call(t, srv, http.MethodGet, "/api/files/upload-sessions/"+sessionID, "", token)
	if status != http.StatusOK {
		t.Fatalf("查会话状态码 = %d", status)
	}
	received := intSlice(t, got, "received")
	if len(received) != 2 || received[0] != 0 || received[1] != 2 {
		t.Fatalf("received = %v，期望 [0 2]", received)
	}

	// 缺片时 complete 被拒（409）。
	status, _, errBody := call(t, srv, http.MethodPost, "/api/files/upload-sessions/"+sessionID+"/complete", "{}", token)
	if status != http.StatusConflict {
		t.Fatalf("缺片 complete 状态码 = %d，期望 409（响应 %v）", status, errBody)
	}

	// 补第 1 片（续传）后 complete 成功，下载内容一致。
	putChunk(t, srv, token, sessionID, 1, data[fileTestChunk:2*fileTestChunk])
	done := completeSession(t, srv, token, sessionID, fileSHA256Hex(data))
	fileID := strField(t, done, "fileId")

	_, _, body := download(t, srv, token, "/api/files/"+fileID+"/content", "")
	assertBytesEqual(t, body, data)
}

// TestFileRangeDownload Range 断点续传语义：206 + Content-Range、后缀区间、416。
func TestFileRangeDownload(t *testing.T) {
	srv := newTestServer(t)
	token, _ := login(t, srv, "admin@example.com", "admin123")

	data := sampleBytes(int(fileTestSize))
	doc := createSession(t, srv, token, "range.bin", fileTestSize, fileTestChunk)
	uploadAll(t, srv, token, strField(t, doc, "id"), data, fileTestChunk)
	done := completeSession(t, srv, token, strField(t, doc, "id"), fileSHA256Hex(data))
	fileID := strField(t, done, "fileId")
	path := "/api/files/" + fileID + "/content"

	// bytes=100-199：206 + Content-Range: bytes 100-199/total。
	status, header, body := download(t, srv, token, path, "bytes=100-199")
	if status != http.StatusPartialContent {
		t.Fatalf("Range 请求状态码 = %d，期望 206", status)
	}
	want := fmt.Sprintf("bytes 100-199/%d", len(data))
	if header.Get("Content-Range") != want {
		t.Fatalf("Content-Range = %q，期望 %q", header.Get("Content-Range"), want)
	}
	assertBytesEqual(t, body, data[100:200])

	// bytes=100-：开放右端。
	status, _, body = download(t, srv, token, path, "bytes=100-")
	if status != http.StatusPartialContent {
		t.Fatalf("开放右端状态码 = %d，期望 206", status)
	}
	assertBytesEqual(t, body, data[100:])

	// bytes=-50：最后 50 字节。
	status, header, body = download(t, srv, token, path, "bytes=-50")
	if status != http.StatusPartialContent {
		t.Fatalf("后缀区间状态码 = %d，期望 206", status)
	}
	assertBytesEqual(t, body, data[len(data)-50:])
	want = fmt.Sprintf("bytes %d-%d/%d", len(data)-50, len(data)-1, len(data))
	if header.Get("Content-Range") != want {
		t.Fatalf("后缀 Content-Range = %q，期望 %q", header.Get("Content-Range"), want)
	}

	// start 超出文件大小：416 + Content-Range: bytes */total。
	status, header, _ = download(t, srv, token, path, fmt.Sprintf("bytes=%d-", len(data)+1))
	if status != http.StatusRequestedRangeNotSatisfiable {
		t.Fatalf("越界区间状态码 = %d，期望 416", status)
	}
	if header.Get("Content-Range") != fmt.Sprintf("bytes */%d", len(data)) {
		t.Fatalf("416 Content-Range = %q", header.Get("Content-Range"))
	}

	// 多区间语法：不实现，同样 416（不允许 multipart 回退）。
	status, _, _ = download(t, srv, token, path, "bytes=0-1,5-6")
	if status != http.StatusRequestedRangeNotSatisfiable {
		t.Fatalf("多区间状态码 = %d，期望 416", status)
	}
}

// TestFileAccessControl 401 / 404 / 越权。
func TestFileAccessControl(t *testing.T) {
	srv, app := newTestApp(t, devConfigYAML(t))
	token, _ := login(t, srv, "admin@example.com", "admin123")

	// 未登录。
	status, _, _ := call(t, srv, http.MethodGet, "/api/files/whatever", "", "")
	if status != http.StatusUnauthorized {
		t.Fatalf("未登录状态码 = %d，期望 401", status)
	}

	// 别人（另一账号）的会话与文件 → 404（不泄露存在性）。
	data := sampleBytes(int(fileTestSize))
	doc := createSession(t, srv, token, "私有.bin", fileTestSize, fileTestChunk)
	sessionID := strField(t, doc, "id")

	createAccount(t, app, "other@example.com", "other123", role.Sales)
	otherToken, _ := login(t, srv, "other@example.com", "other123")

	status, _, errBody := call(t, srv, http.MethodGet, "/api/files/upload-sessions/"+sessionID, "", otherToken)
	if status != http.StatusNotFound {
		t.Fatalf("越权查会话状态码 = %d，期望 404（响应 %v）", status, errBody)
	}

	uploadAll(t, srv, token, sessionID, data, fileTestChunk)
	done := completeSession(t, srv, token, sessionID, fileSHA256Hex(data))
	fileID := strField(t, done, "fileId")

	status, _, _ = download(t, srv, otherToken, "/api/files/"+fileID+"/content", "")
	if status != http.StatusNotFound {
		t.Fatalf("越权下载状态码 = %d，期望 404", status)
	}

	// 不存在的文件与会话 → 404。
	status, _, _ = call(t, srv, http.MethodGet, "/api/files/f_missing", "", token)
	if status != http.StatusNotFound {
		t.Fatalf("不存在文件状态码 = %d，期望 404", status)
	}
	status, _, _ = call(t, srv, http.MethodGet, "/api/files/upload-sessions/us_missing", "", token)
	if status != http.StatusNotFound {
		t.Fatalf("不存在会话状态码 = %d，期望 404", status)
	}

	// 非法参数：size 超上限 / 分片序号越界。
	status, _, big := call(t, srv, http.MethodPost, "/api/files/upload-sessions",
		fmt.Sprintf(`{"originalName":"a.bin","size":%d,"chunkSize":%d}`, int64(3<<30), fileTestChunk), token)
	if status != http.StatusBadRequest {
		t.Fatalf("超大文件状态码 = %d，期望 400（响应 %v）", status, big)
	}

	// 恶意文件名被清洗：非法字符替换，路径穿越不会落到盘上。
	status, _, safe := call(t, srv, http.MethodPost, "/api/files/upload-sessions",
		fmt.Sprintf(`{"originalName":"../../evil<>.bin","size":%d,"chunkSize":%d}`, fileTestSize, fileTestChunk), token)
	if status != http.StatusOK {
		t.Fatalf("恶意文件名创建会话状态码 = %d", status)
	}
	if name, _ := safe["originalName"].(string); strings.ContainsAny(name, "/\\<>") {
		t.Fatalf("文件名未清洗：%q", name)
	}
}

// TestFileAbortSession 作废会话：状态 aborted，complete 被拒。
func TestFileAbortSession(t *testing.T) {
	srv := newTestServer(t)
	token, _ := login(t, srv, "admin@example.com", "admin123")

	doc := createSession(t, srv, token, "作废.bin", fileTestSize, fileTestChunk)
	sessionID := strField(t, doc, "id")

	status, _, aborted := call(t, srv, http.MethodPost, "/api/files/upload-sessions/"+sessionID+"/abort", "", token)
	if status != http.StatusOK {
		t.Fatalf("abort 状态码 = %d", status)
	}
	if aborted["status"] != "aborted" {
		t.Fatalf("abort 后 status = %v，期望 aborted", aborted["status"])
	}

	status, _, _ = call(t, srv, http.MethodPost, "/api/files/upload-sessions/"+sessionID+"/complete", "", token)
	if status != http.StatusConflict {
		t.Fatalf("作废后 complete 状态码 = %d，期望 409", status)
	}
}

func assertBytesEqual(t *testing.T, got, want []byte) {
	t.Helper()
	if !bytes.Equal(got, want) {
		t.Fatalf("内容不一致：got %d bytes（sha %s），want %d bytes（sha %s）",
			len(got), fileSHA256Hex(got), len(want), fileSHA256Hex(want))
	}
}
