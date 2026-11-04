package adapter

import (
	"context"
	"time"
)

// LoginStateStore 登录状态端口：承载登录错误计数与登录态缓存
type LoginStateStore interface {
	// CountLoginError 读取手机号当前连续登录错误次数；无记录返回 0
	CountLoginError(ctx context.Context, mobile string) (int64, error)

	// IncrLoginError 登录错误计数加一，首次计数时按 window 设置过期窗口
	IncrLoginError(ctx context.Context, mobile string, window time.Duration) error

	// ClearLoginError 清除手机号登录错误计数；无记录不报错
	ClearLoginError(ctx context.Context, mobile string) error

	// SaveLoginToken 写入用户登录态 token，ttl 后自动过期
	SaveLoginToken(ctx context.Context, UserId int64, token string, ttl time.Duration) error

	// RemoveLoginToken 删除用户登录态 token；无记录不报错
	RemoveLoginToken(ctx context.Context, UserId int64) error
}
