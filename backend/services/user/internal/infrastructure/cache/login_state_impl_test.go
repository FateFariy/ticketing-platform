package cache

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

// newTestStore 用 miniredis 起临时 Redis，构造 LoginStateStoreImpl 并注册清理。
func newTestStore(t *testing.T) (*LoginStateStoreImpl, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return NewLoginStateStore(rdb), mr
}

// TestCountLoginError_NoRecord 验证无记录时计数返回 0 且不报错。
func TestCountLoginError_NoRecord(t *testing.T) {
	store, _ := newTestStore(t)

	cnt, err := store.CountLoginError(context.Background(), "13800138000")
	if err != nil {
		t.Fatalf("无记录时不应报错，实际: %v", err)
	}
	if cnt != 0 {
		t.Fatalf("期望计数 0，实际: %d", cnt)
	}
}

// TestIncrLoginError_FirstSetsWindow 验证首次累加时设置过期窗口。
func TestIncrLoginError_FirstSetsWindow(t *testing.T) {
	store, mr := newTestStore(t)
	ctx := context.Background()
	window := 15 * time.Minute

	if err := store.IncrLoginError(ctx, "13800138000", window); err != nil {
		t.Fatalf("首次累加失败: %v", err)
	}
	ttl := mr.TTL(loginErrorKeyPrefix + "13800138000")
	if ttl != window {
		t.Fatalf("期望窗口 %v，实际: %v", window, ttl)
	}
}

// TestIncrLoginError_Accumulates 验证连续累加计数递增，且不重置已有窗口。
func TestIncrLoginError_Accumulates(t *testing.T) {
	store, mr := newTestStore(t)
	ctx := context.Background()
	window := time.Minute

	for i := 1; i <= 3; i++ {
		if err := store.IncrLoginError(ctx, "13800138000", window); err != nil {
			t.Fatalf("第 %d 次累加失败: %v", i, err)
		}
		cnt, err := store.CountLoginError(ctx, "13800138000")
		if err != nil {
			t.Fatalf("第 %d 次读取计数失败: %v", i, err)
		}
		if cnt != int64(i) {
			t.Fatalf("第 %d 次累加后期望计数 %d，实际: %d", i, i, cnt)
		}
	}
	if ttl := mr.TTL(loginErrorKeyPrefix + "13800138000"); ttl != window {
		t.Fatalf("连续累加不应重置窗口，期望 %v，实际: %v", window, ttl)
	}
}

// TestClearLoginError_Resets 验证清除计数后归零，且清除不存在的 key 不报错。
func TestClearLoginError_Resets(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()

	if err := store.IncrLoginError(ctx, "13800138000", time.Minute); err != nil {
		t.Fatalf("累加失败: %v", err)
	}
	if err := store.ClearLoginError(ctx, "13800138000"); err != nil {
		t.Fatalf("清除失败: %v", err)
	}
	cnt, err := store.CountLoginError(ctx, "13800138000")
	if err != nil {
		t.Fatalf("读取计数失败: %v", err)
	}
	if cnt != 0 {
		t.Fatalf("清除后期望计数 0，实际: %d", cnt)
	}

	if err := store.ClearLoginError(ctx, "13900139000"); err != nil {
		t.Fatalf("清除不存在的计数不应报错，实际: %v", err)
	}
}
