package logic

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
)

// fakeAbortSignal 记录发布次数与收到的 runId，可在订阅时立即回调指定 runId
type fakeAbortSignal struct {
	mu             sync.Mutex
	published      []string
	publishErr     error
	subscribeRunId string
}

var _ adapter.AbortSignal = (*fakeAbortSignal)(nil)

// Publish 记录本次发布的 runId 并按配置返回错误
func (f *fakeAbortSignal) Publish(ctx context.Context, runId string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.published = append(f.published, runId)
	return f.publishErr
}

// Subscribe 记录订阅发生；配置了 runId 时立即回调，模拟跨实例收到中止信号
func (f *fakeAbortSignal) Subscribe(ctx context.Context, onAbort func(runId string)) error {
	f.mu.Lock()
	runId := f.subscribeRunId
	f.mu.Unlock()
	if runId != "" {
		onAbort(runId)
	}
	return nil
}

// publishCount 返回已发布的次数
func (f *fakeAbortSignal) publishCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.published)
}

// publishTargets 返回已发布的目标 runId 列表
func (f *fakeAbortSignal) publishTargets() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.published...)
}

// TestRunRegistryAbortLocalHit 本地命中时不发布，只取消本地运行
func TestRunRegistryAbortLocalHit(t *testing.T) {
	signal := &fakeAbortSignal{}
	registry := NewRunRegistry(signal)
	cancelled := 0
	registry.Register("run-1", func() { cancelled++ })

	registry.Abort(context.Background(), "run-1")

	if cancelled != 1 {
		t.Errorf("取消函数调用次数 = %d，期望 1", cancelled)
	}
	if n := signal.publishCount(); n != 0 {
		t.Errorf("Publish 次数 = %d，期望 0", n)
	}
}

// TestRunRegistryAbortMissPublish 本地未命中时把同一 runId 发布出去
func TestRunRegistryAbortMissPublish(t *testing.T) {
	signal := &fakeAbortSignal{}
	registry := NewRunRegistry(signal)

	registry.Abort(context.Background(), "run-2")

	targets := signal.publishTargets()
	if len(targets) != 1 || targets[0] != "run-2" {
		t.Errorf("Publish 目标 = %v，期望 [run-2]", targets)
	}
}

// TestRunRegistryAbortPublishError 发布失败不 panic、不中断，仅记录日志
func TestRunRegistryAbortPublishError(t *testing.T) {
	signal := &fakeAbortSignal{publishErr: errors.New("redis 不可用")}
	registry := NewRunRegistry(signal)

	func() {
		defer func() {
			if v := recover(); v != nil {
				t.Fatalf("Abort 不应 panic，实际 %v", v)
			}
		}()
		registry.Abort(context.Background(), "run-3")
	}()

	if n := signal.publishCount(); n != 1 {
		t.Errorf("Publish 次数 = %d，期望 1", n)
	}
}

// TestRunRegistryAbortAfterUnregister 注销后本地不再命中，改走发布
func TestRunRegistryAbortAfterUnregister(t *testing.T) {
	signal := &fakeAbortSignal{}
	registry := NewRunRegistry(signal)
	cancelled := 0
	registry.Register("run-4", func() { cancelled++ })
	registry.Unregister("run-4")

	registry.Abort(context.Background(), "run-4")

	if cancelled != 0 {
		t.Errorf("取消函数调用次数 = %d，期望 0", cancelled)
	}
	targets := signal.publishTargets()
	if len(targets) != 1 || targets[0] != "run-4" {
		t.Errorf("Publish 目标 = %v，期望 [run-4]", targets)
	}
}

// TestRunRegistrySubscribeCancelLocal 订阅收到的 runId 转为本地取消，且不再发布
func TestRunRegistrySubscribeCancelLocal(t *testing.T) {
	signal := &fakeAbortSignal{subscribeRunId: "run-5"}
	registry := NewRunRegistry(signal)

	cancelled := 0
	registry.Register("run-5", func() { cancelled++ })

	if err := registry.Subscribe(context.Background()); err != nil {
		t.Fatalf("Subscribe 返回错误 %v", err)
	}

	if cancelled != 1 {
		t.Errorf("取消函数调用次数 = %d，期望 1", cancelled)
	}
	if n := signal.publishCount(); n != 0 {
		t.Errorf("Publish 次数 = %d，期望 0（回调不应再次发布）", n)
	}
}
