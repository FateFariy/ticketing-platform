package coord

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/swiftbit/ticketing-platform/pkg/common"
)

// newTestRedis 构造基于 miniredis 的测试客户端，供同包用例共用
func newTestRedis(t *testing.T) (*redis.Client, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return rdb, mr
}

// TestIdempotencyGuard 表驱动覆盖首次成功、重复命中、pending 并发、compute 失败清除
func TestIdempotencyGuard(t *testing.T) {
	const ttl = 3 * time.Second
	const key = "idem:create:12:abc"
	ctx := context.Background()

	t.Run("首次成功持久化并返回", func(t *testing.T) {
		rdb, mr := newTestRedis(t)
		guard := NewIdempotencyGuard(rdb)

		var orderNo int64
		acquired, err := guard.TryAcquire(ctx, key, ttl, &orderNo, func() error {
			orderNo = 1001
			return nil
		})
		if err != nil {
			t.Fatalf("首次请求不应报错: %v", err)
		}
		if !acquired {
			t.Fatal("首次请求 acquired 应为 true")
		}
		if orderNo != 1001 {
			t.Fatalf("orderNo 应为 1001，实际 %d", orderNo)
		}
		// 验证 Redis 里有值
		if !mr.Exists(key) {
			t.Fatal("Redis key 应存在")
		}
		if raw, _ := mr.Get(key); raw == "pending" {
			t.Fatal("Redis 应持久化结果而非 pending")
		}
	})

	t.Run("重复请求命中幂等反序列化", func(t *testing.T) {
		rdb, _ := newTestRedis(t)
		guard := NewIdempotencyGuard(rdb)

		// 首次
		var orderNo1 int64
		_, err := guard.TryAcquire(ctx, key, ttl, &orderNo1, func() error {
			orderNo1 = 1001
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}

		// 重复
		var orderNo2 int64
		acquired, err := guard.TryAcquire(ctx, key, ttl, &orderNo2, func() error {
			t.Fatal("命中幂等时 compute 不应执行")
			return nil
		})
		if err != nil {
			t.Fatalf("重复请求不应报错: %v", err)
		}
		if acquired {
			t.Fatal("重复请求 acquired 应为 false")
		}
		if orderNo2 != 1001 {
			t.Fatalf("orderNo 应为 1001，实际 %d", orderNo2)
		}
	})

	t.Run("pending 并发冲突返回 ErrConcurrent", func(t *testing.T) {
		rdb, mr := newTestRedis(t)
		guard := NewIdempotencyGuard(rdb)

		// 先手动占位 pending，模拟首次请求还在处理
		mr.Set(key, "pending")

		var orderNo int64
		acquired, err := guard.TryAcquire(ctx, key, ttl, &orderNo, func() error {
			t.Fatal("pending 时 compute 不应执行")
			return nil
		})
		if !errors.Is(err, common.ErrConcurrent) {
			t.Fatalf("应返回 ErrConcurrent，实际 err=%v", err)
		}
		if acquired {
			t.Fatal("pending 时 acquired 应为 false")
		}
	})

	t.Run("compute 失败清除占位允许重试", func(t *testing.T) {
		rdb, mr := newTestRedis(t)
		guard := NewIdempotencyGuard(rdb)

		// 首次 compute 失败
		bizErr := errors.New("业务失败")
		var orderNo1 int64
		acquired, err := guard.TryAcquire(ctx, key, ttl, &orderNo1, func() error {
			return bizErr
		})
		if !errors.Is(err, bizErr) {
			t.Fatalf("应返回原始错误，实际 err=%v", err)
		}
		if !acquired {
			t.Fatal("compute 失败时 acquired 应为 true")
		}
		// 验证 Redis 占位已清除
		if mr.Exists(key) {
			t.Fatal("compute 失败后 Redis key 应已清除")
		}

		// 重试应成功
		var orderNo2 int64
		acquired, err = guard.TryAcquire(ctx, key, ttl, &orderNo2, func() error {
			orderNo2 = 1002
			return nil
		})
		if err != nil || !acquired {
			t.Fatalf("重试应成功: acquired=%v err=%v", acquired, err)
		}
		if orderNo2 != 1002 {
			t.Fatalf("重试 orderNo 应为 1002，实际 %d", orderNo2)
		}
	})

	t.Run("过期后允许重试", func(t *testing.T) {
		rdb, mr := newTestRedis(t)
		guard := NewIdempotencyGuard(rdb)

		// 首次
		var orderNo1 int64
		_, _ = guard.TryAcquire(ctx, key, ttl, &orderNo1, func() error {
			orderNo1 = 1001
			return nil
		})

		// 过期
		mr.FastForward(ttl + time.Second)

		// 重试
		var orderNo2 int64
		acquired, err := guard.TryAcquire(ctx, key, ttl, &orderNo2, func() error {
			orderNo2 = 1002
			return nil
		})
		if err != nil || !acquired {
			t.Fatalf("过期后重试应成功: acquired=%v err=%v", acquired, err)
		}
		if orderNo2 != 1002 {
			t.Fatalf("重试 orderNo 应为 1002，实际 %d", orderNo2)
		}
	})
}
