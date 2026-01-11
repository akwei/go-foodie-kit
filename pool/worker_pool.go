package pool

import (
	"context"
	"errors"
	"go-foodie-kit/logger"
	"sync"
	"sync/atomic"
	"time"

	"github.com/panjf2000/ants/v2"
	"go.uber.org/zap"
)

var (
	// ErrPoolReleased 表示协程池已释放
	ErrPoolReleased = errors.New("worker pool has been released")
	// ErrInvalidSize 表示无效的池大小
	ErrInvalidSize = errors.New("invalid pool size, must be greater than 0")
	// ErrTaskNil 表示任务为 nil
	ErrTaskNil = errors.New("task cannot be nil")
)

// WorkerPool 封装 ants 协程池，提供统一的任务提交接口
// 线程安全，可以在多个 goroutine 中并发使用
type WorkerPool struct {
	pool     *ants.Pool
	wg       sync.WaitGroup
	released int32 // 原子操作标记是否已释放

	// 统计信息（使用原子操作保证线程安全）
	totalSubmitted int64 // 总提交任务数（包括失败的）
	totalCompleted int64 // 总完成任务数
	totalPanics    int64 // 总 panic 次数
	totalRejected  int64 // 总拒绝任务数（池已释放或提交失败）
}

// NewWorkerPool 创建协程池实例
// 基于 ants 库实现的高性能协程池，支持任务提交、统计、优雅关闭等功能
//
// 参数:
//   - size: 协程池大小（最大并发 goroutine 数量），必须大于 0
//     建议根据 CPU 核心数和任务类型设置，通常为 CPU 核心数的 2-4 倍
//
// 返回:
//   - *WorkerPool: 协程池实例，线程安全，可以在多个 goroutine 中并发使用
//   - error: 如果 size <= 0，返回 ErrInvalidSize 错误
//
// 特性:
//   - 阻塞模式：当池满时，提交任务会阻塞等待，直到有可用的 goroutine
//   - 预分配：预分配 goroutine，提高性能
//   - Panic 处理：自动捕获并记录任务执行中的 panic
//   - 统计信息：自动统计提交、完成、拒绝、panic 等指标
//
// 使用示例:
//   pool, err := NewWorkerPool(100)
//   if err != nil {
//       log.Fatal(err)
//   }
//   defer pool.Shutdown()
//
//   err = pool.Submit(func() {
//       // 执行任务
//   })
func NewWorkerPool(size int) (*WorkerPool, error) {
	if size <= 0 {
		return nil, ErrInvalidSize
	}

	wp := &WorkerPool{}

	pool, err := ants.NewPool(
		size,
		ants.WithNonblocking(false), // 阻塞模式，当池满时等待
		ants.WithPreAlloc(true),     // 预分配 goroutine，提高性能
		ants.WithPanicHandler(func(i interface{}) {
			atomic.AddInt64(&wp.totalPanics, 1)
			logger.Error("Worker panic", zap.Any("error", i))
		}),
	)
	if err != nil {
		return nil, err
	}

	wp.pool = pool
	return wp, nil
}

// isReleased 检查池是否已释放
func (w *WorkerPool) isReleased() bool {
	return atomic.LoadInt32(&w.released) == 1
}

// submitTask 内部方法，提交包装后的任务到协程池
// wrappedTask: 已经包装好的任务函数（包含统计计数和错误处理）
// 返回提交错误
func (w *WorkerPool) submitTask(wrappedTask func()) error {
	// 检查是否已释放
	if w.isReleased() {
		atomic.AddInt64(&w.totalRejected, 1)
		return ErrPoolReleased
	}

	// 先增加提交计数，如果提交失败再回滚
	atomic.AddInt64(&w.totalSubmitted, 1)

	err := w.pool.Submit(wrappedTask)

	// 如果提交失败（通常是因为池已释放），回滚计数并增加拒绝计数
	if err != nil {
		atomic.AddInt64(&w.totalSubmitted, -1)
		atomic.AddInt64(&w.totalRejected, 1)
		return err
	}

	return nil
}

// Submit 提交任务到协程池
// 如果池已释放，返回 ErrPoolReleased
// 如果任务为 nil，返回 ErrTaskNil
// 注意：此方法会阻塞直到任务被提交到池中（如果池满）
func (w *WorkerPool) Submit(task func()) error {
	if task == nil {
		return ErrTaskNil
	}

	// 包装任务，添加统计计数
	wrappedTask := func() {
		defer func() {
			atomic.AddInt64(&w.totalCompleted, 1)
		}()
		task()
	}

	return w.submitTask(wrappedTask)
}

// SubmitWithContext 使用上下文提交任务到协程池
// 如果上下文被取消，任务不会被提交，返回 context.Canceled
// 如果上下文超时，返回 context.DeadlineExceeded
// 注意：任务执行时也会检查上下文，如果上下文被取消，任务会提前返回
func (w *WorkerPool) SubmitWithContext(ctx context.Context, task func()) error {
	if task == nil {
		return ErrTaskNil
	}

	// 先检查上下文是否已取消
	select {
	case <-ctx.Done():
		atomic.AddInt64(&w.totalRejected, 1)
		return ctx.Err()
	default:
	}

	// 包装任务，添加统计计数和上下文检查
	wrappedTask := func() {
		defer func() {
			atomic.AddInt64(&w.totalCompleted, 1)
		}()

		// 在任务执行时检查上下文
		select {
		case <-ctx.Done():
			// 上下文已取消，任务提前返回
			return
		default:
			task()
		}
	}

	return w.submitTask(wrappedTask)
}

// SubmitWithTimeout 提交任务，带超时控制
// timeout: 超时时间，如果为 0 或负数，则无限等待
// 如果超时，返回 context.DeadlineExceeded 错误
func (w *WorkerPool) SubmitWithTimeout(task func(), timeout time.Duration) error {
	if timeout <= 0 {
		// 无限等待，等同于 Submit
		return w.Submit(task)
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return w.SubmitWithContext(ctx, task)
}

// SubmitWithWait 提交任务并等待任务完成
// 注意：此方法会阻塞直到任务完成，如果任务执行时间很长，可能会影响性能
// 如果 Submit 失败，WaitGroup 会被正确清理，不会泄漏
// 此方法只等待通过 SubmitWithWait 提交的任务，不等待通过 Submit 提交的任务
func (w *WorkerPool) SubmitWithWait(task func()) error {
	if task == nil {
		return ErrTaskNil
	}

	if w.isReleased() {
		atomic.AddInt64(&w.totalRejected, 1)
		return ErrPoolReleased
	}

	w.wg.Add(1)
	atomic.AddInt64(&w.totalSubmitted, 1)

	err := w.pool.Submit(func() {
		defer func() {
			atomic.AddInt64(&w.totalCompleted, 1)
			w.wg.Done()
		}()
		task()
	})

	// 如果提交失败，需要减少 WaitGroup 计数并回滚统计
	if err != nil {
		w.wg.Done()
		atomic.AddInt64(&w.totalSubmitted, -1)
		atomic.AddInt64(&w.totalRejected, 1)
	}

	return err
}

// Wait 等待所有通过 SubmitWithWait 提交的任务完成
// 注意：此方法只等待通过 SubmitWithWait 提交的任务，不等待通过 Submit 提交的任务
func (w *WorkerPool) Wait() {
	w.wg.Wait()
}

// WaitWithTimeout 等待所有任务完成，带超时控制
// timeout: 超时时间，必须大于 0
// 如果超时，返回 context.DeadlineExceeded 错误
// 注意：使用 context.WithTimeout 而不是 time.After，避免内存泄漏
func (w *WorkerPool) WaitWithTimeout(timeout time.Duration) error {
	if timeout <= 0 {
		return errors.New("timeout must be greater than 0")
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	done := make(chan struct{})
	go func() {
		w.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Release 释放协程池
// 释放后，不能再提交新任务，但已提交的任务会继续执行
// 可以安全地多次调用，不会重复释放
func (w *WorkerPool) Release() {
	if atomic.CompareAndSwapInt32(&w.released, 0, 1) {
		w.pool.Release()
	}
}

// Shutdown 优雅关闭协程池
// 等待所有通过 SubmitWithWait 提交的任务完成后再释放
// 注意：此方法会无限等待，如果任务执行时间很长，可能会阻塞
// 如果需要超时控制，请使用 ShutdownWithTimeout
func (w *WorkerPool) Shutdown() error {
	return w.ShutdownWithTimeout(0) // 0 表示无限等待
}

// ShutdownWithTimeout 优雅关闭协程池，带超时控制
// timeout: 超时时间，如果为 0 或负数，则无限等待
// 如果超时，会强制释放池并返回 context.DeadlineExceeded 错误
// 注意：此方法会先标记池为已释放状态，阻止新任务提交
func (w *WorkerPool) ShutdownWithTimeout(timeout time.Duration) error {
	// 标记为已释放，阻止新任务提交
	// 使用 CompareAndSwapInt32 确保只执行一次
	if !atomic.CompareAndSwapInt32(&w.released, 0, 1) {
		// 已经释放过了，直接返回
		return nil
	}

	if timeout > 0 {
		err := w.WaitWithTimeout(timeout)
		if err != nil {
			// 超时，强制释放
			w.pool.Release()
			return err
		}
		// 等待完成，正常释放
		w.pool.Release()
		return nil
	}

	// 无限等待
	w.Wait()
	w.pool.Release()
	return nil
}

// Running 返回当前正在运行的 goroutine 数量
// 即当前正在执行任务的 goroutine 数量
//
// 返回:
//   - int: 正在运行的 goroutine 数量
//     如果池已释放，返回 0
//
// 使用示例:
//   running := pool.Running()
//   fmt.Printf("Currently running: %d goroutines\n", running)
func (w *WorkerPool) Running() int {
	if w.isReleased() {
		return 0
	}
	return w.pool.Running()
}

// Free 返回可用的 goroutine 数量
// 即池中空闲的、可以立即执行任务的 goroutine 数量
//
// 返回:
//   - int: 可用的 goroutine 数量
//     如果池已释放，返回 0
//
// 使用示例:
//   free := pool.Free()
//   fmt.Printf("Available goroutines: %d\n", free)
func (w *WorkerPool) Free() int {
	if w.isReleased() {
		return 0
	}
	return w.pool.Free()
}

// Cap 返回协程池容量
// 即池的最大并发 goroutine 数量（创建时指定的 size）
//
// 返回:
//   - int: 协程池容量
//     如果池已释放，返回 0
//
// 使用示例:
//   capacity := pool.Cap()
//   fmt.Printf("Pool capacity: %d\n", capacity)
func (w *WorkerPool) Cap() int {
	if w.isReleased() {
		return 0
	}
	return w.pool.Cap()
}

// Waiting 返回等待执行的任务数量
// 即已提交但尚未开始执行的任务数量（因为池已满）
//
// 返回:
//   - int: 等待执行的任务数量
//     如果池已释放，返回 0
//
// 使用示例:
//   waiting := pool.Waiting()
//   if waiting > 0 {
//       fmt.Printf("Warning: %d tasks are waiting\n", waiting)
//   }
func (w *WorkerPool) Waiting() int {
	if w.isReleased() {
		return 0
	}
	return w.pool.Waiting()
}

// WorkerPoolStats 协程池统计信息
type WorkerPoolStats struct {
	Running        int   // 当前正在运行的 goroutine 数量
	Free           int   // 可用的 goroutine 数量
	Cap            int   // 协程池容量
	Waiting        int   // 等待执行的任务数量
	TotalSubmitted int64 // 总提交任务数（包括失败的）
	TotalCompleted int64 // 总完成任务数
	TotalPanics    int64 // 总 panic 次数
	TotalRejected  int64 // 总拒绝任务数（池已释放或提交失败）
	IsReleased     bool  // 是否已释放
}

// GetStats 获取协程池统计信息
// 返回的统计信息是线程安全的快照
func (w *WorkerPool) GetStats() WorkerPoolStats {
	return WorkerPoolStats{
		Running:        w.Running(),
		Free:           w.Free(),
		Cap:            w.Cap(),
		Waiting:        w.Waiting(),
		TotalSubmitted: atomic.LoadInt64(&w.totalSubmitted),
		TotalCompleted: atomic.LoadInt64(&w.totalCompleted),
		TotalPanics:    atomic.LoadInt64(&w.totalPanics),
		TotalRejected:  atomic.LoadInt64(&w.totalRejected),
		IsReleased:     w.isReleased(),
	}
}
