package coord

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/adapter"
)

const pendingValue = "pending"

// IdempotencyGuardImpl 下单入口幂等守卫，键模板由用例层拼接
type IdempotencyGuardImpl struct {
	rdb *redis.Client
}

var _ adapter.IdempotencyGuard = (*IdempotencyGuardImpl)(nil)

// NewIdempotencyGuard 构造下单幂等守卫
func NewIdempotencyGuard(rdb *redis.Client) *IdempotencyGuardImpl {
	return &IdempotencyGuardImpl{rdb: rdb}
}

// Acquire 窗口内首次请求返回 true，重复请求返回 false
func (s *IdempotencyGuardImpl) Acquire(ctx context.Context, key string, ttl time.Duration) (bool, error) {
	ok, err := s.rdb.SetNX(ctx, key, pendingValue, ttl).Result()
	if err != nil {
		return false, fmt.Errorf("下单幂等占位 %s: %w", key, err)
	}
	return ok, nil
}

// Save 把已生成的订单号写回幂等键，供重复请求返回一致结果
func (s *IdempotencyGuardImpl) Save(ctx context.Context, key string, orderNo int64, ttl time.Duration) error {
	if err := s.rdb.Set(ctx, key, strconv.FormatInt(orderNo, 10), ttl).Err(); err != nil {
		return fmt.Errorf("保存幂等结果 %s: %w", key, err)
	}
	return nil
}

// Load 读取窗口内已生成的订单号，未写入或已过期返回 0
func (s *IdempotencyGuardImpl) Load(ctx context.Context, key string) (int64, error) {
	value, err := s.rdb.Get(ctx, key).Result()
	if errors.Is(err, redis.Nil) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("读取幂等结果 %s: %w", key, err)
	}
	if value == pendingValue {
		return 0, nil
	}
	orderNo, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("解析幂等结果 %q: %w", value, err)
	}
	return orderNo, nil
}
