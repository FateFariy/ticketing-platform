// Package tokenstore 提供全仓共享的登录态存储：access 与 refresh 双令牌的原子读写删，
// 以及按用户标识与完整令牌核验登录态的校验器，供 user 签发、各服务鉴权共用。
package tokenstore

import (
	"context"
	"errors"
	"time"
)

const (
	AccessKeyPrefix  = "auth:session:access:"  // 登录态 access token 的平台级 key 前缀
	RefreshKeyPrefix = "auth:session:refresh:" // 登录态 refresh token 的平台级 key 前缀
)

// ErrRefreshMismatch refresh 令牌与登录态缓存不一致，或登录态已被销毁
var ErrRefreshMismatch = errors.New("refresh token 与登录态缓存不一致")

// Store 登录态存储端口：access 与 refresh 双令牌的原子读写删，按用户标识定位。
// TTL 参数为令牌自身的有效期，存储层写入时按鉴权时钟容差叠加后落库，
// 使「存储有效窗口」与「令牌校验接受窗口」一致，避免令牌在容差窗口内被误判为无效。
type Store interface {
	// SaveSession 原子写入用户的 access 与 refresh 双令牌，任一写入失败整体报错
	SaveSession(ctx context.Context, userId int64, accessToken string, accessTTL time.Duration, refreshToken string, refreshTTL time.Duration) error

	// RefreshAccess 原子换发 access token：refresh 令牌与登录态缓存不一致时返回 ErrRefreshMismatch；
	// access 令牌所在 key 仍有剩余有效期时复用原值（不覆盖登录态、不延长其有效期），key 已过期或缺失才写入新签发的令牌
	RefreshAccess(ctx context.Context, userId int64, refreshToken, newAccessToken string, accessTTL time.Duration) (string, error)

	// GetAccess 读取用户的 access token；无记录返回空串与 nil error
	GetAccess(ctx context.Context, userId int64) (string, error)

	// RemoveSession 原子删除用户的 access 与 refresh 双令牌；无记录不报错
	RemoveSession(ctx context.Context, userId int64) error
}
