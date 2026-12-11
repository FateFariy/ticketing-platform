// Package cache 实现 user 域的缓存端口（登录错误计数与登录态）
package cache

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/adapter"
)

const (
	loginErrorKeyPrefix = "user:login:err:"   // 登录错误计数 key 前缀
	loginTokenKeyPrefix = "user:login:token:" // 登录态缓存 key 前缀
)

// LoginStateStoreImpl 基于 Redis 的 LoginStateStore 实现
type LoginStateStoreImpl struct {
	rdb *redis.Client
}

// 编译期断言：实现领域端口接口
var _ adapter.LoginStateStore = (*LoginStateStoreImpl)(nil)

// NewLoginStateStore 构造登录状态缓存
func NewLoginStateStore(rdb *redis.Client) *LoginStateStoreImpl {
	return &LoginStateStoreImpl{rdb: rdb}
}

// CountLoginError 读取手机号的登录错误计数；key 不存在视为 0
func (s *LoginStateStoreImpl) CountLoginError(ctx context.Context, mobile string) (int64, error) {
	cnt, err := s.rdb.Get(ctx, loginErrorKeyPrefix+mobile).Int64()
	if errors.Is(err, redis.Nil) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("读取登录错误计数 %s: %w", mobile, err)
	}
	return cnt, nil
}

// IncrLoginError 登录错误计数 +1；首次计数（返回值为 1）时设置窗口过期
func (s *LoginStateStoreImpl) IncrLoginError(ctx context.Context, mobile string, window time.Duration) error {
	key := loginErrorKeyPrefix + mobile
	cnt, err := s.rdb.Incr(ctx, key).Result()
	if err != nil {
		return fmt.Errorf("累加登录错误计数 %s: %w", mobile, err)
	}
	if cnt == 1 {
		if err = s.rdb.Expire(ctx, key, window).Err(); err != nil {
			return fmt.Errorf("设置登录错误计数窗口 %s: %w", mobile, err)
		}
	}
	return nil
}

// ClearLoginError 清除手机号的登录错误计数；key 不存在不报错
func (s *LoginStateStoreImpl) ClearLoginError(ctx context.Context, mobile string) error {
	if err := s.rdb.Del(ctx, loginErrorKeyPrefix+mobile).Err(); err != nil && !errors.Is(err, redis.Nil) {
		return fmt.Errorf("清除登录错误计数 %s: %w", mobile, err)
	}
	return nil
}

// SaveLoginToken 写入用户的登录态 token，并按 ttl 设置有效期
func (s *LoginStateStoreImpl) SaveLoginToken(ctx context.Context, UserId int64, token string, ttl time.Duration) error {
	if err := s.rdb.Set(ctx, loginTokenKeyPrefix+strconv.FormatInt(UserId, 10), token, ttl).Err(); err != nil {
		return fmt.Errorf("缓存用户 %d 登录态: %w", UserId, err)
	}
	return nil
}

// RemoveLoginToken 删除用户的登录态 token；key 不存在不报错
func (s *LoginStateStoreImpl) RemoveLoginToken(ctx context.Context, UserId int64) error {
	if err := s.rdb.Del(ctx, loginTokenKeyPrefix+strconv.FormatInt(UserId, 10)).Err(); err != nil && !errors.Is(err, redis.Nil) {
		return fmt.Errorf("清除用户 %d 登录态: %w", UserId, err)
	}
	return nil
}
