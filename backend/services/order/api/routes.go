package api

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest"
)

// RegisterHandlers 注册订单 RESTful 路由：order 没有公开端点，六条路由统一挂身份鉴权中间件，
// 中间件由装配层构造后传入，用户标识由中间件写入上下文，公共前缀 /api/v1 由 rest.WithPrefix 统一挂载
func RegisterHandlers(server *rest.Server, srv HTTPServer, middlewares ...rest.Middleware) {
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
	server.AddRoutes(rest.WithMiddlewares(middlewares, routes...), rest.WithPrefix("/api/v1"))
}
