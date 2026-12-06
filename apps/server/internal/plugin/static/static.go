// Package static 服务插件的 public/ 静态目录。
//
// 校验（plugins.md 第 7 节）与拒绝规则：
//   - 路径包含判定：段式包含，不是字符串前缀；..、绝对路径、越出 public/ 一律拒绝；
//   - public/ 与保留段重名时 public/ 输给代码路由；
//   - 单文件 8MB、文件数 512、合计 32MB，超限拒绝加载（不静默截断）；
//   - 校验时机在加载（verify）阶段，不是请求阶段——同一个包运行期不变；
//   - ZIP 摘要防篡改由 host 层负责，这里只做目录扫描。
package static

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Limits 是 public/ 的配额。文件名集合在加载期固化，运行期只查这份快照。
type Limits struct {
	MaxFileSize  int64
	MaxFiles     int
	MaxTotalSize int64
}

// DefaultLimits 返回文档规定的默认配额。
func DefaultLimits() Limits {
	return Limits{MaxFileSize: 8 << 20, MaxFiles: 512, MaxTotalSize: 32 << 20}
}

// Snapshot 是加载期固化的 public/ 清单（相对 public/ 的斜杠路径 → 大小）。
// 运行期按这份快照决定是否放行请求，目录里后续新增的文件不生效。
type Snapshot struct {
	root      string
	Files     map[string]int64
	TotalSize int64
}

// Scan 扫描插件包的 public/ 目录并做配额校验。
// publicDir 是包内相对路径（当前恒为 "public"）。
func Scan(root, publicDir string) (*Snapshot, error) {
	abs := filepath.Join(root, filepath.FromSlash(publicDir))
	snap := &Snapshot{root: abs, Files: map[string]int64{}}
	var total int64
	count := 0
	err := filepath.WalkDir(abs, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(abs, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		// Windows 分隔符已在 ToSlash 归一；这里再防一次不干净输入。
		if strings.HasPrefix(rel, "/") || strings.Contains(rel, "..") {
			return fmt.Errorf("public/ 内出现非法路径 %q", rel)
		}
		lim := DefaultLimits()
		if info.Size() > lim.MaxFileSize {
			return fmt.Errorf("public/%s 超过单文件 8MB 上限", rel)
		}
		count++
		if count > lim.MaxFiles {
			return fmt.Errorf("public/ 超过 512 个文件上限")
		}
		total += info.Size()
		if total > lim.MaxTotalSize {
			return fmt.Errorf("public/ 超过合计 32MB 上限")
		}
		snap.Files[rel] = info.Size()
		return nil
	})
	if err != nil {
		if os.IsNotExist(err) {
			return &Snapshot{Files: map[string]int64{}}, nil
		}
		return nil, fmt.Errorf("扫描 public/: %w", err)
	}
	snap.TotalSize = total
	return snap, nil
}

// Resolve 把请求路径映射到磁盘文件；不在快照里的一律拒绝。
// name 已由路由层剥掉前导斜杠。
func (s *Snapshot) Resolve(name string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("空路径")
	}
	name = strings.TrimPrefix(name, "/")
	clean := filepath.ToSlash(filepath.Clean(name))
	if strings.HasPrefix(clean, "../") || clean == ".." || filepath.IsAbs(name) {
		return "", fmt.Errorf("路径 %q 越出 public/", name)
	}
	if _, ok := s.Files[clean]; !ok {
		return "", os.ErrNotExist
	}
	return filepath.Join(s.root, filepath.FromSlash(clean)), nil
}

// SortedNames 返回快照里的文件名（测试与调试用）。
func (s *Snapshot) SortedNames() []string {
	names := make([]string, 0, len(s.Files))
	for n := range s.Files {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}
