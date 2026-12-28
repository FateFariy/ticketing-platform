package auth

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/swiftbit/ticketing-platform/pkg/common"
)

// Leeway 令牌校验的时钟容差，容忍签发与校验节点的时钟偏移。
// 同一常量同时决定令牌校验的接受窗口与登录态存储的写入有效期，
// 使「存储有效窗口」与「令牌校验接受窗口」一致，避免令牌在容差窗口内被误判为无效。
const Leeway = 30 * time.Second

// Issue 签发 HS256 令牌：载荷含用户标识与签发/过期时间，有效期由 ttl 指定，返回令牌原文
func Issue(secret string, userId int64, ttl time.Duration) (string, error) {
	now := time.Now()
	claims := Claims{
		UserId: userId,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
	if err != nil {
		return "", fmt.Errorf("签发用户 %d token: %w", userId, err)
	}
	return token, nil
}

// VerifyToken 校验服务端签发的 HS256 令牌：要求签名算法为 HS256、载荷带过期时间、用户标识为正且未过期（按包内时钟容差判定）。
// 过期返回 common.ErrTokenExpire，验签失败或载荷非法返回 common.ErrTokenInvalid。
// 鉴权中间件与刷新、登出端点共用该口径，避免各处各自设置容差导致同一令牌在不同端点的有效性判定不一致。
func VerifyToken(secret, token string) (*Claims, error) {
	claims := &Claims{}
	parsed, err := jwt.ParseWithClaims(token, claims, func(*jwt.Token) (any, error) {
		return []byte(secret), nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(Leeway),
	)
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, common.ErrTokenExpire
		}
		return nil, common.ErrTokenInvalid
	}
	if !parsed.Valid || claims.UserId <= 0 {
		return nil, common.ErrTokenInvalid
	}
	return claims, nil
}
