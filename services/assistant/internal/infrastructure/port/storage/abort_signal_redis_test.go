package storage

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

// newTestAbortSignal 构造基于 miniredis 的中止信号
func newTestAbortSignal(t *testing.T) (*RedisAbortSignal, *redis.Client) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return NewRedisAbortSignal(rdb), rdb
}

// waitAbort 等待回调在 2s 内返回，超时则判定失败
func waitAbort(t *testing.T, ch <-chan string) string {
	t.Helper()
	select {
	case got := <-ch:
		return got
	case <-time.After(2 * time.Second):
		t.Fatal("等待中止信号超时")
		return ""
	}
}

// TestAbortSignalPublishDispatch 验证发布后订阅端回调收到同一 runId
func TestAbortSignalPublishDispatch(t *testing.T) {
	signal, _ := newTestAbortSignal(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	aborted := make(chan string, 1)
	if err := signal.Subscribe(ctx, func(runId string) { aborted <- runId }); err != nil {
		t.Fatalf("Subscribe 失败: %v", err)
	}
	if err := signal.Publish(ctx, "run-1001"); err != nil {
		t.Fatalf("Publish 失败: %v", err)
	}

	if got := waitAbort(t, aborted); got != "run-1001" {
		t.Errorf("回调 runId 期望 run-1001，实际 %s", got)
	}
}

// TestAbortSignalEmptyPayloadFallback 验证空 payload 时按频道名后缀还原 runId
func TestAbortSignalEmptyPayloadFallback(t *testing.T) {
	signal, rdb := newTestAbortSignal(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	aborted := make(chan string, 1)
	if err := signal.Subscribe(ctx, func(runId string) { aborted <- runId }); err != nil {
		t.Fatalf("Subscribe 失败: %v", err)
	}
	if err := rdb.Publish(ctx, abortChannelPrefix+"run-2002", "").Err(); err != nil {
		t.Fatalf("发布空 payload 失败: %v", err)
	}

	if got := waitAbort(t, aborted); got != "run-2002" {
		t.Errorf("回调 runId 期望 run-2002，实际 %s", got)
	}
}
