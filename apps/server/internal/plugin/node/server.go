// Server 是 httpProxy dynamic 插件的长驻子进程模式：与 Runner 的一次性调用不同，
// 它把 node 进程拉起来之后不退出，插件在启动完成后经注入的
// __plugin.httpProxy(url) 全局函数把自起 HTTP 服务的地址通知宿主。
//
// 布线（plugins.md 8.5 节）：
//   - 宿主经 SetHostAccept 注入裁决回调（宿主端即 __plugin.httpProxy 动作的
//     接收方，校验回环地址并登记 proxyURL）；
//   - 插件进程意外退出由 OnExit 通知宿主（宿主落 degraded）；
//   - 回环地址校验由宿主端做，这里不重复。
package node

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

// ServerConfig 是长驻 dynamic proxy 子进程的配置。
type ServerConfig struct {
	NodeBin string
	Entry   string
	Dir     string
	// Env 是额外注入子进程的环境变量（不含 PATH/HOME，宿主按需给）。
	Env []string
	// OnExit 在子进程退出时触发（宿主据此落 degraded）。
	OnExit func()
	// StderrLog 接收子进程 stderr（宿主传 slog 的 writer 或 io.Discard）。
	StderrLog io.Writer
}

// stderrLog 是包级 stderr 目标，默认丢弃（宿主可经 StderrLog 覆盖为测试/日志）。
var stderrLog io.Writer = io.Discard

// Server 是一个长驻的 node 子进程。
type Server struct {
	cmd     *exec.Cmd
	exited  chan struct{} // 子进程退出时关闭
	mu      sync.Mutex
	epCh    chan struct{} // 第一次成功通知时关闭
	epURL   string
	notify  bool              // 是否已经成功通知
	pending string            // 宿主接收器就位前暂存的通知
	accept  func(string) bool // 宿主端裁决（host.SetHostAccept 注入）
	closed  bool
}

// StartServer 启动长驻子进程。失败（如 spawn 报错）直接返回 error。
//
// 全局函数 __plugin.httpProxy(url) 经 --require 的 shim 注入（shim 内容是包内
// 常量，写到临时文件再 require）：它把地址以 "GOWORK_PLUGIN_ENDPOINT <url>"
// 一行写到 stdout，宿主从这里解析出插件服务地址。
func StartServer(cfg ServerConfig) (*Server, error) {
	shim, err := writeShim()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(cfg.NodeBin, "--require", shim, cfg.Entry)
	cmd.Dir = cfg.Dir
	env := []string{
		"PATH=" + minimalPath(),
		"GOWORK_PLUGIN_HTTP_PROXY=1",
		"HOME=" + os.TempDir(),
	}
	env = append(env, cfg.Env...)
	cmd.Env = env
	if cfg.StderrLog != nil {
		stderrLog = cfg.StderrLog
	}
	cmd.Stdin = nil
	s := &Server{cmd: cmd, exited: make(chan struct{}), epCh: make(chan struct{})}
	cmd.Stdout = &endpointWriter{srv: s}
	cmd.Stderr = &stderrLogger{log: stderrLog}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("启动 httpProxy 插件子进程: %w", err)
	}
	// Wait 与 Close 的锁序：Wait 在后台 goroutine 里等待，不持 s.mu；
	// Close 只 Kill 进程，不调 cmd.Wait（由上面的 goroutine 收尸），避免死锁。
	go func() {
		_ = cmd.Wait()
		// 竞态窗口：OnExit 与「宿主刚 StartServer 还没 SetHostAccept/WaitEndpoint」
		// 并发时，退出通知仍要送达——epCh 未关闭前 WaitEndpoint 都能感知退出。
		close(s.exited)
		if cfg.OnExit != nil {
			cfg.OnExit()
		}
	}()
	return s, nil
}

// WaitEndpoint 等待插件在时限内通知服务地址。子进程先退出也算失败。
func (s *Server) WaitEndpoint(timeout time.Duration) error {
	t := time.NewTimer(timeout)
	defer t.Stop()
	select {
	case <-s.epCh:
		return nil
	case <-s.exited:
		return fmt.Errorf("httpProxy 插件子进程在通知前退出")
	case <-t.C:
		return fmt.Errorf("httpProxy 插件在 %s 内未通知服务地址", timeout)
	}
}

// Endpoint 返回插件通知来的地址与是否已通知。
func (s *Server) Endpoint() (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.epURL, s.notify
}

// Close 停掉子进程（幂等）。Kill 不需要锁住 s.mu 全程：先置标志，再在锁外 Kill。
func (s *Server) Close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	proc := s.cmd.Process
	s.mu.Unlock()
	if proc != nil {
		_ = proc.Kill()
	}
}

// alive 报告子进程是否还在（Close 之后不算）。
func (s *Server) alive() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.closed
}

// SetHostAccept 设置宿主端的通知接收器（宿主用它校验回环地址并登记 proxyURL）。
// 必须在 WaitEndpoint 之前设置。
func (s *Server) SetHostAccept(accept func(string) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.accept = accept
	// SetHostAccept 之前已经到达的通知（理论上不会，stdout 在 Start 后就通）：
	// 重新裁决一次。
	if s.pending != "" && !s.notify && accept != nil {
		if accept(s.pending) {
			s.epURL = s.pending
			s.notify = true
			close(s.epCh)
		}
		s.pending = ""
	}
}

// registerEndpoint 记录插件通知来的地址；首次成功时关闭 epCh。
// 注意不得在持锁期间调用 alive()（它自己也锁 s.mu，非重入会死锁）。
func (s *Server) registerEndpoint(url string, accept func(string) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.notify || s.closed {
		return
	}
	a := s.accept
	if a == nil {
		// 宿主还没挂接收器：先暂存，SetHostAccept 时再裁决。
		s.pending = url
		return
	}
	if a != nil && !a(url) {
		return
	}
	s.epURL = url
	s.notify = true
	close(s.epCh)
}

// context 兜底引用已移除；shim 见 writeShim。

const shimSource = `// 宿主注入：__plugin.httpProxy(url) 把插件自起 HTTP 服务的地址通知宿主。
// 只接受本机 http://127.0.0.1 或 http://localhost 地址；不支持退出 proxy 模式
// （通知后地址固定，进程退出即 degraded）。
'use strict';
globalThis.__plugin = globalThis.__plugin || {};
globalThis.__plugin.httpProxy = function httpProxy(url) {
  if (typeof url !== 'string' || !/^http:\/\/(127\.0\.0\.1|localhost)(:\d+)?(\/|$)/.test(url)) {
    throw new Error('__plugin.httpProxy 只接受本机 http://127.0.0.1 或 http://localhost 地址');
  }
  process.stdout.write('GOWORK_PLUGIN_ENDPOINT ' + url + '\n');
};
`

// writeShim 把注入 shim 写到临时文件，返回其路径。
func writeShim() (string, error) {
	f, err := os.CreateTemp("", "gowork-plugin-shim-*.cjs")
	if err != nil {
		return "", fmt.Errorf("写 httpProxy shim: %w", err)
	}
	if _, err := f.WriteString(shimSource); err != nil {
		f.Close()
		os.Remove(f.Name())
		return "", fmt.Errorf("写 httpProxy shim: %w", err)
	}
	if err := f.Close(); err != nil {
		os.Remove(f.Name())
		return "", fmt.Errorf("写 httpProxy shim: %w", err)
	}
	return filepath.Clean(f.Name()), nil
}

// endpointWriter 从 stdout 抓插件的通知行：约定 __plugin.httpProxy(url) 由插件
// 侧 shim 捕获后向 stdout 写一行 "GOWORK_PLUGIN_ENDPOINT <url>"。
type endpointWriter struct {
	srv *Server
	buf []byte
}

func (w *endpointWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		i := indexByte(w.buf, '\n')
		if i < 0 {
			break
		}
		line := string(w.buf[:i])
		w.buf = w.buf[i+1:]
		if url, ok := parseEndpointLine(line); ok {
			w.srv.registerEndpoint(url, nil)
			continue
		}
		// 其它行写诊断日志（含插件 console.log）。
		_, _ = stderrLog.Write([]byte("[plugin stdout] "))
		_, _ = stderrLog.Write([]byte(line))
		_, _ = stderrLog.Write([]byte("\n"))
	}
	return len(p), nil
}

// stderrLogger 把子进程 stderr 转发到包级 stderrLog（诊断子进程启动失败用）。
type stderrLogger struct {
	log io.Writer
}

func (w *stderrLogger) Write(p []byte) (int, error) {
	_, _ = w.log.Write(p)
	return len(p), nil
}

// parseEndpointLine 解析通知行。
func parseEndpointLine(line string) (string, bool) {
	const prefix = "GOWORK_PLUGIN_ENDPOINT "
	if len(line) <= len(prefix) || line[:len(prefix)] != prefix {
		return "", false
	}
	return line[len(prefix):], true
}

// indexByte 是 bytes.IndexByte 的局部别名（避免仅为一处引入 bytes 包的重复导入）。
func indexByte(b []byte, c byte) int {
	for i, x := range b {
		if x == c {
			return i
		}
	}
	return -1
}
