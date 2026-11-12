package handler

import (
	"context"
	"net/http"
	"strings"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	errorx "github.com/swiftbit/ticketing-platform/services/assistant/internal/error"
)

// IdentityHeader 用户身份请求头
const IdentityHeader = "X-User-Id"

// identityKey 仅用于承载已校验用户身份的上下文键，不与 adapter.ConversationContext 耦合
type identityKey struct{}

// WithIdentity 将已校验的用户身份写入 ctx（仅由 IdentityMiddleware 写入）
func WithIdentity(ctx context.Context, userId string) context.Context {
	return context.WithValue(ctx, identityKey{}, userId)
}

// IdentityFrom 从 ctx 取出用户身份；未命中返回 false
func IdentityFrom(ctx context.Context) (string, bool) {
	userId, ok := ctx.Value(identityKey{}).(string)
	return userId, ok
}

// IdentityMiddleware 从 X-User-Id 解析用户身份写入 ctx；缺失返回 7002
func IdentityMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userId := strings.TrimSpace(r.Header.Get(IdentityHeader))
		if userId == "" {
			common.Error(w, errorx.ErrIdentityRequired)
			return
		}
		next(w, r.WithContext(WithIdentity(r.Context(), userId)))
	}
}
