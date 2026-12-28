package search

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// signalFakeFavorite 收藏信号来源替身
type signalFakeFavorite struct {
	signals *vo.FavoriteSignals
	delay   time.Duration
	err     error
	calls   int
}

var _ adapter.FavoriteSignalSource = (*signalFakeFavorite)(nil)

func (f *signalFakeFavorite) Load(ctx context.Context, _ int64) (*vo.FavoriteSignals, error) {
	f.calls++
	if f.delay > 0 {
		select {
		case <-time.After(f.delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if f.err != nil {
		return nil, f.err
	}
	return f.signals, nil
}

// signalFakeWatch 观看历史信号来源替身
type signalFakeWatch struct {
	signals *vo.WatchSignals
	delay   time.Duration
	err     error
	calls   int
}

var _ adapter.WatchSignalSource = (*signalFakeWatch)(nil)

func (f *signalFakeWatch) Load(ctx context.Context, _ int64) (*vo.WatchSignals, error) {
	f.calls++
	if f.delay > 0 {
		select {
		case <-time.After(f.delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if f.err != nil {
		return nil, f.err
	}
	return f.signals, nil
}

// TestSignalLoader_BothAvailable 验证两路并行加载后各自返回归约结果
func TestSignalLoader_BothAvailable(t *testing.T) {
	loader := NewSignalLoader(
		&signalFakeFavorite{signals: &vo.FavoriteSignals{ProgramIds: []int64{1}, Artists: []string{"周深"}}},
		&signalFakeWatch{signals: &vo.WatchSignals{ProgramIds: []int64{2}, Genres: []string{"话剧"}}},
		0,
	)
	signals := loader.Load(context.Background(), 1001)
	if signals.Favorite == nil || signals.Watch == nil {
		t.Fatalf("两路均可用时应返回非 nil 信号: %+v", signals)
	}
	if len(signals.Favorite.Artists) != 1 || len(signals.Watch.Genres) != 1 {
		t.Fatalf("归约结果透传错误: %+v", signals)
	}
}

// TestSignalLoader_EmptyListIsAvailable 验证可用但空清单保持非 nil
func TestSignalLoader_EmptyListIsAvailable(t *testing.T) {
	loader := NewSignalLoader(
		&signalFakeFavorite{signals: &vo.FavoriteSignals{ProgramIds: []int64{}}},
		nil,
		0,
	)
	signals := loader.Load(context.Background(), 1001)
	if signals.Favorite == nil || len(signals.Favorite.ProgramIds) != 0 || signals.Watch != nil {
		t.Fatalf("空清单应可用、未配置的一路应为 nil: %+v", signals)
	}
}

// TestSignalLoader_OneRouteUnavailable 验证未配置的一路不影响另一路
func TestSignalLoader_OneRouteUnavailable(t *testing.T) {
	loader := NewSignalLoader(nil, &signalFakeWatch{signals: &vo.WatchSignals{ProgramIds: []int64{2}}}, 0)
	signals := loader.Load(context.Background(), 1001)
	if signals.Favorite != nil || signals.Watch == nil || len(signals.Watch.ProgramIds) != 1 {
		t.Fatalf("收藏路应不可用、观看历史路应可用: %+v", signals)
	}
}

// TestSignalLoader_SourceErrorIsolated 验证一路来源失败只降级该路
func TestSignalLoader_SourceErrorIsolated(t *testing.T) {
	loader := NewSignalLoader(
		&signalFakeFavorite{err: errors.New("收藏服务不可用")},
		&signalFakeWatch{signals: &vo.WatchSignals{ProgramIds: []int64{2}}},
		0,
	)
	signals := loader.Load(context.Background(), 1001)
	if signals.Favorite != nil || signals.Watch == nil {
		t.Fatalf("失败路应为 nil、另一路应可用: %+v", signals)
	}
}

// TestSignalLoader_TimeoutIsolated 验证单路超时按不可用降级且不阻塞另一路
func TestSignalLoader_TimeoutIsolated(t *testing.T) {
	loader := NewSignalLoader(
		&signalFakeFavorite{signals: &vo.FavoriteSignals{ProgramIds: []int64{1}}, delay: 200 * time.Millisecond},
		&signalFakeWatch{signals: &vo.WatchSignals{ProgramIds: []int64{2}}},
		30*time.Millisecond,
	)
	started := time.Now()
	signals := loader.Load(context.Background(), 1001)
	if elapsed := time.Since(started); elapsed > 150*time.Millisecond {
		t.Fatalf("单路超时不应阻塞整体，实际耗时 %v", elapsed)
	}
	if signals.Favorite != nil || signals.Watch == nil {
		t.Fatalf("超时路应为 nil、另一路应可用: %+v", signals)
	}
}

// TestSignalLoader_ZeroUserSkipsSources 验证用户 ID 为 0 时不加载任何来源
func TestSignalLoader_ZeroUserSkipsSources(t *testing.T) {
	favorite := &signalFakeFavorite{signals: &vo.FavoriteSignals{ProgramIds: []int64{1}}}
	watch := &signalFakeWatch{signals: &vo.WatchSignals{ProgramIds: []int64{2}}}
	loader := NewSignalLoader(favorite, watch, 0)
	signals := loader.Load(context.Background(), 0)
	if signals.Favorite != nil || signals.Watch != nil {
		t.Fatalf("用户 ID 为 0 应返回空信号: %+v", signals)
	}
	if favorite.calls != 0 || watch.calls != 0 {
		t.Errorf("用户 ID 为 0 不应调用来源: favorite=%d watch=%d", favorite.calls, watch.calls)
	}
}
