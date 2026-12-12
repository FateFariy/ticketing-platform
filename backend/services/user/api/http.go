// Package api 定义 user 服务的 HTTP 协议层
package api

import (
	"context"
	"net/http"

	"github.com/swiftbit/ticketing-platform/pkg/common"
)

// HTTPServer HTTP 协议层的业务接口，方法签名统一为 ctx + 请求 DTO -> 响应 DTO, error；无数据体的接口仅返回 error
type HTTPServer interface {
	// Register 用户注册
	Register(ctx context.Context, req *RegisterReq) (*RegisterResp, error)

	// Login 用户登录
	Login(ctx context.Context, req *LoginReq) (*LoginResp, error)

	// Refresh 凭 refresh token 换发新 access token
	Refresh(ctx context.Context, req *RefreshReq) (*RefreshResp, error)

	// Logout 用户登出
	Logout(ctx context.Context, req *LogoutReq) error

	// GetUser 查询当前登录用户信息
	GetUser(ctx context.Context) (*GetUserResp, error)

	// UpdatePassword 修改密码
	UpdatePassword(ctx context.Context, req *UpdatePasswordReq) error

	// AddTicketUser 新增购票人
	AddTicketUser(ctx context.Context, req *AddTicketUserReq) (*AddTicketUserResp, error)

	// ListTicketUser 查询当前登录用户名下购票人列表
	ListTicketUser(ctx context.Context) (*ListTicketUserResp, error)

	// DeleteTicketUser 删除购票人
	DeleteTicketUser(ctx context.Context, req *DeleteTicketUserReq) error

	// AddWishlist 添加节目收藏
	AddWishlist(ctx context.Context, req *AddWishlistReq) error

	// DeleteWishlist 取消节目收藏
	DeleteWishlist(ctx context.Context, req *DeleteWishlistReq) error

	// ListWishlist 查询收藏节目清单
	ListWishlist(ctx context.Context, req *ListWishlistReq) (*ListWishlistResp, error)
}

// RegisterHandler POST /user/register —— 用户注册
func RegisterHandler(srv HTTPServer) http.HandlerFunc { return common.BindHandler(srv.Register) }

// LoginHandler POST /user/login —— 用户登录
func LoginHandler(srv HTTPServer) http.HandlerFunc { return common.BindHandler(srv.Login) }

// RefreshHandler POST /users/refresh —— 凭 refresh token 换发新 access token
func RefreshHandler(srv HTTPServer) http.HandlerFunc { return common.BindHandler(srv.Refresh) }

// LogoutHandler POST /user/logout —— 用户登出
func LogoutHandler(srv HTTPServer) http.HandlerFunc { return common.BindErrHandler(srv.Logout) }

// GetUserHandler GET /users/me —— 当前登录用户信息，无请求参数
func GetUserHandler(srv HTTPServer) http.HandlerFunc {
	return common.BindNoReqHandler(srv.GetUser)
}

// UpdatePasswordHandler POST /user/update/password —— 修改登录密码
func UpdatePasswordHandler(srv HTTPServer) http.HandlerFunc {
	return common.BindErrHandler(srv.UpdatePassword)
}

// AddTicketUserHandler POST /ticket/user/add —— 新增购票人
func AddTicketUserHandler(srv HTTPServer) http.HandlerFunc {
	return common.BindHandler(srv.AddTicketUser)
}

// ListTicketUserHandler GET /ticket-users —— 当前登录用户购票人列表，无请求参数
func ListTicketUserHandler(srv HTTPServer) http.HandlerFunc {
	return common.BindNoReqHandler(srv.ListTicketUser)
}

// DeleteTicketUserHandler POST /ticket/user/delete —— 删除购票人
func DeleteTicketUserHandler(srv HTTPServer) http.HandlerFunc {
	return common.BindErrHandler(srv.DeleteTicketUser)
}

// AddWishlistHandler POST /wishlists —— 添加节目收藏
func AddWishlistHandler(srv HTTPServer) http.HandlerFunc {
	return common.BindErrHandler(srv.AddWishlist)
}

// DeleteWishlistHandler DELETE wishlists/:programId —— 取消节目收藏
func DeleteWishlistHandler(srv HTTPServer) http.HandlerFunc {
	return common.BindErrHandler(srv.DeleteWishlist)
}

// ListWishlistHandler GET wishlists —— 收藏节目清单
func ListWishlistHandler(srv HTTPServer) http.HandlerFunc {
	return common.BindHandler(srv.ListWishlist)
}
