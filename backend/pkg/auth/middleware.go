package auth

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/swiftbit/ticketing-platform/pkg/common"
)

const (
	bearerPrefix    = "Bearer " // Authorization 头前缀
	minSecretLength = 8         // 鉴权密钥最小长度
)

// ValidateSecret 校验鉴权密钥：为空或长度不足时返回 error，供各服务启动期 fail-fast
func ValidateSecret(secret string) error {
	if strings.TrimSpace(secret) == "" {
		return errors.New("鉴权密钥不能为空")
	}
	if len(secret) < minSecretLength {
		return fmt.Errorf("鉴权密钥长度不能小于 %d", minSecretLength)
	}
	return nil
}

// TokenValidator 登录态校验端口：验签通过后按用户标识与完整令牌核对登录态存储
type TokenValidator interface {
	Validate(ctx context.Context, userId int64, token string) error
}

// middlewareConfig 中间件可选配置
type middlewareConfig struct {
	validator TokenValidator // 登录态校验器，nil 表示不查询存储
}

// Option 中间件可选配置函数
type Option func(*middlewareConfig)

// WithTokenValidator 注入登录态校验器；注入后验签通过时按用户标识与完整令牌核对存储，不一致返回 1004
func WithTokenValidator(v TokenValidator) Option {
	return func(c *middlewareConfig) {
		c.validator = v
	}
}

// Middleware 构造鉴权中间件：从 Authorization: Bearer 解析 HS256 令牌，要求令牌带过期时间、未过期且用户标识为正；
// 注入校验器时再按用户标识与完整令牌核对登录态存储；校验通过时把用户标识写入请求上下文，失败返回 1004/1005 统一信封
// 失败日志只记录原因，不记录令牌原文、Authorization 头与请求体
func Middleware(secret string, opts ...Option) func(http.HandlerFunc) http.HandlerFunc {
	cfg := &middlewareConfig{}
	for _, opt := range opts {
		opt(cfg)
	}
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			token, ok := bearerToken(r)
			if !ok {
				log.Printf("[auth] 鉴权失败: 未携带 Bearer 令牌")
				common.Error(w, common.ErrTokenInvalid)
				return
			}

			claims, err := VerifyToken(secret, token)
			if err != nil {
				if errors.Is(err, common.ErrTokenExpire) {
					log.Printf("[auth] 鉴权失败: 令牌已过期")
					common.Error(w, common.ErrTokenExpire)
					return
				}
				log.Printf("[auth] 鉴权失败: 令牌无效")
				common.Error(w, common.ErrTokenInvalid)
				return
			}
			if cfg.validator != nil {
				if err = cfg.validator.Validate(r.Context(), claims.UserId, token); err != nil {
					log.Printf("[auth] 鉴权失败: 登录态校验未通过")
					common.Error(w, common.ErrTokenInvalid)
					return
				}
			}

			next(w, r.WithContext(WithUserId(r.Context(), claims.UserId)))
		}
	}
}

// bearerToken 从 Authorization 头取 Bearer 令牌，缺失或格式不符返回 false
func bearerToken(r *http.Request) (string, bool) {
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(header) <= len(bearerPrefix) || !strings.EqualFold(header[:len(bearerPrefix)], bearerPrefix) {
		return "", false
	}
	token := strings.TrimSpace(header[len(bearerPrefix):])
	return token, token != ""
}
