package api

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest"
)

// RegisterHandlers 注册 assistant 路由；SSE 裸流与其余接口同由 HTTPServer 承接，统一走统一信封
func RegisterHandlers(server *rest.Server, srv HTTPServer) {
	server.AddRoutes([]rest.Route{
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
	}, rest.WithPrefix("/api/v1"))
}
