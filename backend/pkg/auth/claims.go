// Package auth 提供全仓共享的 HTTP 身份鉴权：Bearer token 校验、身份上下文注入与统一鉴权错误
package auth

import "github.com/golang-jwt/jwt/v5"

// Claims 鉴权令牌载荷：用户标识与标准签发/过期时间，签发端与校验端共用同一结构
type Claims struct {
	UserId int64 `json:"userId"` // 用户标识，必须为正整数
	jwt.RegisteredClaims
}
