package auth

import "context"

// userIdKey 身份上下文的私有键类型，避免与其他包同名键冲突
type userIdKey struct{}

// WithUserId 把已校验的用户标识写入 ctx，仅由鉴权中间件调用
func WithUserId(ctx context.Context, userId int64) context.Context {
	return context.WithValue(ctx, userIdKey{}, userId)
}

// UserIdFrom 从 ctx 取出用户标识；未写入或非正值返回 false
func UserIdFrom(ctx context.Context) (int64, bool) {
	userId, ok := ctx.Value(userIdKey{}).(int64)
	if !ok || userId <= 0 {
		return 0, false
	}
	return userId, true
}
