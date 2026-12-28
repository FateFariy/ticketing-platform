// Package cache 提供全仓共享的 JSON 缓存读取组件，统一单飞、负缓存与抖动 TTL 语义。
// 组件基于 go-zero core/stores/cache 与 syncx 单飞实现，只暴露读取与未命中判定。
package cache

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/zeromicro/go-zero/core/jsonx"
	"github.com/zeromicro/go-zero/core/logx"
	gzcache "github.com/zeromicro/go-zero/core/stores/cache"
	gzredis "github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/core/syncx"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
)

// ErrNotFound 缓存未命中哨兵；回源函数返回该错误时写入负缓存，读取负缓存占位符时同样返回该错误。
var ErrNotFound = errors.New("缓存未命中")

// Options 缓存组件构造选项
type Options struct {
	Name           string        // 缓存实例名，用于统计指标
	Expiry         time.Duration // 命中值过期时间，实际生效值为其 ±5% 抖动
	NotFoundExpiry time.Duration // 负缓存过期时间
}

// queryError 回源错误包装，用于区分 Redis 故障与回源失败
type queryError struct {
	err error
}

// Error 返回原始回源错误文本
func (e *queryError) Error() string { return e.err.Error() }

// Unwrap 暴露原始回源错误
func (e *queryError) Unwrap() error { return e.err }

// Client 缓存读取客户端，屏蔽 go-zero 缓存接口的其余方法
type Client struct {
	cache   gzcache.Cache
	barrier syncx.SingleFlight // 与缓存节点共享的单飞，用于故障回源
	Expiry  time.Duration
}

// New 构造缓存客户端：仅支持 Redis DB 0，连接或探活失败返回 error
func New(conf infra.RedisConf, opts Options) (*Client, error) {
	// go-zero 缓存客户端固定使用 DB 0，非 0 配置会在错误的库上读写，直接拒绝
	if conf.DB != 0 {
		return nil, fmt.Errorf("缓存组件仅支持 Redis DB 0，当前配置为 %d", conf.DB)
	}

	rds, err := gzredis.NewRedis(gzredis.RedisConf{
		Type: "node",
		Host: conf.Addr,
		User: conf.Username,
		Pass: conf.Password,
	})
	if err != nil {
		return nil, fmt.Errorf("连接缓存 Redis %s: %w", conf.Addr, err)
	}
	if !rds.Ping() {
		return nil, fmt.Errorf("缓存 Redis 探活失败: %s", conf.Addr)
	}

	barrier := syncx.NewSingleFlight()
	return &Client{
		cache: gzcache.NewNode(rds, barrier, gzcache.NewStat(opts.Name),
			ErrNotFound,
			gzcache.WithExpiry(opts.Expiry),
			gzcache.WithNotFoundExpiry(opts.NotFoundExpiry),
		),
		barrier: barrier,
		Expiry:  opts.Expiry,
	}, nil
}

// TakeCtx 优先读缓存，未命中时调用 query 回源并回填；Redis 故障直接返回错误，不回源
func (c *Client) TakeCtx(ctx context.Context, val any, key string, query func(val any) error) error {
	return c.cache.TakeCtx(ctx, val, key, query)
}

// TakeCtxWithFallback 优先读缓存，未命中时回源并回填；Redis 读取失败时在同一单飞内回源，回填失败不影响返回值
func (c *Client) TakeCtxWithFallback(ctx context.Context, val any, key string, query func(val any) error) error {
	err := c.cache.TakeCtx(ctx, val, key, func(v any) error {
		if queryErr := query(v); queryErr != nil {
			return &queryError{err: queryErr}
		}
		return nil
	})
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	if c.IsNotFound(err) {
		return err
	}
	var queryErr *queryError
	if errors.As(err, &queryErr) {
		return queryErr.err
	}
	return c.takeWithFallback(ctx, val, key, query)
}

// takeWithFallback Redis 读取失败后的回源路径：结果序列化后交给同键等待方，回填采用 best-effort
func (c *Client) takeWithFallback(ctx context.Context, val any, key string, query func(val any) error) error {
	data, err := c.barrier.Do(key, func() (any, error) {
		if queryErr := query(val); queryErr != nil {
			return nil, queryErr
		}
		raw, err := jsonx.Marshal(val)
		if err != nil {
			return nil, err
		}
		if err = c.cache.SetWithExpireCtx(ctx, key, val, c.Expiry); err != nil {
			logx.WithContext(ctx).Errorf("回填缓存失败 key=%q: %v", key, err)
		}
		return raw, nil
	})
	if err != nil {
		return err
	}
	return jsonx.Unmarshal(data.([]byte), val)
}

// IsNotFound 判断错误是否为缓存未命中哨兵
func (c *Client) IsNotFound(err error) bool {
	return c.cache.IsNotFound(err)
}
