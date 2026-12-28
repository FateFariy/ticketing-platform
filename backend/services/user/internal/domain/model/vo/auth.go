// Package vo 定义 user 域的领域传输对象
package vo

// LoginResult 登录成功结果：UserId、昵称、头像地址、短效 access token 与长效 refresh token
type LoginResult struct {
	UserId       int64  // 用户 ID
	Name         string // 用户昵称
	AvatarUrl    string // 头像地址
	AccessToken  string // access token
	RefreshToken string // refresh token
}
