package coord

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/adapter"
)

const pendingValue = "pending"

// IdempotencyGuardImpl 短窗口幂等守卫，键模板由用例层拼接
type IdempotencyGuardImpl struct {
	rdb *redis.Client
}

var _ adapter.IdempotencyGuard = (*IdempotencyGuardImpl)(nil)

// NewIdempotencyGuard 构造幂等守卫
func NewIdempotencyGuard(rdb *redis.Client) *IdempotencyGuardImpl {
	return &IdempotencyGuardImpl{rdb: rdb}
}

// TryAcquire 短窗口幂等守卫：原子占位 → 执行 compute → JSON 持久化 → 命中时反序列化到 result
func (s *IdempotencyGuardImpl) TryAcquire(ctx context.Context, key string, ttl time.Duration,
	result any, compute func() error) (acquired bool, err error) {
	// result 必须为指针，保证后续 Unmarshal 可写入
	if result == nil || reflect.ValueOf(result).Kind() != reflect.Ptr {
		return false, fmt.Errorf("幂等结果必须为非 nil 指针，实际 %T", result)
	}
	// 原子占位
	ok, err := s.rdb.SetNX(ctx, key, pendingValue, ttl).Result()
	if err != nil {
		return false, fmt.Errorf("幂等占位 %s: %w", key, err)
	}

	if ok {
		// 首次请求 → 执行业务
		if err := compute(); err != nil {
			// 业务失败，清除占位
			if delErr := s.rdb.Del(ctx, key).Err(); delErr != nil {
				return true, fmt.Errorf("清除幂等占位 %s: %w", key, delErr)
			}
			return true, err
		}
		// 序列化 result 持久化
		data, err := json.Marshal(result)
		if err != nil {
			return true, fmt.Errorf("序列化幂等结果: %w", err)
		}
		if err := s.rdb.Set(ctx, key, data, ttl).Err(); err != nil {
			return true, fmt.Errorf("保存幂等结果 %s: %w", key, err)
		}
		return true, nil
	}

	// 已有占位 → 读回
	raw, err := s.rdb.Get(ctx, key).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return false, common.ErrConcurrent // 已过期
		}
		return false, fmt.Errorf("读取幂等结果 %s: %w", key, err)
	}

	if raw == pendingValue {
		return false, common.ErrConcurrent // 首次请求仍在处理
	}

	// 反序列化到 result
	if err := json.Unmarshal([]byte(raw), result); err != nil {
		return false, fmt.Errorf("反序列化幂等结果: %w", err)
	}
	return false, nil
}
