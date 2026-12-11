package rpc

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/pkg/infra/cache"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// fakeFavoriteSignalSource 记录调用次数的收藏来源替身
type fakeFavoriteSignalSource struct {
	calls   int
	signals *vo.FavoriteSignals
	err     error
}

var _ adapter.FavoriteSignalSource = (*fakeFavoriteSignalSource)(nil)

func (f *fakeFavoriteSignalSource) Load(context.Context, int64) (*vo.FavoriteSignals, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return f.signals, nil
}

// fakeWatchSignalSource 记录调用次数的观看历史来源替身
type fakeWatchSignalSource struct {
	calls   int
	signals *vo.WatchSignals
	err     error
}

var _ adapter.WatchSignalSource = (*fakeWatchSignalSource)(nil)

func (f *fakeWatchSignalSource) Load(context.Context, int64) (*vo.WatchSignals, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return f.signals, nil
}

// newTestCacheClient 启动 miniredis 并构造 5 分钟 TTL 的缓存客户端
func newTestCacheClient(t *testing.T) (*cache.Client, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	cli, err := cache.New(infra.RedisConf{Addr: mr.Addr()}, cache.Options{
		Name:           "test-signal-cache",
		Expiry:         5 * time.Minute,
		NotFoundExpiry: time.Minute,
	})
	if err != nil {
		t.Fatalf("构造缓存客户端失败: %v", err)
	}
	return cli, mr
}

// assertSignalTTL 断言缓存键存在且 TTL 落在 5 分钟抖动区间
func assertSignalTTL(t *testing.T, mr *miniredis.Miniredis, key string) {
	t.Helper()
	if !mr.Exists(key) {
		t.Fatalf("缓存键 %s 未写入", key)
	}
	ttl := mr.TTL(key)
	if ttl < 4*time.Minute+30*time.Second || ttl > 5*time.Minute+30*time.Second {
		t.Errorf("缓存键 %s TTL 超出 5m 抖动区间: %v", key, ttl)
	}
}

// TestCachedFavoriteSignalSourceRoundTrip 断言收藏键、TTL 与命中不回源
func TestCachedFavoriteSignalSourceRoundTrip(t *testing.T) {
	cli, mr := newTestCacheClient(t)
	want := &vo.FavoriteSignals{ProgramIds: []int64{34}, Artists: []string{"赖声川"}, Genres: []string{"话剧"}}
	source := &fakeFavoriteSignalSource{signals: want}
	cached := newCachedFavoriteSignalSource(source, cli)

	first, err := cached.Load(context.Background(), 12)
	if err != nil {
		t.Fatalf("首次加载失败: %v", err)
	}
	assertSignalTTL(t, mr, "assistant:signal:favorite:12")
	source.err = errors.New("不应回源")
	second, err := cached.Load(context.Background(), 12)
	if err != nil {
		t.Fatalf("缓存命中失败: %v", err)
	}
	if source.calls != 1 {
		t.Errorf("缓存命中不应回源，实际调用 %d 次", source.calls)
	}
	if !reflect.DeepEqual(first, want) || !reflect.DeepEqual(second, want) {
		t.Errorf("收藏信号往返不一致: first=%+v second=%+v", first, second)
	}
}

// TestCachedWatchSignalSourceRoundTrip 断言观看历史键、TTL 与命中不回源
func TestCachedWatchSignalSourceRoundTrip(t *testing.T) {
	cli, mr := newTestCacheClient(t)
	want := &vo.WatchSignals{ProgramIds: []int64{35}, Artists: []string{"某剧团"}, Genres: []string{"悬疑"}}
	source := &fakeWatchSignalSource{signals: want}
	cached := newCachedWatchSignalSource(source, cli)

	first, err := cached.Load(context.Background(), 12)
	if err != nil {
		t.Fatalf("首次加载失败: %v", err)
	}
	assertSignalTTL(t, mr, "assistant:signal:watch:12")
	source.err = errors.New("不应回源")
	second, err := cached.Load(context.Background(), 12)
	if err != nil {
		t.Fatalf("缓存命中失败: %v", err)
	}
	if source.calls != 1 {
		t.Errorf("缓存命中不应回源，实际调用 %d 次", source.calls)
	}
	if !reflect.DeepEqual(first, want) || !reflect.DeepEqual(second, want) {
		t.Errorf("观看历史信号往返不一致: first=%+v second=%+v", first, second)
	}
}

// TestCachedSignalSourceFailureNotCached 断言失败不写缓存、下一轮重试
func TestCachedSignalSourceFailureNotCached(t *testing.T) {
	cli, mr := newTestCacheClient(t)
	source := &fakeFavoriteSignalSource{err: errors.New("来源不可用")}
	cached := newCachedFavoriteSignalSource(source, cli)

	if _, err := cached.Load(context.Background(), 12); err == nil {
		t.Fatal("回源失败应返回错误")
	}
	if mr.Exists("assistant:signal:favorite:12") {
		t.Fatal("回源失败不应写入缓存")
	}
	source.err = nil
	source.signals = &vo.FavoriteSignals{ProgramIds: []int64{}}
	if signals, err := cached.Load(context.Background(), 12); err != nil || signals == nil {
		t.Fatalf("下一轮应重新加载，实际 signals=%+v err=%v", signals, err)
	}
	if source.calls != 2 {
		t.Errorf("失败后下一轮应重新回源，实际调用 %d 次", source.calls)
	}
	assertSignalTTL(t, mr, "assistant:signal:favorite:12")
}

// TestCachedSignalSourceRoutesIndependent 断言一路失败不影响另一路缓存
func TestCachedSignalSourceRoutesIndependent(t *testing.T) {
	cli, mr := newTestCacheClient(t)
	favorite := &fakeFavoriteSignalSource{err: errors.New("收藏来源不可用")}
	watch := &fakeWatchSignalSource{signals: &vo.WatchSignals{ProgramIds: []int64{35}}}
	favoriteCached := newCachedFavoriteSignalSource(favorite, cli)
	watchCached := newCachedWatchSignalSource(watch, cli)

	if _, err := favoriteCached.Load(context.Background(), 12); err == nil {
		t.Fatal("收藏路失败应返回错误")
	}
	if _, err := watchCached.Load(context.Background(), 12); err != nil {
		t.Fatalf("观看历史路应成功: %v", err)
	}
	assertSignalTTL(t, mr, "assistant:signal:watch:12")
	if mr.Exists("assistant:signal:favorite:12") {
		t.Fatal("收藏路失败不应写入缓存")
	}

	favorite.err = nil
	favorite.signals = &vo.FavoriteSignals{ProgramIds: []int64{34}}
	if _, err := favoriteCached.Load(context.Background(), 12); err != nil {
		t.Fatalf("收藏路重试应成功: %v", err)
	}
	if favorite.calls != 2 || watch.calls != 1 {
		t.Errorf("两路调用次数错误: favorite=%d watch=%d", favorite.calls, watch.calls)
	}
}
