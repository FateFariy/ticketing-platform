package search

import (
	"context"
	"sync"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

const defaultSignalTimeout = 2 * time.Second // 单路行为信号拉取超时

// BehaviorSignals 本轮行为信号：nil 表示该路来源不可用，非 nil 表示可用（可能为空清单）
type BehaviorSignals struct {
	Favorite *vo.FavoriteSignals `json:"favorite,omitempty"` // 收藏信号
	Watch    *vo.WatchSignals    `json:"watch,omitempty"`    // 观看历史信号
}

// SignalLoader 行为信号加载：两路并行、单路超时不影响另一路
type SignalLoader struct {
	Favorite adapter.FavoriteSignalSource // 收藏信号来源，nil 表示该路不可用
	Watch    adapter.WatchSignalSource    // 观看历史信号来源，nil 表示该路不可用
	Timeout  time.Duration                // 单路超时，覆盖来源查询与节目属性补齐
}

// NewSignalLoader 构造行为信号加载器；两路来源为 nil 表示该路不可用，timeout 非正时取默认值
func NewSignalLoader(favorite adapter.FavoriteSignalSource, watch adapter.WatchSignalSource,
	timeout time.Duration) *SignalLoader {
	if timeout <= 0 {
		timeout = defaultSignalTimeout
	}
	return &SignalLoader{Favorite: favorite, Watch: watch, Timeout: timeout}
}

// Load 加载本轮行为信号：nil 表示该路来源不可用，非 nil 空结构表示可用但清单为空
func (l *SignalLoader) Load(ctx context.Context, userId int64) *BehaviorSignals {
	if userId == 0 {
		return &BehaviorSignals{}
	}
	var (
		wg       sync.WaitGroup
		favorite *vo.FavoriteSignals
		watch    *vo.WatchSignals
	)
	if l.Favorite != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			callCtx, cancel := context.WithTimeout(ctx, l.Timeout)
			defer cancel()
			signals, err := l.Favorite.Load(callCtx, userId)
			if err != nil {
				logx.Errorf("assistant 拉取收藏信号失败，按不可用降级: %v", err)
				return
			}
			favorite = signals
		}()
	}
	if l.Watch != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			callCtx, cancel := context.WithTimeout(ctx, l.Timeout)
			defer cancel()
			signals, err := l.Watch.Load(callCtx, userId)
			if err != nil {
				logx.Errorf("assistant 拉取观看历史失败，按不可用降级: %v", err)
				return
			}
			watch = signals
		}()
	}
	wg.Wait()
	return &BehaviorSignals{Favorite: favorite, Watch: watch}
}
