package search

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

const (
	defaultSignalLimit   int = 20              // 默认单用户拉取条数
	defaultSignalTimeout     = 2 * time.Second // 单路行为信号拉取超时
)

// BehaviorSignals 本轮行为信号：nil 表示该路来源不可用，非 nil 表示可用（可能为空清单）
type BehaviorSignals struct {
	Favorite *vo.FavoriteSignals `json:"favorite,omitempty"` // 收藏信号
	Watch    *vo.WatchSignals    `json:"watch,omitempty"`    // 观看历史信号
}

// SignalLoader 行为信号加载：两路并行、单路超时不影响另一路、缓存命中直用
// Wishlist 与 WatchHistory 为 nil 表示该路来源不可用
type SignalLoader struct {
	Wishlist     adapter.WishlistClient     // 收藏清单
	WatchHistory adapter.WatchHistoryClient // 观看历史
	Programs     adapter.ProgramQueryClient // 节目属性补齐
	Cache        adapter.SignalCache        // 按用户缓存，可为 nil
	Limit        int                        // 单路拉取条数
	MaxLimit     int                        // 拉取条数上限
	Timeout      time.Duration              // 单路超时
}

// NewSignalLoader 构造行为信号加载器；programs 为空属于装配期错误。
// Wishlist、WatchHistory、Cache 为 nil 表示该路来源不可用；limit/maxLimit/timeout 非正则取默认值。
func NewSignalLoader(
	wishlist adapter.WishlistClient,
	watchHistory adapter.WatchHistoryClient,
	programs adapter.ProgramQueryClient,
	cache adapter.SignalCache,
	limit, maxLimit int,
	timeout time.Duration,
) *SignalLoader {
	if limit <= 0 {
		limit = defaultSignalLimit
	}
	if maxLimit > 0 && limit > maxLimit {
		limit = maxLimit
	}
	if timeout <= 0 {
		timeout = defaultSignalTimeout
	}
	return &SignalLoader{
		Wishlist:     wishlist,
		WatchHistory: watchHistory,
		Programs:     programs,
		Cache:        cache,
		Limit:        limit,
		MaxLimit:     maxLimit,
		Timeout:      timeout,
	}
}

// Load 加载本轮行为信号：nil 表示该路来源不可用，非 nil 空结构表示可用但清单为空
func (l *SignalLoader) Load(ctx context.Context, userId int64) *BehaviorSignals {
	if userId == 0 {
		return &BehaviorSignals{}
	}
	if l.Cache != nil {
		if favorite, watch, ok := l.Cache.Load(ctx, userId); ok {
			return &BehaviorSignals{Favorite: favorite, Watch: watch}
		}
	}

	var (
		wg       sync.WaitGroup
		favorite *vo.FavoriteSignals
		watch    *vo.WatchSignals
	)
	if l.Wishlist != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			callCtx, cancel := context.WithTimeout(ctx, l.Timeout)
			defer cancel()
			signals, err := l.Wishlist.ListWishlist(callCtx, userId, l.Limit)
			if err != nil {
				logx.Errorf("assistant 拉取收藏信号失败，按不可用降级: %v", err)
				return
			}
			favorite = signals
		}()
	}
	if l.WatchHistory != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			callCtx, cancel := context.WithTimeout(ctx, l.Timeout)
			defer cancel()
			signals, err := l.WatchHistory.ListWatchedPrograms(callCtx, userId, l.Limit)
			if err != nil {
				logx.Errorf("assistant 拉取观看历史失败，按不可用降级: %v", err)
				return
			}
			watch = signals
		}()
	}
	wg.Wait()

	if favorite == nil && watch == nil {
		return &BehaviorSignals{}
	}

	programIds := slices.Clone(favorite.Ids())
	programIds = append(programIds, watch.Ids()...)
	programIds = utils.Distinct(programIds, func(id int64) int64 { return id })

	byId := make(map[int64]*vo.ProgramHit, len(programIds))
	if len(programIds) > 0 {
		listCtx, cancel := context.WithTimeout(ctx, l.Timeout)
		hits, err := l.Programs.ListPrograms(listCtx, programIds)
		cancel()
		if err != nil {
			logx.Errorf("assistant 补齐行为信号节目属性失败，两路按不可用降级: %v", err)
			return &BehaviorSignals{}
		}
		for _, hit := range hits {
			if hit != nil && hit.Listed {
				byId[hit.ProgramId] = hit
			}
		}
	}

	reducedFavorite := favorite.Reduce(byId)
	reducedWatch := watch.Reduce(byId)
	if l.Cache != nil {
		l.Cache.Save(ctx, userId, reducedFavorite, reducedWatch)
	}
	return &BehaviorSignals{Favorite: reducedFavorite, Watch: reducedWatch}
}
