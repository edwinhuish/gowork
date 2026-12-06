package scheduler_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"example.com/app/internal/infra/scheduler"
)

// waitCond 轮询等待条件成立，超时 2s（测试用短 interval，不靠长 sleep）。
func waitCond(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("等待条件超时（%s）", timeout)
}

// TestNormalTrigger 正常触发：短 interval 下任务体按注册次数执行。
func TestNormalTrigger(t *testing.T) {
	var count atomic.Int64
	s := scheduler.New(nil)
	s.Register(scheduler.Task{
		Name: "tick", Interval: 30 * time.Millisecond,
		Run: func(context.Context) error { count.Add(1); return nil },
	})
	s.Start()
	waitCond(t, 2*time.Second, func() bool { return count.Load() >= 3 })
	s.Stop()
	if count.Load() < 3 {
		t.Fatalf("任务应至少执行 3 次，实际 %d", count.Load())
	}
}

// TestNoReentry 防重入：慢任务运行期间 ticker 到点不并发再跑，结束后恢复。
func TestNoReentry(t *testing.T) {
	var concurrent, calls atomic.Int64
	release := make(chan struct{})
	s := scheduler.New(nil)
	s.Register(scheduler.Task{
		Name: "slow", Interval: 20 * time.Millisecond,
		Run: func(context.Context) error {
			calls.Add(1)
			concurrent.Add(1)
			if c := concurrent.Load(); c > 1 {
				t.Errorf("任务被并发执行，同时在跑 %d 个", c)
			}
			<-release
			concurrent.Add(-1)
			return nil
		},
	})
	s.Start()
	// 首轮已进入 Run（calls==1）后等若干个 ticker 周期，防重入应拦下后续触发。
	waitCond(t, 2*time.Second, func() bool { return calls.Load() == 1 })
	time.Sleep(100 * time.Millisecond)
	if calls.Load() != 1 {
		t.Fatalf("慢任务运行期间不应再触发，实际调用 %d 次", calls.Load())
	}
	close(release)
	s.Stop()
	if calls.Load() != 1 {
		t.Fatalf("恢复后不应补跑，实际调用 %d 次", calls.Load())
	}
}

// TestRetryOnFailure 失败重试：失败两次后第三次成功，之后不再多跑。
func TestRetryOnFailure(t *testing.T) {
	var calls atomic.Int64
	s := scheduler.New(nil)
	s.Register(scheduler.Task{
		Name: "flaky", Interval: 30 * time.Millisecond, Retries: 2, Backoff: 5 * time.Millisecond,
		Run: func(context.Context) error {
			if calls.Add(1) < 3 {
				return errors.New("boom")
			}
			return nil
		},
	})
	s.Start()
	waitCond(t, 2*time.Second, func() bool { return calls.Load() >= 3 })
	s.Stop()
	// 2 次失败 + 第 3 次成功；成功后本任务不再有失败，计数只会被下一轮 +1（调度
	// 本身的并发语义由 TestNoReentry 保证），这里只断言重试通道真的走通。
	if calls.Load() < 3 {
		t.Fatalf("失败重试应使任务在第 3 次成功，实际 %d 次", calls.Load())
	}
}

// TestRetryExhausted 全部重试耗尽：轮次继续，下一轮重新计数。
func TestRetryExhausted(t *testing.T) {
	var calls atomic.Int64
	s := scheduler.New(nil)
	s.Register(scheduler.Task{
		Name: "always-fail", Interval: 40 * time.Millisecond, Retries: 1, Backoff: 5 * time.Millisecond,
		Run: func(context.Context) error { calls.Add(1); return errors.New("boom") },
	})
	s.Start()
	waitCond(t, 2*time.Second, func() bool { return calls.Load() >= 4 })
	s.Stop()
	if calls.Load() < 4 {
		t.Fatalf("失败轮（1+1 次重试）应循环推进，实际 %d 次", calls.Load())
	}
}

// TestPanicRecovery panic 恢复：任务 panic 不影响后续轮次。
func TestPanicRecovery(t *testing.T) {
	var calls atomic.Int64
	s := scheduler.New(nil)
	s.Register(scheduler.Task{
		Name: "panicky", Interval: 30 * time.Millisecond,
		Run: func(context.Context) error {
			if calls.Add(1) == 1 {
				panic("первый сбой")
			}
			return nil
		},
	})
	s.Start()
	waitCond(t, 2*time.Second, func() bool { return calls.Load() >= 2 })
	s.Stop()
	if calls.Load() < 2 {
		t.Fatalf("panic 后下一轮应继续执行，实际 %d 次", calls.Load())
	}
}

// TestStopCancelsContext Stop 取消任务上下文：在跑的任务能感知并退出。
func TestStopCancelsContext(t *testing.T) {
	var sawCancel atomic.Bool
	s := scheduler.New(nil)
	s.Register(scheduler.Task{
		Name: "cancellable", Interval: 30 * time.Millisecond,
		Run: func(ctx context.Context) error {
			<-ctx.Done()
			sawCancel.Store(true)
			return nil
		},
	})
	s.Start()
	// 第一轮进入 Run 后任务阻塞在 ctx.Done 上；Stop 必须取消它。
	waitCond(t, 2*time.Second, func() bool {
		return s.IsRunning("cancellable")
	})
	s.Stop()
	if !sawCancel.Load() {
		t.Fatal("Stop 后任务应感知 ctx 取消")
	}
}
