// Package sandbox 是插件体系最底层的纯判断：权限串、路径包含、配额。
//
// 不 import 其他子包。判定规则见 plugins.md 第 7 / 9 节；没有数据库权限这一类。
package sandbox

import (
	"path/filepath"
	"strings"
)

// 配额（超限拒绝加载，不静默截断）：单文件 8MB、文件数 512、public/ 合计 32MB。
const (
	MaxPublicFileSize  = 8 << 20
	MaxPublicFiles     = 512
	MaxPublicTotalSize = 32 << 20
	// MaxPayload 是过桥 payload 的上限（plugins.md 第 6 节）。
	MaxPayload = 1 << 20
)

// Knows 报告权限串是否属于已知的词汇。
//
// 未知权限串由调用方记 warn-only，不授权也不拒绝加载。
func Knows(perm string) bool {
	kind, _, _ := splitPerm(perm)
	switch kind {
	case "net", "fs", "cache", "job", "action", "secrets", "secret":
		return true
	}
	return false
}

// splitPerm 把权限串拆成 (类别, 剩余部分)。空权限串返回空类别。
func splitPerm(perm string) (kind, rest string, ok bool) {
	i := strings.Index(perm, ":")
	if i <= 0 {
		if perm != "" {
			return perm, "", true
		}
		return "", "", false
	}
	return perm[:i], perm[i+1:], true
}

// AllowsNetHost 判定 net:http / net:http:<host> 是否覆盖目标主机。
//
// 前缀匹配按段边界：net:http:api.example.com 不覆盖 api.example.com.evil.test。
// host 为空表示请求没有主机（不该发生，保守拒绝）。
func AllowsNetHost(perms []string, host string) bool {
	if host == "" {
		return false
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for _, p := range perms {
		kind, rest, _ := splitPerm(p)
		if kind != "net" {
			continue
		}
		sub := strings.SplitN(rest, ":", 2)
		switch {
		case sub[0] == "http" && len(sub) == 1:
			return true
		case sub[0] == "http" && len(sub) == 2:
			if host == sub[1] || strings.HasSuffix(host, "."+sub[1]) {
				return true
			}
		}
	}
	return false
}

// AllowsTLSInsecure 判定 net:tls:insecure 是否声明。
func AllowsTLSInsecure(perms []string) bool {
	for _, p := range perms {
		kind, rest, _ := splitPerm(p)
		if kind == "net" && rest == "tls:insecure" {
			return true
		}
	}
	return false
}

// AllowsPath 判定 fs:read:<dir> / fs:write:<dir> 是否覆盖 target。
//
// 路径先规范化再判包含；不含包内 public/——public/ 由宿主直接提供，不经过插件代码。
// wantWrite 区分读与写权限。
func AllowsPath(perms []string, target string, wantWrite bool) bool {
	clean := filepath.Clean(target)
	if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return false
	}
	if clean == "public" || strings.HasPrefix(clean, "public"+string(filepath.Separator)) {
		return false
	}
	verb := "read"
	if wantWrite {
		verb = "write"
	}
	for _, p := range perms {
		kind, rest, _ := splitPerm(p)
		if kind != "fs" {
			continue
		}
		sub := strings.SplitN(rest, ":", 2)
		if len(sub) != 2 || sub[0] != verb {
			continue
		}
		dir := filepath.Clean(sub[1])
		if dir == "." {
			return true
		}
		if clean == dir || strings.HasPrefix(clean, dir+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// AllowsCall 判定 action:call:<action 或前缀> 是否覆盖 name。
//
// 前缀匹配按段边界（前缀是「段.」结尾）。
func AllowsCall(perms []string, name string) bool {
	for _, p := range perms {
		kind, rest, _ := splitPerm(p)
		if kind != "action" {
			continue
		}
		sub := strings.SplitN(rest, ":", 2)
		if len(sub) != 2 || sub[0] != "call" {
			continue
		}
		if sub[1] == name || strings.HasPrefix(name, sub[1]+".") {
			return true
		}
	}
	return false
}

// SecretKeys 返回 secrets:<key> 声明的密钥清单。
func SecretKeys(perms []string) []string {
	var out []string
	for _, p := range perms {
		kind, rest, _ := splitPerm(p)
		if kind == "secrets" && rest != "" {
			out = append(out, rest)
		}
	}
	return out
}

// AllowsSecret 判定 secret:<key> 是否精确声明了目标 key（逐 key 授权，无通配：
// secret:twilio 不覆盖 secret:twilio_auth_token）。
//
// 与旧词汇 secrets:<key>（复数，SecretKeys）是两套东西：单数 secret 是能力目录
// secret.get 的参数化权限形态，声明粒度落到每个密钥。
func AllowsSecret(perms []string, key string) bool {
	if key == "" {
		return false
	}
	for _, p := range perms {
		kind, rest, _ := splitPerm(p)
		if kind == "secret" && rest == key {
			return true
		}
	}
	return false
}
