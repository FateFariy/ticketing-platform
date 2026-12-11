package api

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest"
)

// RegisterHandlers 注册订单 RESTful 路由，公共前缀 /api/v1 由 rest.WithPrefix 统一挂载
func RegisterHandlers(server *rest.Server, srv HTTPServer) {
	server.AddRoutes([]rest.Route{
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
	}, rest.WithPrefix("/api/v1"))
}
