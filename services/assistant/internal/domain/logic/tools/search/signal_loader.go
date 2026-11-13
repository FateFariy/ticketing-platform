package search

import (
	"context"
	"sync"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

const (
	defaultSignalLimit   int32 = 20              // 默认单用户拉取条数
	defaultSignalTimeout       = 2 * time.Second // 单路行为信号拉取超时
)

// SignalLoaderDeps 行为信号加载依赖；Wishlist 与 WatchHistory 为 nil 表示该路来源不可用
type SignalLoaderDeps struct {
	Wishlist     adapter.WishlistClient     // 收藏清单
	WatchHistory adapter.WatchHistoryClient // 观看历史
	Programs     adapter.ProgramQueryClient // 节目属性补齐
	Cache        adapter.SignalCache        // 按用户缓存，可为 nil
	Limit        int32                      // 单路拉取条数
	MaxLimit     int32                      // 拉取条数上限
	Timeout      time.Duration              // 单路超时
}

// SignalLoader 行为信号加载：两路并行、单路超时不影响另一路、缓存命中直用
type SignalLoader struct {
	*SignalLoaderDeps
}

// NewSignalLoader 构造行为信号加载器；节目属性端口为空属于装配期错误
func NewSignalLoader(deps *SignalLoaderDeps) *SignalLoader {
	if deps == nil || deps.Programs == nil {
		panic("assistant: 行为信号加载器缺少节目检索端口")
	}
	limit := deps.Limit
	if limit <= 0 {
		limit = defaultSignalLimit
	}
	if deps.MaxLimit > 0 && limit > deps.MaxLimit {
		limit = deps.MaxLimit
	}
	timeout := deps.Timeout
	if timeout <= 0 {
		timeout = defaultSignalTimeout
	}
	deps.Limit = limit
	deps.Timeout = timeout
	return &SignalLoader{deps}
}

// Load 加载本轮行为信号：nil 表示该路来源不可用，非 nil 空结构表示可用但清单为空
func (l *SignalLoader) Load(ctx context.Context, userId string) *vo.BehaviorSignals {
	if userId == "" {
		return &vo.BehaviorSignals{}
	}
	if l.Cache != nil {
		if favorite, watch, ok := l.Cache.Load(ctx, userId); ok {
			return &vo.BehaviorSignals{Favorite: favorite, Watch: watch}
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
		return &vo.BehaviorSignals{}
	}

	programIds := make([]int64, 0)
	programIds = append(programIds, favoriteIds(favorite)...)
	programIds = append(programIds, watchIds(watch)...)
	programIds = utils.Distinct(programIds, func(id int64) int64 { return id })

	byId := make(map[int64]*vo.ProgramHit, len(programIds))
	if len(programIds) > 0 {
		listCtx, cancel := context.WithTimeout(ctx, l.Timeout)
		hits, err := l.Programs.ListPrograms(listCtx, programIds)
		cancel()
		if err != nil {
			logx.Errorf("assistant 补齐行为信号节目属性失败，两路按不可用降级: %v", err)
			return &vo.BehaviorSignals{}
		}
		for _, hit := range hits {
			if hit != nil && hit.Listed {
				byId[hit.ProgramId] = hit
			}
		}
	}

	reducedFavorite := reduceFavorite(favorite, byId)
	reducedWatch := reduceWatch(watch, byId)
	if l.Cache != nil {
		l.Cache.Save(ctx, userId, reducedFavorite, reducedWatch)
	}
	return &vo.BehaviorSignals{Favorite: reducedFavorite, Watch: reducedWatch}
}

// favoriteIds 取收藏节目 ID，不可用返回空
func favoriteIds(signals *vo.FavoriteSignals) []int64 {
	if signals == nil {
		return nil
	}
	return signals.ProgramIds
}

// watchIds 取观看历史节目 ID，不可用返回空
func watchIds(signals *vo.WatchSignals) []int64 {
	if signals == nil {
		return nil
	}
	return signals.ProgramIds
}

// reduceFavorite 按补齐后的节目归约收藏信号的艺人、类型与节目 ID；可用但无命中时返回空结构
func reduceFavorite(signals *vo.FavoriteSignals, byId map[int64]*vo.ProgramHit) *vo.FavoriteSignals {
	if signals == nil {
		return nil
	}
	reduced := &vo.FavoriteSignals{ProgramIds: []int64{}, Artists: []string{}, Genres: []string{}}
	for _, programId := range utils.Distinct(signals.ProgramIds, func(id int64) int64 { return id }) {
		if hit, ok := byId[programId]; ok {
			reduced.ProgramIds = append(reduced.ProgramIds, programId)
			reduced.Artists = append(reduced.Artists, hit.Artists...)
			reduced.Genres = append(reduced.Genres, hit.Genres...)
		}
	}
	reduced.Artists = utils.Distinct(reduced.Artists, func(value string) string { return value })
	reduced.Genres = utils.Distinct(reduced.Genres, func(value string) string { return value })
	return reduced
}

// reduceWatch 按补齐后的节目归约观看历史信号的艺人、类型与节目 ID；可用但无命中时返回空结构
func reduceWatch(signals *vo.WatchSignals, byId map[int64]*vo.ProgramHit) *vo.WatchSignals {
	if signals == nil {
		return nil
	}
	reduced := &vo.WatchSignals{ProgramIds: []int64{}, Artists: []string{}, Genres: []string{}}
	for _, programId := range utils.Distinct(signals.ProgramIds, func(id int64) int64 { return id }) {
		if hit, ok := byId[programId]; ok {
			reduced.ProgramIds = append(reduced.ProgramIds, programId)
			reduced.Artists = append(reduced.Artists, hit.Artists...)
			reduced.Genres = append(reduced.Genres, hit.Genres...)
		}
	}
	reduced.Artists = utils.Distinct(reduced.Artists, func(value string) string { return value })
	reduced.Genres = utils.Distinct(reduced.Genres, func(value string) string { return value })
	return reduced
}
