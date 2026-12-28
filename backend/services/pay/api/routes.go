package api

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest"
)

// RegisterHandlers 注册 pay 服务的公开回调路由；健康检查由 go-zero DevServer 提供，不在此声明；
// 服务业务前缀 /api/v1/pay 由 rest.WithPrefix 统一挂载
func RegisterHandlers(server *rest.Server, srv HTTPServer) {
	// 公开：支付渠道回调由渠道方调用，按渠道签名校验，不挂用户鉴权
	routes := []rest.Route{
		{
			Method:  http.MethodPost,
			Path:    "/:channel/notify",
			Handler: PayNotifyHandler(srv),
		},
	}
	server.AddRoutes(routes, rest.WithPrefix("/api/v1/pay"))
}
