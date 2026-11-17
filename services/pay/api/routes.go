package api

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest"
)

// RegisterHandlers 注册 pay 业务路由；健康检查由 go-zero DevServer 提供，不在此声明
func RegisterHandlers(server *rest.Server, srv HTTPServer) {
	server.AddRoutes([]rest.Route{
		{
			Method:  http.MethodPost,
			Path:    "/pay/:channel/notify",
			Handler: PayNotifyHandler(srv),
		},
	}, rest.WithPrefix("/api/v1"))
}
