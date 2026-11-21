package storage

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// newTestRedis 启动 miniredis 并返回指向它的客户端
func newTestRedis(t *testing.T) (*redis.Client, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return rdb, mr
}

// TestAppliedSpecStoreRoundTrip 断言 Key 名、TTL 与生效规格 JSON 往返
func TestAppliedSpecStoreRoundTrip(t *testing.T) {
	rdb, mr := newTestRedis(t)
	store := NewAppliedSpecStore(rdb, 30*time.Minute)
	ctx := context.Background()
	spec := &vo.AppliedSpec{
		Spec: vo.AppliedSearchSpec{
			Query:    "话剧",
			City:     "上海",
			Tags:     []vo.TagCondition{},
			DateFrom: "2026-05-01 00:00:00",
			PriceMax: "300.00",
		},
		UpdatedAt: "2026-05-01 12:00:00",
	}

	store.Save(ctx, "conv-1001", spec)

	const key = "assistant:applied:conv-1001"
	if !mr.Exists(key) {
		t.Fatalf("生效规格键 %s 未写入", key)
	}
	if got := mr.TTL(key); got != 30*time.Minute {
		t.Errorf("TTL 期望 30m，实际 %v", got)
	}
	if got := store.Load(ctx, "conv-1001"); !reflect.DeepEqual(got, spec) {
		t.Errorf("生效规格往返不一致: %+v", got)
	}
}

// TestAppliedSpecStoreMissAndCorrupt 断言未命中与解析失败均返回 nil
func TestAppliedSpecStoreMissAndCorrupt(t *testing.T) {
	rdb, _ := newTestRedis(t)
	store := NewAppliedSpecStore(rdb, 30*time.Minute)
	ctx := context.Background()

	if got := store.Load(ctx, "missing"); got != nil {
		t.Errorf("未命中应返回 nil，实际 %+v", got)
	}
	if err := rdb.Set(ctx, "assistant:applied:corrupt", []byte(`{oops`), 30*time.Minute).Err(); err != nil {
		t.Fatalf("预置损坏生效规格失败: %v", err)
	}
	if got := store.Load(ctx, "corrupt"); got != nil {
		t.Errorf("解析失败应返回 nil，实际 %+v", got)
	}
}

// TestAppliedSpecStoreSaveNil 断言 nil 规格不写入
func TestAppliedSpecStoreSaveNil(t *testing.T) {
	rdb, mr := newTestRedis(t)
	NewAppliedSpecStore(rdb, 30*time.Minute).Save(context.Background(), "conv-1002", nil)

	if keys := mr.Keys(); len(keys) != 0 {
		t.Errorf("nil 规格不应写入，实际键 %v", keys)
	}
}
