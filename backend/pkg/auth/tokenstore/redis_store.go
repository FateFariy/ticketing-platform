package tokenstore

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/swiftbit/ticketing-platform/pkg/auth"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
)

// RedisStore 基于 Redis 的登录态存储实现，双令牌各占一个 key
type RedisStore struct {
	rdb *redis.Client
}

// 编译期断言：实现登录态存储端口
var _ Store = (*RedisStore)(nil)

// NewRedisStore 构造基于 Redis 的登录态存储
func NewRedisStore(rdb *redis.Client) *RedisStore {
	return &RedisStore{rdb: rdb}
}

// SaveSession 原子写入用户的 access 与 refresh 双令牌，两个 key 在同一 Lua 脚本内先后写入；
// 写入时长在令牌自身有效期上叠加鉴权时钟容差，使存储有效窗口与令牌校验接受窗口一致
func (s *RedisStore) SaveSession(ctx context.Context, userId int64, accessToken string, accessTTL time.Duration, refreshToken string, refreshTTL time.Duration) error {
	keys := []string{accessKey(userId), refreshKey(userId)}
	args := []any{accessToken, storeTTLMillis(accessTTL), refreshToken, storeTTLMillis(refreshTTL)}
	if err := saveSessionLua.Run(ctx, s.rdb, keys, args...).Err(); err != nil {
		return fmt.Errorf("缓存用户 %d 登录态: %w", userId, err)
	}
	return nil
}

// RefreshAccess 原子换发 access token：refresh 令牌与登录态缓存不一致时返回 ErrRefreshMismatch；
// access 令牌所在 key 仍有剩余有效期时复用原值，key 已过期或缺失才写入新签发的令牌
func (s *RedisStore) RefreshAccess(ctx context.Context, userId int64, refreshToken, newAccessToken string, accessTTL time.Duration) (string, error) {
	keys := []string{accessKey(userId), refreshKey(userId)}
	args := []any{refreshToken, newAccessToken, storeTTLMillis(accessTTL)}
	result, err := refreshAccessLua.Run(ctx, s.rdb, keys, args...).Result()
	if err != nil {
		return "", fmt.Errorf("刷新用户 %d access token: %w", userId, err)
	}
	values, ok := result.([]any)
	if !ok || len(values) < 2 {
		return "", fmt.Errorf("刷新用户 %d access token: 脚本返回值不完整", userId)
	}
	code, err := utils.MustConvert[int64](values[0])
	if err != nil {
		return "", fmt.Errorf("刷新用户 %d access token: 解析脚本业务码: %w", userId, err)
	}
	if code != 0 {
		return "", ErrRefreshMismatch
	}
	token, ok := values[1].(string)
	if !ok || token == "" {
		return "", fmt.Errorf("刷新用户 %d access token: 脚本未返回令牌", userId)
	}
	return token, nil
}

// GetAccess 读取用户的 access token；key 不存在返回空串与 nil error
func (s *RedisStore) GetAccess(ctx context.Context, userId int64) (string, error) {
	token, err := s.rdb.Get(ctx, accessKey(userId)).Result()
	if errors.Is(err, redis.Nil) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("读取用户 %d access token: %w", userId, err)
	}
	return token, nil
}

// RemoveSession 原子删除用户的 access 与 refresh 双令牌
func (s *RedisStore) RemoveSession(ctx context.Context, userId int64) error {
	if err := s.rdb.Del(ctx, accessKey(userId), refreshKey(userId)).Err(); err != nil && !errors.Is(err, redis.Nil) {
		return fmt.Errorf("清除用户 %d 登录态: %w", userId, err)
	}
	return nil
}

// accessKey 拼接用户的 access token key
func accessKey(userId int64) string {
	return AccessKeyPrefix + strconv.FormatInt(userId, 10)
}

// refreshKey 拼接用户的 refresh token key
func refreshKey(userId int64) string {
	return RefreshKeyPrefix + strconv.FormatInt(userId, 10)
}

// storeTTLMillis 把令牌自身有效期折算为登录态存储的写入时长：叠加鉴权时钟容差，
// 使存储有效窗口与令牌校验的接受窗口一致；且不低于 1 毫秒以免 Redis 拒绝过期参数
func storeTTLMillis(tokenTTL time.Duration) int64 {
	return max((tokenTTL + auth.Leeway).Milliseconds(), 1)
}
