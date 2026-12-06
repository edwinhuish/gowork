// Package scheduler 提供进程内注册式定时任务调度（移植自 GoodJob 的 setInterval 调度器）。
//
// 语义：
//   - 防重入：同一任务上一轮还没跑完时，到点不并发再跑（跳过本轮），等价于 Node 侧
//     的 busy 布尔守卫（如 server-core.ts 的 reminderRuleSchedulerBusy）；
//   - 失败重试：单轮执行按 Retries 次数做立即重试，每次重试间隔按 Backoff 线性递增，
//     全部重试耗尽才记 Error 并等下一轮；任务内部错误不终结调度循环；
//   - panic 恢复：任务函数 panic 被恢复并按失败计，调度循环与进程不受影响；
//   - 停止：Stop 取消运行上下文并等待全部在跑的执行结束。
//
// 任务函数拿到的 ctx 在 Stop 后会被取消，长活任务应检查 ctx.Done。
package scheduler

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"
)

// Task 是一个被注册的定时任务。
type Task struct {
	// Name 用于日志，注册后不可重复。
	Name string
	// Interval 是触发间隔，必须 > 0。
	Interval time.Duration
	// Retries 是单轮失败后的额外重试次数（0 = 失败即放弃本轮）。
	Retries int
	// Backoff 是重试基础间隔：第 n 次重试前等待 Backoff * n。0 表示立即重试。
	Backoff time.Duration
	// Run 是任务体。返回错误视为本轮失败（触发重试）；panic 同样视为失败并被恢复。
	Run func(ctx context.Context) error
}

// taskRunner 持有一个任务的运行时状态（防重入标志 + 原始定义）。
type taskRunner struct {
	def     Task
	running atomic.Bool
}

// Scheduler 管理一组注册任务。零值不可用，用 New 构造。
type Scheduler struct {
	log     *slog.Logger
	mu      sync.Mutex
	runners []*taskRunner
	started bool

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	// stopped 在 Stop 后置真：保证 Stop 调用之后不再启动任何新的一轮
	//（仅 cancel ctx 不够——ctx.Done 与 ticker.C 同时就绪时 select 是随机的）。
	stopped bool
}

// New 构造调度器。log 为 nil 时使用 slog.Default()。
func New(log *slog.Logger) *Scheduler {
	if log == nil {
		log = slog.Default()
	}
	return &Scheduler{log: log}
}

// Register 注册任务；Start 之后注册无效（返回 false）。同名校验交给调用方，
// 调度器按注册顺序逐个启动，Name 只出现在日志里。
func (s *Scheduler) Register(t Task) bool {
	if t.Interval <= 0 {
		panic(fmt.Sprintf("scheduler: 任务 %q 的 Interval 必须大于 0", t.Name))
	}
	if t.Run == nil {
		panic(fmt.Sprintf("scheduler: 任务 %q 缺少 Run", t.Name))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started {
		return false
	}
	s.runners = append(s.runners, &taskRunner{def: t})
	return true
}

// Start 为每个已注册任务启动一个循环 goroutine。重复调用是空操作。
func (s *Scheduler) Start() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started {
		return
	}
	s.started = true
	s.ctx, s.cancel = context.WithCancel(context.Background())
	for _, r := range s.runners {
		s.wg.Add(1)
		go s.loop(s.ctx, r)
	}
	s.log.Info("定时任务调度器已启动", "tasks", len(s.runners))
}

// Stop 取消运行上下文并等待所有在跑的执行结束。重复调用是空操作。
func (s *Scheduler) Stop() {
	s.mu.Lock()
	cancel := s.cancel
	s.stopped = true
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.wg.Wait()
}

// canRun 报告此刻是否允许开始新的一轮：调度器未 Stop 且任务未被上一轮占用。
// 防重入与停止检查在同一把锁下完成，保证「Stop 返回后绝无新一轮在跑」。
func (s *Scheduler) canRun(r *taskRunner) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped || r.running.Load() {
		return false
	}
	r.running.Store(true)
	return true
}

// IsRunning 报告指定名称的任务当前是否有一轮在执行（供测试与观测使用）。
func (s *Scheduler) IsRunning(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.runners {
		if r.def.Name == name {
			return r.running.Load()
		}
	}
	return false
}

// loop 是单个任务的触发循环：到点就尝试执行，防重入由 running 标志保证。
func (s *Scheduler) loop(ctx context.Context, r *taskRunner) {
	defer s.wg.Done()
	ticker := time.NewTicker(r.def.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		// 防重入：上一轮还没结束就直接跳过本轮，不排队、不并发；Stop 后同样不再开新一轮。
		if !s.canRun(r) {
			if ctx.Err() == nil {
				s.log.Warn("定时任务上一轮尚未结束，跳过本轮", "task", r.def.Name)
			}
			continue
		}
		s.runOnce(ctx, r)
		r.running.Store(false)
	}
}

// runOnce 执行一轮：panic 恢复 + 失败重试（Backoff * n 的间隔），全部耗尽记 Error。
func (s *Scheduler) runOnce(ctx context.Context, r *taskRunner) {
	for attempt := 0; ; attempt++ {
		err := s.invoke(ctx, r)
		if err == nil {
			if attempt > 0 {
				s.log.Info("定时任务重试成功", "task", r.def.Name, "attempt", attempt)
			}
			return
		}
		if ctx.Err() != nil {
			return
		}
		if attempt >= r.def.Retries {
			s.log.Error("定时任务执行失败，等待下一轮", "task", r.def.Name,
				"attempts", attempt+1, "err", err)
			return
		}
		wait := time.Duration(attempt+1) * r.def.Backoff
		s.log.Warn("定时任务执行失败，准备重试", "task", r.def.Name,
			"attempt", attempt+1, "wait", wait, "err", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// invoke 调用任务体并恢复 panic；panic 转成 error 走重试/记日志通道。
func (s *Scheduler) invoke(ctx context.Context, r *taskRunner) (err error) {
	defer func() {
		if rec := recover(); rec != nil {
			err = fmt.Errorf("panic: %v", rec)
			s.log.Error("定时任务发生 panic", "task", r.def.Name,
				"panic", rec, "stack", string(debug.Stack()))
		}
	}()
	return r.def.Run(ctx)
}
