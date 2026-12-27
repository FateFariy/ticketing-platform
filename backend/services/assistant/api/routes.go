package api

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest"
)

// RegisterHandlers 注册 assistant 服务的六条受保护路由；
// 鉴权中间件由装配层构造后在 RegisterHandlers 注入，身份只由中间件从 Bearer 令牌解析并写入上下文；
// 服务业务前缀 /api/v1/assistant 由 rest.WithPrefix 统一挂载
func RegisterHandlers(server *rest.Server, srv HTTPServer, middlewares ...rest.Middleware) {
	routes := []rest.Route{
		{
			Method:  http.MethodPost,
			Path:    "/runs",
			Handler: RunStreamHandler(srv),
		},
		{
			Method:  http.MethodGet,
			Path:    "/runs/:runId",
			Handler: GetRunHandler(srv),
		},
		{
			Method:  http.MethodGet,
			Path:    "/conversation/messages",
			Handler: ListMessagesHandler(srv),
		},
		{
			Method:  http.MethodGet,
			Path:    "/preferences",
			Handler: ListPreferencesHandler(srv),
		},
		{
			Method:  http.MethodDelete,
			Path:    "/preferences",
			Handler: ClearPreferencesHandler(srv),
		},
		{
			Method:  http.MethodDelete,
			Path:    "/preferences/batch",
			Handler: DeletePreferencesHandler(srv),
		},
	}
	server.AddRoutes(rest.WithMiddlewares(middlewares, routes...), rest.WithPrefix("/api/v1/assistant"))
}
