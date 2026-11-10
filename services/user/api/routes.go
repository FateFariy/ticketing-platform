package api

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest"
)

// RegisterHandlers 注册 user 服务的全部 HTTP 路由，公共前缀 /api/v1 由 rest.WithPrefix 统一挂载
func RegisterHandlers(server *rest.Server, srv HTTPServer) {
	server.AddRoutes([]rest.Route{
		// 用户账号相关端点
		{Method: http.MethodPost, Path: "/users", Handler: RegisterHandler(srv)},
		{Method: http.MethodPost, Path: "/users/login", Handler: LoginHandler(srv)},
		{Method: http.MethodPost, Path: "/users/logout", Handler: LogoutHandler(srv)},
		{Method: http.MethodGet, Path: "/users/:userId", Handler: GetUserHandler(srv)},
		{Method: http.MethodPut, Path: "/users/:userId/password", Handler: UpdatePasswordHandler(srv)},

		// 购票人相关端点
		{Method: http.MethodGet, Path: "/ticket-users", Handler: ListTicketUserHandler(srv)},
		{Method: http.MethodPost, Path: "/ticket-users", Handler: AddTicketUserHandler(srv)},
		{Method: http.MethodDelete, Path: "/ticket-users/:ticketUserId", Handler: DeleteTicketUserHandler(srv)},

		// 收藏相关端点
		{Method: http.MethodPost, Path: "/wishlists", Handler: AddWishlistHandler(srv)},
		{Method: http.MethodDelete, Path: "/wishlists/:programId", Handler: DeleteWishlistHandler(srv)},
		{Method: http.MethodGet, Path: "/wishlists", Handler: ListWishlistHandler(srv)},
	}, rest.WithPrefix("/api/v1"))
}
