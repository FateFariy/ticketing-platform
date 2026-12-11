package api

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest"

	"github.com/swiftbit/ticketing-platform/pkg/auth"
)

// RegisterHandlers 注册订单 RESTful 路由：order 没有公开端点，六条路由统一挂身份鉴权中间件，
// 用户标识由中间件写入上下文，公共前缀 /api/v1 由 rest.WithPrefix 统一挂载
func RegisterHandlers(server *rest.Server, srv HTTPServer, secret string) {
	routes := []rest.Route{
		{
			Method:  http.MethodPost,
			Path:    "/orders",
			Handler: CreateOrderHandler(srv),
		},
		{
			Method:  http.MethodGet,
			Path:    "/orders",
			Handler: ListOrdersHandler(srv),
		},
		{
			Method:  http.MethodGet,
			Path:    "/orders/:orderNo",
			Handler: GetOrderHandler(srv),
		},
		{
			Method:  http.MethodPost,
			Path:    "/orders/:orderNo/pay",
			Handler: PayOrderHandler(srv),
		},
		{
			Method:  http.MethodPost,
			Path:    "/orders/:orderNo/cancel",
			Handler: CancelOrderHandler(srv),
		},
		{
			Method:  http.MethodPost,
			Path:    "/orders/:orderNo/refund",
			Handler: RefundOrderHandler(srv),
		},
	}
	server.AddRoutes(rest.WithMiddleware(rest.Middleware(auth.Middleware(secret)), routes...),
		rest.WithPrefix("/api/v1"))
}
