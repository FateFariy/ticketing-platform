// Package vo 定义 user 域的领域传输对象
package vo

// LoginResult 登录成功结果：UserId、短效 access token 与长效 refresh token
type LoginResult struct {
	UserId       int64  // 用户 ID
	AccessToken  string // access token
	RefreshToken string // refresh token
}
