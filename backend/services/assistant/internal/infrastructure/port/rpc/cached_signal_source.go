package rpc

import (
	"context"
	"fmt"

	"google.golang.org/grpc"

	orderpb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/order"
	userpb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/user"
	"github.com/swiftbit/ticketing-platform/pkg/infra/cache"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

const (
	favoriteSignalKeyTemplate = "assistant:signal:favorite:%d" // 收藏信号缓存键模板
	watchSignalKeyTemplate    = "assistant:signal:watch:%d"    // 观看历史信号缓存键模板
)

// CachedFavoriteSignalSource 收藏信号来源的缓存装饰器
type CachedFavoriteSignalSource struct {
	adapter.FavoriteSignalSource
	cache *cache.Client
}

var _ adapter.FavoriteSignalSource = (*CachedFavoriteSignalSource)(nil)

// NewCachedFavoriteSignalSource 从出站连接构造带缓存的收藏信号来源
func NewCachedFavoriteSignalSource(conn *grpc.ClientConn, programs adapter.ProgramQueryClient,
	limit int, cli *cache.Client) *CachedFavoriteSignalSource {
	return newCachedFavoriteSignalSource(newFavoriteSignalSource(userpb.NewUserClient(conn), programs, limit), cli)
}

// newCachedFavoriteSignalSource 用给定来源构造装饰器，供装配与单测复用
func newCachedFavoriteSignalSource(source adapter.FavoriteSignalSource,
	cli *cache.Client) *CachedFavoriteSignalSource {
	return &CachedFavoriteSignalSource{FavoriteSignalSource: source, cache: cli}
}

// Load 优先读缓存，未命中时回源并写入归约结果；回源失败不写缓存
func (c *CachedFavoriteSignalSource) Load(ctx context.Context, userId int64) (*vo.FavoriteSignals, error) {
	key := fmt.Sprintf(favoriteSignalKeyTemplate, userId)
	return takeSignal(ctx, c.cache, key, func() (*vo.FavoriteSignals, error) {
		return c.FavoriteSignalSource.Load(ctx, userId)
	})
}

// CachedWatchSignalSource 观看历史信号来源的缓存装饰器
type CachedWatchSignalSource struct {
	adapter.WatchSignalSource
	cache *cache.Client
}

var _ adapter.WatchSignalSource = (*CachedWatchSignalSource)(nil)

// NewCachedWatchSignalSource 从出站连接构造带缓存的观看历史信号来源
func NewCachedWatchSignalSource(conn *grpc.ClientConn, programs adapter.ProgramQueryClient,
	limit int, cli *cache.Client) *CachedWatchSignalSource {
	return newCachedWatchSignalSource(newWatchSignalSource(orderpb.NewOrderClient(conn), programs, limit), cli)
}

// newCachedWatchSignalSource 用给定来源构造装饰器，供装配与单测复用
func newCachedWatchSignalSource(source adapter.WatchSignalSource, cli *cache.Client) *CachedWatchSignalSource {
	return &CachedWatchSignalSource{WatchSignalSource: source, cache: cli}
}

// Load 优先读缓存，未命中时回源并写入归约结果；回源失败不写缓存
func (c *CachedWatchSignalSource) Load(ctx context.Context, userId int64) (*vo.WatchSignals, error) {
	key := fmt.Sprintf(watchSignalKeyTemplate, userId)
	return takeSignal(ctx, c.cache, key, func() (*vo.WatchSignals, error) {
		return c.WatchSignalSource.Load(ctx, userId)
	})
}

// takeSignal 按用户读取单路归约信号，未命中回源并回填；Redis 故障时同单飞内回源，回源失败不写缓存
func takeSignal[T any](ctx context.Context, cli *cache.Client, key string,
	load func() (*T, error)) (*T, error) {
	var signal T
	err := cli.TakeCtxWithFallback(ctx, &signal, key, func(val any) error {
		loaded, err := load()
		if err != nil {
			return err
		}
		if loaded != nil {
			*val.(*T) = *loaded
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &signal, nil
}
