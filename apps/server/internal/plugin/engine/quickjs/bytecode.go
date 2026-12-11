// 字节码磁盘缓存（阶段 2）：bundle 源码 → QuickJS 字节码落盘复用。
//
// 缓存 key = sha256(bundle 源码) + quickjs.Version() + 引擎实现版本常量——内容
// hash 天然保证「只复用本机对同一份源码生成的字节码」；引擎版本进了 key，升级
// quickjs 或改动引擎桥接后旧缓存自动失效。缓存文件首行存字节码自身的 sha256，
// 读取时校验完整性：损坏 / 版本不符 / 读盘失败一律回退源码编译路径并重写缓存，
// 绝不因缓存问题拒绝装载。
//
// 只对 bundle 产物（Compile 入口）生效；manifest 求值自建一次性 VM 直跑源码
// （见 manifest/eval.go），不经过本文件，天然不缓存。字节码格式与 QuickJS 版本绑定
// （VM.Compile / EvalBytecode 文档），key 里的版本号即是防错载的闸门——额外地，
// RunVM 层对 EvalBytecode 失败也有源码回退（engine.go）。
package quickjs

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"

	qjs "modernc.org/quickjs"
)

// bytecodeImplVersion 是引擎桥接实现的自版本号：桥接层语义变化（注入面、
// 编译目标形态）时递增，强制旧缓存失效。
const bytecodeImplVersion = "qjs-bridge-v1"

// SetCacheDir 配置字节码缓存目录；空串 = 禁用缓存（纯源码编译路径）。
// 由宿主在装载前调用一次（目录挂在 runtime 产物目录下），之后只读。
func (e *Engine) SetCacheDir(dir string) { e.cacheDir = dir }

// cacheKey 由源码内容 + 引擎版本构造缓存文件名（不带扩展名）。
func cacheKey(src []byte) string {
	h := sha256.New()
	h.Write(src)
	h.Write([]byte("\x00" + qjs.Version() + "\x00" + bytecodeImplVersion))
	return hex.EncodeToString(h.Sum(nil))
}

// compileSrc 用一次性 VM 把源码编译成字节码（VM 用完即毁；Compile 阶段不
// 求值，语法错误由字节码编译失败返回，调用方决定回退策略）。
func compileSrc(src []byte) ([]byte, error) {
	vm, err := qjs.NewVM()
	if err != nil {
		return nil, fmt.Errorf("engine: 新建编译 VM 失败: %w", err)
	}
	defer func() { _ = vm.Close() }()
	code, err := vm.Compile(string(src), qjs.EvalGlobal)
	if err != nil {
		return nil, fmt.Errorf("engine: 字节码编译失败: %w", err)
	}
	return code, nil
}

// loadCachedBytecode 读取并校验缓存文件（首行 sha256 + 字节码）。任何一步
// 失败返回 false——调用方回退源码编译。
func loadCachedBytecode(dir, key string) ([]byte, bool) {
	raw, err := os.ReadFile(filepath.Join(dir, key+".jsc"))
	if err != nil || len(raw) < sha256.Size*2+1 || raw[sha256.Size*2] != '\n' {
		return nil, false
	}
	want, err := hex.DecodeString(string(raw[:sha256.Size*2]))
	if err != nil {
		return nil, false
	}
	code := raw[sha256.Size*2+1:]
	sum := sha256.Sum256(code)
	if sum != ([32]byte(want)) {
		return nil, false
	}
	return code, true
}

// storeBytecode 原子写入缓存文件（tmp + rename，避免并发装载读到半截文件）。
// 写失败只放弃缓存（返回 false），不影响装载。
func storeBytecode(dir, key string, code []byte) bool {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false
	}
	sum := sha256.Sum256(code)
	payload := append([]byte(hex.EncodeToString(sum[:])+"\n"), code...)
	tmp := filepath.Join(dir, key+".jsc.tmp")
	if err := os.WriteFile(tmp, payload, 0o644); err != nil {
		return false
	}
	return os.Rename(tmp, filepath.Join(dir, key+".jsc")) == nil
}

// removeCachedBytecode 删除确定损坏的缓存项（下次装载重写）。
func removeCachedBytecode(dir, key string) {
	_ = os.Remove(filepath.Join(dir, key+".jsc"))
}

// compileCached 是 Compile 的缓存编排：命中 → 字节码程序；未命中或缓存损坏 →
// 源码编译落盘；字节码编译失败（含语法错误）→ 退回纯源码程序，把错误延迟到
// RunVM 报——与缓存开启前的「初始化执行失败」语义完全一致。
func (e *Engine) compileCached(name string, src []byte) (engineProgram, error) {
	if len(src) == 0 {
		return engineProgram{}, fmt.Errorf("engine: 编译失败: 空 bundle (%s)", name)
	}
	srcCopy := string(src)
	if e.cacheDir == "" {
		return engineProgram{src: srcCopy}, nil
	}
	key := cacheKey(src)
	if code, ok := loadCachedBytecode(e.cacheDir, key); ok {
		return engineProgram{src: srcCopy, bytecode: code, fromCache: true}, nil
	}
	code, err := compileSrc(src)
	if err != nil {
		// 语法错误等编译期问题：交源码程序在 RunVM 报（保持既有错误口径）。
		return engineProgram{src: srcCopy}, nil
	}
	if storeBytecode(e.cacheDir, key, code) {
		return engineProgram{src: srcCopy, bytecode: code}, nil
	}
	return engineProgram{src: srcCopy}, nil
}

// engineProgram 是 quickjs 实现的编译产物：优先带字节码执行，src 是字节码
// 不可用时的源码兜底（含语法错误延迟上报的语义）。
type engineProgram struct {
	src       string
	bytecode  []byte // nil = 纯源码程序（缓存禁用 / 字节码编译失败）
	fromCache bool   // true = 字节码来自磁盘缓存（读取时已过 sha256 校验）
}

func (engineProgram) IsProgram() {}
