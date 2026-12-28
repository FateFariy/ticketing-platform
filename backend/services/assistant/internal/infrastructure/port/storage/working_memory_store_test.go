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

// TestWorkingMemoryStoreRoundTrip 断言 key 名、TTL、工作记忆 JSON 往返与已检索 ID 截断
func TestWorkingMemoryStoreRoundTrip(t *testing.T) {
	rdb, mr := newTestRedis(t)
	store := NewWorkingMemoryStore(rdb, 30*time.Minute, 2)
	ctx := context.Background()
	memory := &vo.WorkingMemory{
		Spec: vo.WorkingMemorySpec{
			Query:    "话剧",
			City:     []string{"上海"},
			Tags:     []*vo.TagCondition{},
			DateFrom: "2026-05-01 00:00:00",
			PriceMax: "300.00",
		},
		SearchedProgramIds: []int64{1, 2, 3, 2, 1},
		UpdatedAt:          "2026-05-01 12:00:00",
	}

	if err := store.Save(ctx, "conv-1001", memory); err != nil {
		t.Fatalf("写入工作记忆失败: %v", err)
	}

	const key = "assistant:working-memory:conv-1001"
	if !mr.Exists(key) {
		t.Fatalf("工作记忆键 %s 未写入", key)
	}
	if got := mr.TTL(key); got != 30*time.Minute {
		t.Errorf("TTL 期望 30m，实际 %v", got)
	}
	// Save 按保序去重后保留最近 2 个 ID 写入，取回时应与截断后的值一致
	memory.SearchedProgramIds = []int64{2, 3}
	got, err := store.Load(ctx, "conv-1001")
	if err != nil {
		t.Fatalf("读取工作记忆失败: %v", err)
	}
	if !reflect.DeepEqual(got, memory) {
		t.Errorf("工作记忆往返不一致: %+v", got)
	}
}

// TestWorkingMemoryStoreMissAndCorrupt 断言未命中返回 (nil, nil)，解析失败返回 error
func TestWorkingMemoryStoreMissAndCorrupt(t *testing.T) {
	rdb, _ := newTestRedis(t)
	store := NewWorkingMemoryStore(rdb, 30*time.Minute, 50)
	ctx := context.Background()

	if got, err := store.Load(ctx, "missing"); err != nil || got != nil {
		t.Errorf("未命中应返回 (nil, nil)，实际 (%+v, %v)", got, err)
	}
	if err := rdb.Set(ctx, "assistant:working-memory:corrupt", []byte(`{oops`), 30*time.Minute).Err(); err != nil {
		t.Fatalf("预置损坏工作记忆失败: %v", err)
	}
	got, err := store.Load(ctx, "corrupt")
	if err == nil {
		t.Errorf("解析失败应返回 error")
	}
	if got != nil {
		t.Errorf("解析失败应返回 nil 记忆，实际 %+v", got)
	}
}

// TestWorkingMemoryStoreSaveNil 断言 nil 记忆不写入且不返回错误
func TestWorkingMemoryStoreSaveNil(t *testing.T) {
	rdb, mr := newTestRedis(t)
	if err := NewWorkingMemoryStore(rdb, 30*time.Minute, 50).Save(context.Background(), "conv-1002", nil); err != nil {
		t.Fatalf("nil 记忆保存不应返回错误: %v", err)
	}

	if keys := mr.Keys(); len(keys) != 0 {
		t.Errorf("nil 记忆不应写入，实际键 %v", keys)
	}
}
