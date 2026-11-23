package coord

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// TestCanReserve 表驱动校验限购判定纯函数，作为 Lua 判定的等价模型
func TestCanReserve(t *testing.T) {
	tests := []struct {
		name                          string
		current, bought, limit, count int64
		want                          bool
	}{
		{name: "首次预占未超限", current: 0, bought: 1, limit: 3, count: 2, want: true},
		{name: "累加后刚好到达上限", current: 1, bought: 1, limit: 3, count: 1, want: true},
		{name: "累加后超出上限", current: 1, bought: 1, limit: 3, count: 2, want: false},
		{name: "已购数量已达上限", current: 0, bought: 3, limit: 3, count: 1, want: false},
		{name: "limit 为零不限购", current: 100, bought: 100, limit: 0, count: 5, want: true},
		{name: "limit 为负不限购", current: 10, bought: 0, limit: -1, count: 10, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := canReserve(tt.current, tt.bought, tt.limit, tt.count); got != tt.want {
				t.Fatalf("canReserve(%d,%d,%d,%d) = %v，期望 %v", tt.current, tt.bought, tt.limit, tt.count, got, tt.want)
			}
		})
	}
}

// TestReleaseValue 表驱动校验回退计数纯函数，保证不低于零
func TestReleaseValue(t *testing.T) {
	tests := []struct {
		name           string
		current, count int64
		want           int64
	}{
		{name: "部分回退", current: 5, count: 2, want: 3},
		{name: "回退到零", current: 3, count: 3, want: 0},
		{name: "重复回退不为负", current: 2, count: 5, want: 0},
		{name: "空计数回退", current: 0, count: 3, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := releaseValue(tt.current, tt.count); got != tt.want {
				t.Fatalf("releaseValue(%d,%d) = %d，期望 %d", tt.current, tt.count, got, tt.want)
			}
		})
	}
}

// TestLimitReserveKey 校验预占键格式
func TestLimitReserveKey(t *testing.T) {
	if got, want := limitReserveKey(12, 34), "order:limit_reserve:12:34"; got != want {
		t.Fatalf("limitReserveKey(12,34) = %q，期望 %q", got, want)
	}
}

// TestLimitReservationTryReserve 用 miniredis 执行真实 Lua，覆盖首次、累加、超限与不限购
func TestLimitReservationTryReserve(t *testing.T) {
	ctx := context.Background()
	const ttl = 10 * time.Minute
	const userId, programId = int64(7001), int64(8001)
	key := limitReserveKey(userId, programId)

	tests := []struct {
		name          string
		seed          int64 // -1 表示不预置键
		bought, limit int64
		count         int64
		wantOK        bool
		wantVal       int64 // 0 表示键不存在
		wantTTL       time.Duration
	}{
		{name: "首次预占成功并设置TTL", seed: -1, bought: 1, limit: 3, count: 2, wantOK: true, wantVal: 2, wantTTL: ttl},
		{name: "累加预占成功并刷新TTL", seed: 1, bought: 1, limit: 3, count: 1, wantOK: true, wantVal: 2, wantTTL: ttl},
		{name: "超出限额拒绝且不改动计数", seed: 1, bought: 1, limit: 3, count: 2, wantOK: false, wantVal: 1},
		{name: "limit 非正不限购且不写Redis", seed: -1, bought: 9, limit: 0, count: 5, wantOK: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rdb, mr := newTestRedis(t)
			if tt.seed >= 0 {
				rdb.Set(ctx, key, tt.seed, 0)
			}
			impl := NewLimitReservation(rdb)
			ok, err := impl.TryReserve(ctx, userId, programId, tt.bought, tt.limit, tt.count, ttl)
			if err != nil {
				t.Fatalf("TryReserve 不应报错: %v", err)
			}
			if ok != tt.wantOK {
				t.Fatalf("TryReserve = %v，期望 %v", ok, tt.wantOK)
			}
			if want := canReserve(tt.seed, tt.bought, tt.limit, tt.count); ok != want {
				t.Fatalf("Lua 判定 %v 与 canReserve 模型 %v 不一致", ok, want)
			}
			raw, err := rdb.Get(ctx, key).Result()
			if tt.wantVal == 0 {
				if err == nil {
					t.Fatalf("期望键不存在，实际值 %q", raw)
				}
				if !errors.Is(err, redis.Nil) {
					t.Fatalf("读取预占键失败: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("读取预占键失败: %v", err)
			}
			if raw != strconv.FormatInt(tt.wantVal, 10) {
				t.Fatalf("预占计数 = %q，期望 %d", raw, tt.wantVal)
			}
			if tt.wantTTL > 0 {
				if got := mr.TTL(key); got != tt.wantTTL {
					t.Fatalf("预占 TTL = %s，期望 %s", got, tt.wantTTL)
				}
			}
		})
	}
}

// TestLimitReservationRelease 用 miniredis 执行真实 Lua，覆盖部分回退、回退到零与重复回退
func TestLimitReservationRelease(t *testing.T) {
	ctx := context.Background()
	const userId, programId = int64(7002), int64(8002)
	key := limitReserveKey(userId, programId)

	tests := []struct {
		name      string
		seed      int64 // -1 表示不预置键
		count     int64
		wantExist bool
		wantVal   int64
	}{
		{name: "部分回退保留键", seed: 5, count: 2, wantExist: true, wantVal: 3},
		{name: "回退到零删除键", seed: 3, count: 3},
		{name: "重复回退不为负", seed: 2, count: 5},
		{name: "键不存在为空操作", seed: -1, count: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rdb, _ := newTestRedis(t)
			if tt.seed >= 0 {
				rdb.Set(ctx, key, tt.seed, 0)
			}
			impl := NewLimitReservation(rdb)
			if err := impl.Release(ctx, userId, programId, tt.count); err != nil {
				t.Fatalf("Release 不应报错: %v", err)
			}
			raw, err := rdb.Get(ctx, key).Result()
			if !tt.wantExist {
				if err == nil {
					t.Fatalf("期望键已删除，实际值 %q", raw)
				}
				if !errors.Is(err, redis.Nil) {
					t.Fatalf("读取预占键失败: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("读取预占键失败: %v", err)
			}
			if raw != strconv.FormatInt(tt.wantVal, 10) {
				t.Fatalf("回退后计数 = %q，期望 %d", raw, tt.wantVal)
			}
			if want := releaseValue(tt.seed, tt.count); want != tt.wantVal {
				t.Fatalf("Lua 回退结果 %s 与 releaseValue 模型 %d 不一致", raw, want)
			}
		})
	}
}
