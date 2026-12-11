// Package quickjs 是 internal/plugin/engine 的 QuickJS 实现（唯一实现）。
// 引擎类型（*qjs.VM 等）不得越过 engine 包边界（plugins.md 第 3 / 8.1 节）。
//
// console / 计时器桩 / __plugin.call / onStart-onStop
// 查找链 / 响应帧 norm 表达式全部复用 engine 包里的同一份字符串规格；
// 差异点见各方法注释（微任务泵、内存上限、值导出路径）。
package quickjs

import (
	"errors"
	"fmt"
	"sync"

	qjs "modernc.org/quickjs"

	"example.com/app/internal/plugin/engine"
)

// Engine 是 QuickJS 实现。cacheDir 是字节码缓存目录（空 = 禁用，见 bytecode.go）；
// 零值可用。
type Engine struct {
	cacheDir string
}

// init 把 quickjs 实现注册进 engine 工厂表（engine.New() 经注册表取实现）。
func init() { engine.Register("quickjs", func() engine.Engine { return &Engine{} }) }

// New 返回 quickjs 实现的 engine.Engine。
func New() engine.Engine { return &Engine{} }

// Name 供日志字段 engine 使用。
func (Engine) Name() string { return "quickjs" }

// exceptionError 把 lib 层异常文案包成可判定的 error（loose 判定比对用）。
func exceptionError(msg string) error { return errors.New(msg) }

// qjsProgram 被替换为 engineProgram（见 bytecode.go）；下面是兼容别名。
type qjsProgram = engineProgram

type qjsVM struct {
	vm   *qjs.VM
	prog *engineProgram
}

func (qjsVM) IsVM() {}

// Compile 编译 bundle。语法错误延迟到 RunVM（Eval）时报——即「初始化执行失败」
// 分支（engine_test 的坏 bundle 用例在 RunVM 路径覆盖）。
// 编译成功路径优先走磁盘字节码缓存（bytecode.go），缓存命中 / 落盘失败都
// 不改变装载结果。
func (e *Engine) Compile(name string, src []byte) (engine.Program, error) {
	return e.compileCached(name, src)
}

// NewVM 新建执行体。SetEvalTimeout 关掉 wrapper 的内建 eval 超时（0 = 禁用）：
// 超时由 engine 层的 wall-clock + Interrupt 控制，避免双重超时语义打架。
func (Engine) NewVM(p engine.Program) (engine.VM, error) {
	g, ok := p.(engineProgram)
	if !ok {
		return nil, errors.New("engine: Program 类型不匹配")
	}
	vm, err := qjs.NewVM()
	if err != nil {
		return nil, fmt.Errorf("engine: 新建 VM 失败: %w", err)
	}
	if err := vm.SetEvalTimeout(0); err != nil {
		vm.Close()
		return nil, fmt.Errorf("engine: 配置超时失败: %w", err)
	}
	return qjsVM{vm: vm, prog: &g}, nil
}

// RunVM 在 VM 上执行 bundle（注入完成后调用）。
func (Engine) RunVM(vm engine.VM) error {
	g, ok := vm.(qjsVM)
	if !ok {
		return errors.New("engine: VM 类型不匹配")
	}
	if g.prog == nil {
		return errors.New("engine: Program 类型不匹配")
	}
	// 优先字节码执行；失败（损坏 / 版本不符逃过缓存校验等）回退源码 Eval，
	// 装载结果不受缓存质量影响。
	if g.prog.bytecode != nil {
		if _, err := g.vm.EvalBytecode(g.prog.bytecode); err == nil {
			return nil
		} else if !g.prog.fromCache {
			// 本进程刚编译的字节码还跑不了 = 引擎侧异常，源码兜底也走一遍。
			if _, err2 := g.vm.Eval(g.prog.src, qjs.EvalGlobal); err2 == nil {
				return nil
			}
			return fmt.Errorf("engine: 初始化执行失败: %w", err)
		}
	}
	if _, err := g.vm.Eval(g.prog.src, qjs.EvalGlobal); err != nil {
		return fmt.Errorf("engine: 初始化执行失败: %w", err)
	}
	return nil
}

// Interrupt 中断执行体当前调用，用于超时。
func (Engine) Interrupt(vm engine.VM) {
	g, ok := vm.(qjsVM)
	if !ok {
		return
	}
	g.vm.Interrupt()
}

// ClearInterrupt 清除中断标记：quickjs 的中断闸门在 wrapper 内每次 eval 前
// configureInterrupt 复位（见 wrapper VM.configureInterrupt），无需额外处理；
// 方法留位对齐 impl 接口。
func (Engine) ClearInterrupt(engine.VM) {}

// Close 销毁执行体（释放 QuickJS runtime 与所有注册的 Go 桥函数）。
func (Engine) Close(vm engine.VM) {
	g, ok := vm.(qjsVM)
	if !ok {
		return
	}
	_ = g.vm.Close()
}

// SetMemoryLimit 设置堆内存硬上限（真正生效；wrapper 内部对过小值钳到 128KB）。
func (Engine) SetMemoryLimit(vm engine.VM, limit int64) error {
	g, ok := vm.(qjsVM)
	if !ok {
		return errors.New("engine: VM 类型不匹配")
	}
	if limit < 0 {
		return errors.New("engine: 内存上限必须为非负值")
	}
	g.vm.SetMemoryLimit(uintptr(limit))
	return nil
}

// evalLock 防止并发求值踩 QuickJS 单线程运行时（Runtime.Invoke 已有一把锁，
// 这里是引擎级兜底）。
var evalLock sync.Mutex

func lockEval()   { evalLock.Lock() }
func unlockEval() { evalLock.Unlock() }

// 接口断言：Engine 接口漂移在编译期报错。
var _ engine.Engine = &Engine{}
