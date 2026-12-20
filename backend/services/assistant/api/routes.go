package api

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest"
)

// RegisterHandlers 注册 assistant 路由；八条路由全部为受保护端点，鉴权中间件由装配层构造后传入；
// 身份只由中间件从 Bearer 令牌解析并写入上下文；SSE 裸流与其余接口同由 HTTPServer 承接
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
			Method:  http.MethodPost,
			Path:    "/runs/:runId/cancel",
			Handler: CancelRunHandler(srv),
		},
		{
			Method:  http.MethodGet,
			Path:    "/conversations",
			Handler: ListConversationsHandler(srv),
		},
		{
			Method:  http.MethodGet,
			Path:    "/conversations/:conversationId/messages",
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
	server.AddRoutes(rest.WithMiddlewares(middlewares, routes...), rest.WithPrefix("/api/v1"))
}
