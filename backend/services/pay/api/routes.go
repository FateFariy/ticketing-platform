package api

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest"
)

// RegisterHandlers 注册 pay 服务的公开回调路由；健康检查由 go-zero DevServer 提供，不在此声明
func RegisterHandlers(server *rest.Server, srv HTTPServer) {
	server.AddRoutes(publicRoutes(srv), rest.WithPrefix("/api/v1"))
}

// publicRoutes 公开：支付渠道回调由渠道方调用，按渠道签名校验，不挂用户鉴权
func publicRoutes(srv HTTPServer) []rest.Route {
	return []rest.Route{
		{
			Method:  http.MethodPost,
			Path:    "/pay/:channel/notify",
			Handler: PayNotifyHandler(srv),
		},
	}
}
