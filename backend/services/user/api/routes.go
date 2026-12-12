package api

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest"
)

// RegisterHandlers 注册 user 服务的全部 HTTP 路由，分公开组与受保护组，公共前缀 /api/v1 由 rest.WithPrefix 统一挂载；
// middlewares 由装配层构造后传入，挂载到受保护组，nil 或空表示受保护组仅验签
func RegisterHandlers(server *rest.Server, srv HTTPServer, middlewares ...rest.Middleware) {
	// 公开组：未登录可注册/登录/刷新/登出；登出与刷新凭请求体中的 token 工作，不依赖身份上下文
	public := []rest.Route{
		{
			Method:  http.MethodPost,
			Path:    "/users",
			Handler: RegisterHandler(srv),
		},
		{
			Method:  http.MethodPost,
			Path:    "/users/login",
			Handler: LoginHandler(srv),
		},
		{
			Method:  http.MethodPost,
			Path:    "/users/refresh",
			Handler: RefreshHandler(srv),
		},
		{
			Method:  http.MethodPost,
			Path:    "/users/logout",
			Handler: LogoutHandler(srv),
		},
	}

	// 受保护组：用户归属一律取鉴权中间件写入上下文的身份，请求 DTO 不携带用户标识
	protected := []rest.Route{
		// 当前登录用户的账号信息端点
		{
			Method:  http.MethodGet,
			Path:    "/users/me",
			Handler: GetUserHandler(srv),
		},
		{
			Method:  http.MethodPut,
			Path:    "/users/me/password",
			Handler: UpdatePasswordHandler(srv),
		},

		// 购票人相关端点
		{
			Method:  http.MethodGet,
			Path:    "/ticket-users",
			Handler: ListTicketUserHandler(srv),
		},
		{
			Method:  http.MethodPost,
			Path:    "/ticket-users",
			Handler: AddTicketUserHandler(srv),
		},
		{
			Method:  http.MethodDelete,
			Path:    "/ticket-users/:ticketUserId",
			Handler: DeleteTicketUserHandler(srv),
		},

		// 收藏相关端点
		{
			Method:  http.MethodPost,
			Path:    "/wishlists",
			Handler: AddWishlistHandler(srv),
		},
		{
			Method:  http.MethodDelete,
			Path:    "/wishlists/:programId",
			Handler: DeleteWishlistHandler(srv),
		},
		{
			Method:  http.MethodGet,
			Path:    "/wishlists",
			Handler: ListWishlistHandler(srv),
		},
	}

	routes := append(public, rest.WithMiddlewares(middlewares, protected...)...)
	server.AddRoutes(routes, rest.WithPrefix("/api/v1"))
}
