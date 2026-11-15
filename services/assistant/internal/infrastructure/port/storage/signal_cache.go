// Package storage 提供 assistant 域本域 Redis 缓存实现
package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

const (
	favoriteSignalKeyPrefix = "assistant:signal:favorite:" // 收藏信号 Key 前缀
	watchSignalKeyPrefix    = "assistant:signal:watch:"    // 观看历史信号 Key 前缀
)

// SignalCacheImpl 基于 Redis 的行为信号会话外缓存
type SignalCacheImpl struct {
	client *redis.Client
	ttl    time.Duration
}

var _ adapter.SignalCache = (*SignalCacheImpl)(nil)

// NewSignalCache 构造行为信号缓存
func NewSignalCache(client *redis.Client, ttl time.Duration) *SignalCacheImpl {
	return &SignalCacheImpl{client: client, ttl: ttl}
}

// Load 读取缓存；某一路键不存在或解析失败视为该路不可用，返回的第三值表示是否至少有一路可用
func (c *SignalCacheImpl) Load(ctx context.Context, userId int64) (*vo.FavoriteSignals, *vo.WatchSignals, bool) {
	favorite := loadSignal[vo.FavoriteSignals](ctx, c.client, cacheKey(favoriteSignalKeyPrefix, userId))
	watch := loadSignal[vo.WatchSignals](ctx, c.client, cacheKey(watchSignalKeyPrefix, userId))
	if favorite == nil && watch == nil {
		return nil, nil, false
	}
	return favorite, watch, true
}

// Save 回写缓存；不可用的一路传 nil 时删除旧值，避免陈旧可用信号
func (c *SignalCacheImpl) Save(ctx context.Context, userId int64, favorite *vo.FavoriteSignals, watch *vo.WatchSignals) {
	if favorite == nil && watch == nil {
		return
	}
	saveSignal(ctx, c.client, cacheKey(favoriteSignalKeyPrefix, userId), favorite, c.ttl)
	saveSignal(ctx, c.client, cacheKey(watchSignalKeyPrefix, userId), watch, c.ttl)
}

// loadSignal 读取并反序列化单个信号，任何失败都返回 nil 表示该路不可用
func loadSignal[T any](ctx context.Context, client *redis.Client, key string) *T {
	raw, err := client.Get(ctx, key).Bytes()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			logx.Errorf("assistant: 读取信号缓存 %s 失败: %v", key, err)
		}
		return nil
	}
	var signal T
	if err := json.Unmarshal(raw, &signal); err != nil {
		logx.Errorf("assistant: 解析信号缓存 %s 失败: %v", key, err)
		return nil
	}
	return &signal
}

// saveSignal 写入单个信号；signal 为 nil 时删除键，失败只记日志
func saveSignal[T any](ctx context.Context, client *redis.Client, key string, signal *T, ttl time.Duration) {
	if signal == nil {
		if err := client.Del(ctx, key).Err(); err != nil {
			logx.Errorf("assistant: 删除信号缓存 %s 失败: %v", key, err)
		}
		return
	}
	raw, err := json.Marshal(signal)
	if err != nil {
		logx.Errorf("assistant: 序列化信号缓存 %s 失败: %v", key, err)
		return
	}
	if err := client.Set(ctx, key, raw, ttl).Err(); err != nil {
		logx.Errorf("assistant: 写入信号缓存 %s 失败: %v", key, err)
	}
}

func cacheKey(prefix string, userId int64) string {
	return fmt.Sprintf("%s%d", prefix, userId)
}
