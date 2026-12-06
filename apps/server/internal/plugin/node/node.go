// Package node 是 nodejs 插件的子进程引擎。
//
// 布线（plugins.md 8.2 节）：
//   - 宿主注入三个环境变量：GOWORK_PLUGIN_ACTION / GOWORK_PLUGIN_PAYLOAD / GOWORK_PLUGIN_TIMEOUT_MS；
//   - 插件进程把动作结果写到 stdout 的最后一行（JSON 字符串），其它输出进宿主日志；
//   - stdin 悬空（继承宿主会污染管道），stderr 限 8KB 带回宿主日志；
//   - 超时硬杀（SIGKILL），exit != 0 一律失败；
//   - exit code 87 是约定的「禁止网络出口」自报错误（插件侧守门触发）。
//
// nodejs 与 default 走同一套动作语义；差异只在执行载体。找不到 Node 二进制时
// 宿主进 degraded（不重启不失败），由 host 包落状态。
package node

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// ExitForbiddenNetwork 是约定的自报退出码：插件侧禁止网络出口守门触发。
const ExitForbiddenNetwork = 87

// DefaultTimeout 是单次动作调用的默认超时。
const DefaultTimeout = 3 * time.Second

// MaxStderr 是带回宿主日志的 stderr 上限。
const MaxStderr = 8 << 10

// Runner 是一次 nodejs 动作调用的执行器。
type Runner struct {
	// NodeBin 是 Node 可执行文件路径（如 "node"）。
	NodeBin string
	// Entry 是插件包内的入口脚本路径。
	Entry string
	// Dir 是插件包根目录（子进程的工作目录）。
	Dir string
}

// Invoke 执行一次动作调用，返回 stdout 最后一行的 JSON 字符串。
// env 额外注入的宿主环境变量（宿主自己决定给多少，默认只给 PATH/HOME 之外的最小集）。
func (r *Runner) Invoke(ctx context.Context, action, payload string, timeout time.Duration) (json.RawMessage, error) {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(cctx, r.NodeBin, r.Entry)
	cmd.Dir = r.Dir
	cmd.Env = []string{
		"PATH=" + minimalPath(),
		"GOWORK_PLUGIN_ACTION=" + action,
		"GOWORK_PLUGIN_PAYLOAD=" + payload,
		"GOWORK_PLUGIN_TIMEOUT_MS=" + fmt.Sprint(timeout.Milliseconds()),
	}
	// stdin 悬空：插件读 stdin 拿到 EOF，不会污染宿主管道。
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	// Stdin 显式置空（nil 时是 /dev/null，等价悬空）。
	cmd.Stdin = nil

	err := cmd.Run()
	if cctx.Err() == context.DeadlineExceeded {
		return nil, fmt.Errorf("nodejs 插件动作 %s 超时（%s）", action, timeout)
	}
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == ExitForbiddenNetwork {
			return nil, fmt.Errorf("nodejs 插件动作 %s 被插件侧网络守门拒绝", action)
		}
		msg := stderr.String()
		if len(msg) > MaxStderr {
			msg = msg[:MaxStderr]
		}
		return nil, fmt.Errorf("nodejs 插件动作 %s 失败: %v; stderr: %s", action, err, strings.TrimSpace(msg))
	}
	last := lastLine(stdout.String())
	if last == "" {
		return nil, fmt.Errorf("nodejs 插件动作 %s 没有输出", action)
	}
	if !json.Valid([]byte(last)) {
		return nil, fmt.Errorf("nodejs 插件动作 %s 的输出不是 JSON", action)
	}
	return json.RawMessage(last), nil
}

// lastLine 取 stdout 的最后一行非空行（插件把结果写在这里）。
func lastLine(s string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if t := strings.TrimSpace(lines[i]); t != "" {
			return t
		}
	}
	return ""
}

// minimalPath 给子进程一个最小 PATH（找 node 自身就够；Node 解析依赖由
// 它自己的安装目录处理）。
func minimalPath() string {
	return "/usr/local/bin:/usr/bin:/bin"
}
