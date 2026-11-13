package storage

import (
	"context"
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

// TestSignalCacheRoundTrip 断言 Key 名、TTL 与两路信号 JSON 往返
func TestSignalCacheRoundTrip(t *testing.T) {
	rdb, mr := newTestRedis(t)
	cache := NewSignalCache(rdb, 5*time.Minute)
	ctx := context.Background()
	favorite := &vo.FavoriteSignals{
		ProgramIds: []int64{34, 35},
		Artists:    []string{"赖声川"},
		Genres:     []string{"话剧"},
	}
	watch := &vo.WatchSignals{ProgramIds: []int64{36}}

	cache.Save(ctx, "12", favorite, watch)

	favoriteKey := "assistant:signal:favorite:12"
	watchKey := "assistant:signal:watch:12"
	for _, key := range []string{favoriteKey, watchKey} {
		if !mr.Exists(key) {
			t.Fatalf("缓存键 %s 未写入", key)
		}
		if got := mr.TTL(key); got != 5*time.Minute {
			t.Errorf("缓存键 %s TTL 期望 5m，实际 %v", key, got)
		}
	}

	gotFavorite, gotWatch, ok := cache.Load(ctx, "12")
	if !ok {
		t.Fatal("两路均可用时应命中")
	}
	if gotFavorite == nil || len(gotFavorite.ProgramIds) != 2 || gotFavorite.ProgramIds[1] != 35 ||
		len(gotFavorite.Artists) != 1 || gotFavorite.Genres[0] != "话剧" {
		t.Errorf("收藏信号往返不一致: %+v", gotFavorite)
	}
	if gotWatch == nil || len(gotWatch.ProgramIds) != 1 || gotWatch.ProgramIds[0] != 36 {
		t.Errorf("观看历史信号往返不一致: %+v", gotWatch)
	}

	mr.FastForward(6 * time.Minute)
	if _, _, ok := cache.Load(ctx, "12"); ok {
		t.Error("TTL 过期后不应命中")
	}
}

// TestSignalCacheEmptyListAvailable 断言可用但空清单不被当成不可用，且 nil 一路会删除旧值
func TestSignalCacheEmptyListAvailable(t *testing.T) {
	rdb, mr := newTestRedis(t)
	cache := NewSignalCache(rdb, 5*time.Minute)
	ctx := context.Background()
	watchKey := "assistant:signal:watch:13"
	if err := rdb.Set(ctx, watchKey, []byte(`{"programIds":[1]}`), 5*time.Minute).Err(); err != nil {
		t.Fatalf("预置陈旧观看历史失败: %v", err)
	}

	cache.Save(ctx, "13", &vo.FavoriteSignals{ProgramIds: []int64{}}, nil)

	if mr.Exists(watchKey) {
		t.Error("nil 一路应删除旧值，避免陈旧可用信号")
	}
	favorite, watch, ok := cache.Load(ctx, "13")
	if !ok {
		t.Fatal("空清单仍是可用信号")
	}
	if favorite == nil || len(favorite.ProgramIds) != 0 {
		t.Errorf("空清单应还原为非 nil 空结构，实际 %+v", favorite)
	}
	if watch != nil {
		t.Errorf("未写入的一路应为 nil，实际 %+v", watch)
	}
}

// TestSignalCacheBothNil 断言两路都为 nil 时不写任何键
func TestSignalCacheBothNil(t *testing.T) {
	rdb, mr := newTestRedis(t)
	cache := NewSignalCache(rdb, 5*time.Minute)
	ctx := context.Background()

	cache.Save(ctx, "14", nil, nil)

	if keys := mr.Keys(); len(keys) != 0 {
		t.Errorf("两路 nil 不应写入，实际键 %v", keys)
	}
	if _, _, ok := cache.Load(ctx, "14"); ok {
		t.Error("无缓存时不应命中")
	}
}

// TestSignalCacheCorruptJSON 断言解析失败的一路不可用，另一路不受影响
func TestSignalCacheCorruptJSON(t *testing.T) {
	rdb, _ := newTestRedis(t)
	cache := NewSignalCache(rdb, 5*time.Minute)
	ctx := context.Background()
	if err := rdb.Set(ctx, "assistant:signal:favorite:15", []byte(`{oops`), 5*time.Minute).Err(); err != nil {
		t.Fatalf("预置损坏收藏信号失败: %v", err)
	}
	if err := rdb.Set(ctx, "assistant:signal:watch:15", []byte(`{"programIds":[36]}`), 5*time.Minute).Err(); err != nil {
		t.Fatalf("预置观看历史失败: %v", err)
	}

	favorite, watch, ok := cache.Load(ctx, "15")
	if !ok || favorite != nil {
		t.Errorf("损坏的收藏信号应不可用，实际 ok=%v favorite=%+v", ok, favorite)
	}
	if watch == nil || len(watch.ProgramIds) != 1 || watch.ProgramIds[0] != 36 {
		t.Errorf("观看历史应仍可用，实际 %+v", watch)
	}

	if err := rdb.Set(ctx, "assistant:signal:watch:15", []byte(`not-json`), 5*time.Minute).Err(); err != nil {
		t.Fatalf("预置损坏观看历史失败: %v", err)
	}
	if _, _, ok := cache.Load(ctx, "15"); ok {
		t.Error("两路都损坏时不应命中")
	}
}
