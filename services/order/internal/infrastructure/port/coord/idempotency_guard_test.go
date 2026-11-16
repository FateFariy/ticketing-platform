package coord

import (
	"context"
	"testing"
	"time"
)

// TestIdempotencyGuard 窗口内重复请求只放行一次，且可回读首次结果
func TestIdempotencyGuard(t *testing.T) {
	rdb, mr := newTestRedis(t)
	guard := NewIdempotencyGuard(rdb)
	ctx := context.Background()
	const key = "idem:create:12:abc"
	ttl := 3 * time.Second

	first, err := guard.Acquire(ctx, key, ttl)
	if err != nil || !first {
		t.Fatalf("首次请求应放行，got=%v err=%v", first, err)
	}
	second, err := guard.Acquire(ctx, key, ttl)
	if err != nil || second {
		t.Fatalf("窗口内重复请求应被拒绝，got=%v err=%v", second, err)
	}
	if got, err := guard.Load(ctx, key); err != nil || got != 0 {
		t.Errorf("结果未写入时应返回 0，got=%d err=%v", got, err)
	}
	if err := guard.Save(ctx, key, 1001, ttl); err != nil {
		t.Fatalf("保存幂等结果失败: %v", err)
	}
	if got, err := guard.Load(ctx, key); err != nil || got != 1001 {
		t.Errorf("重复请求应读到首次订单号 1001，got=%d err=%v", got, err)
	}

	mr.FastForward(4 * time.Second)
	if got, err := guard.Load(ctx, key); err != nil || got != 0 {
		t.Errorf("窗口过期后应读不到结果，got=%d err=%v", got, err)
	}
	again, err := guard.Acquire(ctx, key, ttl)
	if err != nil || !again {
		t.Errorf("窗口过期后应重新放行，got=%v err=%v", again, err)
	}
}
