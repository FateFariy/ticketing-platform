package search

import (
	"context"
	"testing"
	"time"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// signalFakeWishlist 收藏端口替身
type signalFakeWishlist struct {
	signals *vo.FavoriteSignals
	delay   time.Duration
}

var _ adapter.WishlistClient = (*signalFakeWishlist)(nil)

func (f *signalFakeWishlist) ListWishlist(ctx context.Context, _ string, _ int32) (*vo.FavoriteSignals, error) {
	if f.delay > 0 {
		select {
		case <-time.After(f.delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return f.signals, nil
}

// signalFakeWatch 观看历史端口替身
type signalFakeWatch struct {
	signals *vo.WatchSignals
	delay   time.Duration
}

var _ adapter.WatchHistoryClient = (*signalFakeWatch)(nil)

func (f *signalFakeWatch) ListWatchedPrograms(ctx context.Context, _ string, _ int32) (*vo.WatchSignals, error) {
	if f.delay > 0 {
		select {
		case <-time.After(f.delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return f.signals, nil
}

// signalFakePrograms 节目属性端口替身
type signalFakePrograms struct {
	hits  []*vo.ProgramHit
	calls int
}

var _ adapter.ProgramQueryClient = (*signalFakePrograms)(nil)

func (f *signalFakePrograms) SearchPrograms(_ context.Context, _ *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
	return nil, nil
}

func (f *signalFakePrograms) ListPrograms(_ context.Context, _ []int64) ([]*vo.ProgramHit, error) {
	f.calls++
	return f.hits, nil
}

// signalFakeCache 信号缓存替身
type signalFakeCache struct {
	favorite *vo.FavoriteSignals
	watch    *vo.WatchSignals
	hit      bool
	saves    int
	savedFav *vo.FavoriteSignals
	savedWch *vo.WatchSignals
}

var _ adapter.SignalCache = (*signalFakeCache)(nil)

func (f *signalFakeCache) Load(_ context.Context, _ string) (*vo.FavoriteSignals, *vo.WatchSignals, bool) {
	if !f.hit {
		return nil, nil, false
	}
	return f.favorite, f.watch, true
}

func (f *signalFakeCache) Save(_ context.Context, _ string, favorite *vo.FavoriteSignals, watch *vo.WatchSignals) {
	f.saves++
	f.savedFav = favorite
	f.savedWch = watch
}

// signalHit 构造带艺人、类型与上架状态的节目
func signalHit(programId int64, listed bool) *vo.ProgramHit {
	return &vo.ProgramHit{
		ProgramId: programId,
		Listed:    listed,
		Artists:   []string{"周深"},
		Genres:    []string{"话剧"},
	}
}

// TestSignalLoader_BothAvailable 验证两路并行拉取后按节目归约艺人、类型并回写缓存
func TestSignalLoader_BothAvailable(t *testing.T) {
	programs := &signalFakePrograms{hits: []*vo.ProgramHit{signalHit(1, true), signalHit(2, true)}}
	cache := &signalFakeCache{}
	loader := NewSignalLoader(&SignalLoaderDeps{
		Wishlist:     &signalFakeWishlist{signals: &vo.FavoriteSignals{ProgramIds: []int64{1}}},
		WatchHistory: &signalFakeWatch{signals: &vo.WatchSignals{ProgramIds: []int64{2}}},
		Programs:     programs,
		Cache:        cache,
	})

	signals := loader.Load(context.Background(), "u-1")
	if signals.Favorite == nil || signals.Watch == nil {
		t.Fatalf("两路均可用时应返回非 nil 信号: %+v", signals)
	}
	if len(signals.Favorite.Artists) != 1 || signals.Favorite.Artists[0] != "周深" {
		t.Fatalf("收藏艺人未补齐: %+v", signals.Favorite)
	}
	if len(signals.Watch.Genres) != 1 || signals.Watch.Genres[0] != "话剧" {
		t.Fatalf("历史类型未补齐: %+v", signals.Watch)
	}
	if programs.calls != 1 || cache.saves != 1 || cache.savedFav == nil || cache.savedWch == nil {
		t.Fatalf("应合并节目 ID 一次补齐并回写两路缓存: calls=%d saves=%d", programs.calls, cache.saves)
	}
}

// TestSignalLoader_EmptyListIsAvailable 验证可用但空清单保持非 nil 且不补齐、不误判不可用
func TestSignalLoader_EmptyListIsAvailable(t *testing.T) {
	programs := &signalFakePrograms{}
	cache := &signalFakeCache{}
	loader := NewSignalLoader(&SignalLoaderDeps{
		Wishlist: &signalFakeWishlist{signals: &vo.FavoriteSignals{ProgramIds: []int64{}}},
		Programs: programs,
		Cache:    cache,
	})

	signals := loader.Load(context.Background(), "u-1")
	if signals.Favorite == nil {
		t.Fatalf("空清单必须是非 nil 的可用信号")
	}
	if len(signals.Favorite.Artists) != 0 || signals.Watch != nil {
		t.Fatalf("空清单不应补齐出艺人，未配置的一路应为 nil: %+v", signals)
	}
	if programs.calls != 0 {
		t.Fatalf("没有节目 ID 时不应补齐属性，实际调用 %d 次", programs.calls)
	}
	if cache.saves != 1 || cache.savedFav == nil || cache.savedWch != nil {
		t.Fatalf("应只回写可用一路: %+v", cache)
	}
}

// TestSignalLoader_OneRouteUnavailable 验证单路不可用不影响另一路
func TestSignalLoader_OneRouteUnavailable(t *testing.T) {
	loader := NewSignalLoader(&SignalLoaderDeps{
		WatchHistory: &signalFakeWatch{signals: &vo.WatchSignals{ProgramIds: []int64{2}}},
		Programs:     &signalFakePrograms{hits: []*vo.ProgramHit{signalHit(2, true)}},
	})

	signals := loader.Load(context.Background(), "u-1")
	if signals.Favorite != nil {
		t.Fatalf("未配置的收藏路必须为 nil")
	}
	if signals.Watch == nil || len(signals.Watch.ProgramIds) != 1 {
		t.Fatalf("观看历史路应可用: %+v", signals.Watch)
	}
}

// TestSignalLoader_TimeoutIsolated 验证单路超时按不可用降级且不阻塞另一路
func TestSignalLoader_TimeoutIsolated(t *testing.T) {
	loader := NewSignalLoader(&SignalLoaderDeps{
		Wishlist:     &signalFakeWishlist{signals: &vo.FavoriteSignals{ProgramIds: []int64{1}}, delay: 200 * time.Millisecond},
		WatchHistory: &signalFakeWatch{signals: &vo.WatchSignals{ProgramIds: []int64{2}}},
		Programs:     &signalFakePrograms{hits: []*vo.ProgramHit{signalHit(2, true)}},
		Timeout:      30 * time.Millisecond,
	})

	started := time.Now()
	signals := loader.Load(context.Background(), "u-1")
	if elapsed := time.Since(started); elapsed > 150*time.Millisecond {
		t.Fatalf("单路超时不应阻塞整体，实际耗时 %v", elapsed)
	}
	if signals.Favorite != nil || signals.Watch == nil {
		t.Fatalf("超时路应为 nil、另一路应可用: %+v", signals)
	}
}

// TestSignalLoader_CacheHit 验证缓存命中直用且不再访问下游
func TestSignalLoader_CacheHit(t *testing.T) {
	cache := &signalFakeCache{
		hit:      true,
		favorite: &vo.FavoriteSignals{ProgramIds: []int64{1}},
		watch:    &vo.WatchSignals{ProgramIds: []int64{2}},
	}
	programs := &signalFakePrograms{}
	loader := NewSignalLoader(&SignalLoaderDeps{
		Wishlist:     &signalFakeWishlist{signals: &vo.FavoriteSignals{ProgramIds: []int64{9}}},
		WatchHistory: &signalFakeWatch{signals: &vo.WatchSignals{ProgramIds: []int64{9}}},
		Programs:     programs,
		Cache:        cache,
	})

	signals := loader.Load(context.Background(), "u-1")
	if signals.Favorite == nil || signals.Favorite.ProgramIds[0] != 1 {
		t.Fatalf("缓存未生效: %+v", signals)
	}
	if programs.calls != 0 || cache.saves != 0 {
		t.Fatalf("缓存命中不应访问下游或回写: calls=%d saves=%d", programs.calls, cache.saves)
	}
}

// TestSignalLoader_DropsUnlisted 验证未上架节目被剔除，可用信号仍是空结构
func TestSignalLoader_DropsUnlisted(t *testing.T) {
	loader := NewSignalLoader(&SignalLoaderDeps{
		Wishlist: &signalFakeWishlist{signals: &vo.FavoriteSignals{ProgramIds: []int64{1}}},
		Programs: &signalFakePrograms{hits: []*vo.ProgramHit{signalHit(1, false)}},
	})

	signals := loader.Load(context.Background(), "u-1")
	if signals.Favorite == nil {
		t.Fatalf("可用但无有效节目时应返回非 nil 空结构")
	}
	if len(signals.Favorite.ProgramIds) != 0 || len(signals.Favorite.Artists) != 0 {
		t.Fatalf("未上架节目应被剔除: %+v", signals.Favorite)
	}
}
