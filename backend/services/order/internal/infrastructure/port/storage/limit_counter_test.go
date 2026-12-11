package storage

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

// newTestRedis 构造基于 miniredis 的测试客户端
func newTestRedis(t *testing.T) (*redis.Client, *miniredis.Miniredis) {
	t.Helper()
	server := miniredis.RunT(t)
	return redis.NewClient(&redis.Options{Addr: server.Addr()}), server
}

// TestLimitCounterTryReserve 覆盖累加、重复累加、超限回滚与不限购
func TestLimitCounterTryReserve(t *testing.T) {
	ctx := context.Background()
	rdb, _ := newTestRedis(t)
	impl := NewLimitCounter(rdb)
	const userId, programId, key = int64(12), int64(34), "order:limit:12:34"

	cases := []struct {
		name         string
		orderNo      int64
		count, limit int64
		wantOK       bool
		wantCard     int64
	}{
		{name: "首次累加", orderNo: 1001, count: 2, limit: 3, wantOK: true, wantCard: 2},
		{name: "重复累加不重复计数", orderNo: 1001, count: 2, limit: 3, wantOK: true, wantCard: 2},
		{name: "超限回滚本次成员", orderNo: 1002, count: 2, limit: 3, wantOK: false, wantCard: 2},
		{name: "累加至上限", orderNo: 1003, count: 1, limit: 3, wantOK: true, wantCard: 3},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			ok, err := impl.TryReserve(ctx, userId, programId, tt.orderNo, tt.count, tt.limit)
			if err != nil {
				t.Fatalf("TryReserve 不应报错: %v", err)
			}
			if ok != tt.wantOK {
				t.Fatalf("TryReserve = %v，期望 %v", ok, tt.wantOK)
			}
			if got := rdb.SCard(ctx, key).Val(); got != tt.wantCard {
				t.Fatalf("SCARD = %d，期望 %d", got, tt.wantCard)
			}
		})
	}

	t.Run("不限购不写 Redis", func(t *testing.T) {
		rdb, _ := newTestRedis(t)
		impl := NewLimitCounter(rdb)
		ok, err := impl.TryReserve(ctx, 1, 2, 99, 6, 0)
		if err != nil || !ok {
			t.Fatalf("limit<=0 应直接通过，ok=%v err=%v", ok, err)
		}
		if got := rdb.SCard(ctx, limitCounterKey(1, 2)).Val(); got != 0 {
			t.Fatalf("不限购不应写 Redis，SCARD=%d", got)
		}
	})
}

// TestLimitCounterRelease 覆盖扣减与重复扣减
func TestLimitCounterRelease(t *testing.T) {
	ctx := context.Background()
	rdb, _ := newTestRedis(t)
	impl := NewLimitCounter(rdb)
	const userId, programId, key = int64(21), int64(43), "order:limit:21:43"

	if _, err := impl.TryReserve(ctx, userId, programId, 2001, 3, 5); err != nil {
		t.Fatalf("准备累加失败: %v", err)
	}
	if _, err := impl.TryReserve(ctx, userId, programId, 2002, 2, 5); err != nil {
		t.Fatalf("准备累加失败: %v", err)
	}
	for i := 0; i < 2; i++ {
		if err := impl.Release(ctx, userId, programId, 2001, 3); err != nil {
			t.Fatalf("第 %d 次 Release 不应报错: %v", i+1, err)
		}
	}
	if got := rdb.SCard(ctx, key).Val(); got != 2 {
		t.Fatalf("重复扣减后 SCARD = %d，期望 2", got)
	}
	if !rdb.SIsMember(ctx, key, "2002:1").Val() {
		t.Fatal("其他订单的成员不应被移除")
	}
}

// TestLimitCounterRebuild 覆盖首次重建与重复重建
func TestLimitCounterRebuild(t *testing.T) {
	ctx := context.Background()
	rdb, _ := newTestRedis(t)
	impl := NewLimitCounter(rdb)
	const userId, programId, key = int64(31), int64(53), "order:limit:31:53"

	entries := map[int64]int64{3001: 2, 3002: 1}
	for i := 0; i < 2; i++ {
		if err := impl.Rebuild(ctx, userId, programId, entries); err != nil {
			t.Fatalf("第 %d 次 Rebuild 不应报错: %v", i+1, err)
		}
		if got := rdb.SCard(ctx, key).Val(); got != 3 {
			t.Fatalf("重建后 SCARD = %d，期望 3", got)
		}
	}

	if _, err := impl.TryReserve(ctx, userId, programId, 3003, 1, 3); err != nil {
		t.Fatalf("重建后累加失败: %v", err)
	}
	if err := impl.Rebuild(ctx, userId, programId, entries); err != nil {
		t.Fatalf("重复重建不应报错: %v", err)
	}
	if got := rdb.SCard(ctx, key).Val(); got != 3 {
		t.Fatalf("重复重建后 SCARD = %d，期望 3", got)
	}
}
