package logic

import (
	"context"
	"sync"

	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
)

// RunRegistry 本进程运行登记表：本地命中直接取消，未命中经 AbortSignal 广播
type RunRegistry struct {
	mu      sync.Mutex
	cancels map[string]context.CancelFunc
	signal  adapter.AbortSignal
}

// NewRunRegistry 构造运行登记表
func NewRunRegistry(signal adapter.AbortSignal) *RunRegistry {
	return &RunRegistry{
		cancels: make(map[string]context.CancelFunc),
		signal:  signal,
	}
}

// Register 登记本轮取消函数
func (r *RunRegistry) Register(runId string, cancel context.CancelFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cancels[runId] = cancel
}

// Unregister 注销本轮取消函数
func (r *RunRegistry) Unregister(runId string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.cancels, runId)
}

// Abort 本地命中直接取消；未命中经 AbortSignal 发布，发布失败只记日志
func (r *RunRegistry) Abort(ctx context.Context, runId string) {
	if cancel, ok := r.lookupLocal(runId); ok {
		cancel()
		return
	}
	if err := r.signal.Publish(ctx, runId); err != nil {
		logx.Errorf("发布中止信号失败 runId=%s: %v", runId, err)
	}
}

// Subscribe 阻塞式订阅跨实例中止信号，回调只取消本地登记，避免再次发布
func (r *RunRegistry) Subscribe(ctx context.Context) error {
	return r.signal.Subscribe(ctx, r.cancelLocal)
}

// cancelLocal 只查表取消本地登记的运行，不再向外发布
func (r *RunRegistry) cancelLocal(runId string) {
	if cancel, ok := r.lookupLocal(runId); ok {
		cancel()
	}
}

// lookupLocal 在锁内查表取取消函数，调用方在锁外执行
func (r *RunRegistry) lookupLocal(runId string) (context.CancelFunc, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cancel, ok := r.cancels[runId]
	return cancel, ok
}
