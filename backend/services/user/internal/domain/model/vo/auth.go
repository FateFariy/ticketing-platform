// Package vo 定义 user 域的领域传输对象
package vo

// LoginResult 登录成功结果：UserId 与签发的 JWT
type LoginResult struct {
	UserId int64  // 用户 ID
	Token  string // JWT 令牌
}
