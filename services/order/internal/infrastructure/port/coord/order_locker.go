// Package coord 提供订单域分布式协调原语（分布式锁、幂等、延迟投递）的 Redis/MySQL 实现
package coord

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/go-redsync/redsync/v4"
	"github.com/go-redsync/redsync/v4/redis/goredis/v9"
	"github.com/redis/go-redis/v9"

	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/adapter"
)

// OrderLockerImpl 基于 go-redsync 的分布式锁，锁归属值由库内部生成并做 CAS 释放
type OrderLockerImpl struct {
	rs *redsync.Redsync
}

var _ adapter.OrderLocker = (*OrderLockerImpl)(nil)

// NewOrderLocker 构造订单锁
func NewOrderLocker(rdb *redis.Client) *OrderLockerImpl {
	return &OrderLockerImpl{rs: redsync.New(goredis.NewPool(rdb))}
}

// TryLock 非阻塞抢锁，ttl 到点自动释放；未抢到返回 ok=false 且 error 为 nil
func (s *OrderLockerImpl) TryLock(ctx context.Context, key string, ttl time.Duration) (adapter.OrderLock, bool, error) {
	mutex := s.rs.NewMutex(key, redsync.WithExpiry(ttl))
	if err := mutex.TryLockContext(ctx); err != nil {
		if isLockConflict(err) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("加锁 %s: %w", key, err)
	}
	return &orderLock{mutex: mutex}, true, nil
}

// orderLock 持有 redsync Mutex，释放依赖其内部归属值做 CAS 删除
type orderLock struct {
	mutex *redsync.Mutex
}

var _ adapter.OrderLock = (*orderLock)(nil)

// Unlock 锁已过期或已被他人持有时静默跳过，仅 Redis 传输失败上报
func (l *orderLock) Unlock(ctx context.Context) error {
	if _, err := l.mutex.UnlockContext(ctx); err != nil && !isLockConflict(err) {
		return fmt.Errorf("释放锁 %s: %w", l.mutex.Name(), err)
	}
	return nil
}

// isLockConflict 区分「锁被他人持有或已不再属于本人」与 Redis 通信失败
func isLockConflict(err error) bool {
	var taken *redsync.ErrTaken
	var nodeTaken *redsync.ErrNodeTaken
	return errors.Is(err, redsync.ErrFailed) || errors.Is(err, redsync.ErrLockAlreadyExpired) ||
		errors.As(err, &taken) || errors.As(err, &nodeTaken)
}
