// Package filestorage 文件中心的磁盘布局与分片落盘（TODO D3）。
//
// 存储目录（Go 侧重写后的更简布局，与 Node 的
// files/yyyy/mm/<key> + uploads/<sessionId>/<index>.chunk 两层树不同，
// 差异登记在 docs/contracts/api.md 8d 节）：
//
//	<root>/objects/<前2位>/<剩余58位>   完整文件，内容寻址（sha256 命名，天然去重目录）
//	<root>/chunks/<sessionId>/<index>   进行中会话的分片
package filestorage

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Store 是根目录下的一个文件存储实例。
type Store struct{ root string }

// New 打开（必要时创建）一个以 root 为根的存储。
func New(root string) (*Store, error) {
	s := &Store{root: root}
	for _, dir := range []string{"objects", "chunks"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// Root 返回存储根目录（测试用）。
func (s *Store) Root() string { return s.root }

func objectPath(sha256Hex string) string {
	return filepath.Join("objects", sha256Hex[:2], sha256Hex[2:])
}

// Put 从 r 读入完整文件并落盘，返回内容的 sha256 十六进制与字节数。
// 同内容重复写入走临时文件 + rename，天然幂等。
func (s *Store) Put(r io.Reader) (string, int64, error) {
	hash := sha256.New()
	tmp, err := os.CreateTemp(filepath.Join(s.root, "objects"), "put-*")
	if err != nil {
		return "", 0, err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // rename 成功后 Remove 落空，无害

	size, err := io.Copy(io.MultiWriter(tmp, hash), r)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", 0, err
	}
	sum := hex.EncodeToString(hash.Sum(nil))
	dst := filepath.Join(s.root, objectPath(sum))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", 0, err
	}
	if err := os.Rename(tmpName, dst); err != nil {
		return "", 0, err
	}
	return sum, size, nil
}

// PutChunk 把一个分片写到会话目录下（覆盖写，序号为文件名）。
func (s *Store) PutChunk(sessionID string, index int, r io.Reader) error {
	dir := filepath.Join(s.root, "chunks", sessionID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, fmt.Sprintf("%06d.part-*", index))
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err = io.Copy(tmp, r); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, filepath.Join(dir, fmt.Sprintf("%06d", index)))
}

// Assemble 把会话分片按序拼接写入 objects，返回 sha256 与字节数，并清理分片目录。
// 缺片时报错且不清目录，调用方据此拒绝 complete。
func (s *Store) Assemble(sessionID string, total int) (string, int64, error) {
	dir := filepath.Join(s.root, "chunks", sessionID)
	parts := make([]string, 0, total)
	for i := 0; i < total; i++ {
		p := filepath.Join(dir, fmt.Sprintf("%06d", i))
		if _, err := os.Stat(p); err != nil {
			return "", 0, fmt.Errorf("分片 %d 缺失: %w", i, err)
		}
		parts = append(parts, p)
	}
	hash := sha256.New()
	tmp, err := os.CreateTemp(filepath.Join(s.root, "objects"), "asm-*")
	if err != nil {
		return "", 0, err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	var size int64
	for _, p := range parts {
		f, err := os.Open(p)
		if err != nil {
			tmp.Close()
			return "", 0, err
		}
		n, err := io.Copy(io.MultiWriter(tmp, hash), f)
		f.Close()
		if err != nil {
			tmp.Close()
			return "", 0, err
		}
		size += n
	}
	if err = tmp.Close(); err != nil {
		return "", 0, err
	}
	sum := hex.EncodeToString(hash.Sum(nil))
	dst := filepath.Join(s.root, objectPath(sum))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", 0, err
	}
	if err := os.Rename(tmpName, dst); err != nil {
		return "", 0, err
	}
	if err := os.RemoveAll(dir); err != nil {
		return "", 0, err
	}
	return sum, size, nil
}

// HasChunks 返回会话目录里已落盘的分片序号（升序）。
func (s *Store) HasChunks(sessionID string) ([]int, error) {
	entries, err := os.ReadDir(filepath.Join(s.root, "chunks", sessionID))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []int
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || len(name) != 6 {
			continue
		}
		var i int
		if _, err := fmt.Sscanf(name, "%06d", &i); err == nil {
			out = append(out, i)
		}
	}
	sort.Ints(out)
	return out, nil
}

// DiscardChunks 删除会话的分片目录（complete / abort / 过期清理用）。
func (s *Store) DiscardChunks(sessionID string) error {
	err := os.RemoveAll(filepath.Join(s.root, "chunks", sessionID))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// RemoveObject 删除一个已存储对象（会话作废了同名内容等场景）。
func (s *Store) RemoveObject(sha256Hex string) error {
	if len(sha256Hex) != 64 || strings.ContainsRune(sha256Hex, '/') {
		return fmt.Errorf("非法 sha256")
	}
	err := os.Remove(filepath.Join(s.root, objectPath(sha256Hex)))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// ObjectPath 返回对象在磁盘上的绝对路径（下载端点直接 http.ServeContent）。
func (s *Store) ObjectPath(sha256Hex string) (string, error) {
	if len(sha256Hex) != 64 || strings.ContainsRune(sha256Hex, '/') {
		return "", fmt.Errorf("非法 sha256")
	}
	return filepath.Join(s.root, objectPath(sha256Hex)), nil
}
