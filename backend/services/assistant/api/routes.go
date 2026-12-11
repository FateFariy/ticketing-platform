package api

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest"

	"github.com/swiftbit/ticketing-platform/pkg/auth"
)

// RegisterHandlers 注册 assistant 路由；六条路由全部为受保护端点，统一挂载公共鉴权中间件，
// 身份只由中间件从 Bearer 令牌解析并写入上下文；SSE 裸流与其余接口同由 HTTPServer 承接
func RegisterHandlers(server *rest.Server, srv HTTPServer, secret string) {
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
			Path:    "/preferences/:preferenceId",
			Handler: DeletePreferenceHandler(srv),
		},
	}
	server.AddRoutes(rest.WithMiddleware(auth.Middleware(secret), routes...), rest.WithPrefix("/api/v1"))
}
