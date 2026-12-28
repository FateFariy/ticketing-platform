package tokenstore

import (
	"context"

	"github.com/swiftbit/ticketing-platform/pkg/auth"
	"github.com/swiftbit/ticketing-platform/pkg/common"
)

// Validator 按登录态存储核验令牌，供鉴权中间件注入
type Validator struct {
	store Store
}

// 编译期断言：实现鉴权中间件的登录态校验端口
var _ auth.TokenValidator = (*Validator)(nil)

// NewValidator 构造登录态校验器，存储实现由装配层注入
func NewValidator(store Store) *Validator {
	return &Validator{store: store}
}

// Validate 读取该用户的 access token，与请求令牌完全一致时返回 nil，否则返回「token 无效」
func (v *Validator) Validate(ctx context.Context, userId int64, token string) error {
	cached, err := v.store.GetAccess(ctx, userId)
	if err != nil {
		return err
	}
	if cached == "" || cached != token {
		return common.ErrTokenInvalid
	}
	return nil
}
