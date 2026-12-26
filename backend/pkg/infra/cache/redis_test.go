package cache

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
)

// newTestCacheClient 启动 miniredis 并构造指向它的缓存客户端
func newTestCacheClient(t *testing.T) (*Client, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	cli, err := New(infra.RedisConf{Addr: mr.Addr()}, Options{
		Name:           "test-cache",
		Expiry:         time.Minute,
		NotFoundExpiry: time.Minute,
	})
	if err != nil {
		t.Fatalf("构造缓存客户端失败: %v", err)
	}
	return cli, mr
}

// TestTakeCtxWithFallback 覆盖未命中回源、故障降级、错误透传与负缓存边界
func TestTakeCtxWithFallback(t *testing.T) {
	ctx := context.Background()

	t.Run("未命中回源后命中缓存", func(t *testing.T) {
		cli, _ := newTestCacheClient(t)
		var calls atomic.Int32
		query := func(val any) error {
			calls.Add(1)
			*val.(*[]string) = []string{"话剧"}
			return nil
		}

		var first []string
		if err := cli.TakeCtxWithFallback(ctx, &first, "test:tag:hit", query); err != nil {
			t.Fatalf("首次读取失败: %v", err)
		}
		var second []string
		if err := cli.TakeCtxWithFallback(ctx, &second, "test:tag:hit", query); err != nil {
			t.Fatalf("二次读取失败: %v", err)
		}

		if got := calls.Load(); got != 1 {
			t.Fatalf("未命中后应回源 1 次，实际 %d", got)
		}
		want := []string{"话剧"}
		if !reflect.DeepEqual(first, want) || !reflect.DeepEqual(second, want) {
			t.Fatalf("缓存往返不一致: first=%v second=%v", first, second)
		}
	})

	t.Run("Redis故障回退且并发单飞", func(t *testing.T) {
		cli, mr := newTestCacheClient(t)
		mr.Close()

		const workers = 8
		var calls atomic.Int32
		start := make(chan struct{})
		errs := make(chan error, workers)
		values := make([][]string, workers)
		var wg sync.WaitGroup
		for i := range values {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				<-start
				errs <- cli.TakeCtxWithFallback(ctx, &values[i], "test:tag:fallback", func(val any) error {
					calls.Add(1)
					time.Sleep(50 * time.Millisecond)
					*val.(*[]string) = []string{"上海"}
					return nil
				})
			}(i)
		}
		close(start)
		wg.Wait()
		close(errs)

		for err := range errs {
			if err != nil {
				t.Fatalf("Redis 故障时应回源成功: %v", err)
			}
		}
		if got := calls.Load(); got != 1 {
			t.Fatalf("同键并发回源应只执行 1 次，实际 %d", got)
		}
		for i, value := range values {
			if want := []string{"上海"}; !reflect.DeepEqual(value, want) {
				t.Fatalf("第 %d 个结果不一致: got=%v want=%v", i, value, want)
			}
		}
	})

	t.Run("回源失败透传且不重复查询", func(t *testing.T) {
		cli, _ := newTestCacheClient(t)
		sourceErr := errors.New("db down")
		const workers = 4
		var calls atomic.Int32
		start := make(chan struct{})
		errs := make(chan error, workers)
		var wg sync.WaitGroup
		for range workers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				var value []string
				errs <- cli.TakeCtxWithFallback(ctx, &value, "test:tag:error", func(any) error {
					calls.Add(1)
					time.Sleep(50 * time.Millisecond)
					return sourceErr
				})
			}()
		}
		close(start)
		wg.Wait()
		close(errs)

		for err := range errs {
			if !errors.Is(err, sourceErr) {
				t.Fatalf("应透传原始回源错误，实际 %v", err)
			}
		}
		if got := calls.Load(); got != 1 {
			t.Fatalf("回源失败时并发请求应只查询 1 次，实际 %d", got)
		}
	})

	t.Run("负缓存命中不回源", func(t *testing.T) {
		cli, _ := newTestCacheClient(t)
		var calls atomic.Int32
		query := func(any) error {
			calls.Add(1)
			return ErrNotFound
		}

		var value []string
		if err := cli.TakeCtxWithFallback(ctx, &value, "test:tag:negative", query); !errors.Is(err, ErrNotFound) {
			t.Fatalf("首次应返回未命中，实际 %v", err)
		}
		if err := cli.TakeCtxWithFallback(ctx, &value, "test:tag:negative", query); !errors.Is(err, ErrNotFound) {
			t.Fatalf("负缓存应继续返回未命中，实际 %v", err)
		}
		if got := calls.Load(); got != 1 {
			t.Fatalf("负缓存有效期内不应重复回源，实际 %d 次", got)
		}
	})
}

// TestNonPositiveExpiry 验证 <=0 的 Expiry 由缓存组件按默认有效期写入
func TestNonPositiveExpiry(t *testing.T) {
	mr := miniredis.RunT(t)
	cli, err := New(infra.RedisConf{Addr: mr.Addr()}, Options{
		Name:           "test-default-expiry-cache",
		NotFoundExpiry: time.Minute,
	})
	if err != nil {
		t.Fatalf("构造缓存客户端失败: %v", err)
	}

	ctx := context.Background()
	var calls atomic.Int32
	query := func(val any) error {
		calls.Add(1)
		*val.(*[]string) = []string{"话剧"}
		return nil
	}
	const key = "test:default-expiry:hit"

	var first []string
	if err := cli.TakeCtxWithFallback(ctx, &first, key, query); err != nil {
		t.Fatalf("首次读取失败: %v", err)
	}
	const defaultExpiry = 7 * 24 * time.Hour
	if ttl := mr.TTL(key); ttl < defaultExpiry*95/100-time.Second || ttl > defaultExpiry*105/100+time.Second {
		t.Fatalf("<=0 的 Expiry 应使用缓存组件默认有效期，实际 %s", ttl)
	}
	var second []string
	if err := cli.TakeCtxWithFallback(ctx, &second, key, query); err != nil {
		t.Fatalf("二次读取失败: %v", err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("命中缓存后不应再次回源，实际 %d 次", got)
	}
}
