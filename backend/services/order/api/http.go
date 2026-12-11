package api

import (
	"context"
	"net/http"

	"github.com/swiftbit/ticketing-platform/pkg/common"
)

// HTTPServer order 服务 HTTP 接入层接口
type HTTPServer interface {
	// CreateOrder 创建订单
	CreateOrder(ctx context.Context, req *CreateOrderReq) (*CreateOrderResp, error)

	// ListOrders 分页查询订单列表
	ListOrders(ctx context.Context, req *ListOrdersReq) (*ListOrdersResp, error)

	// GetOrder 根据订单号查询订单详情
	GetOrder(ctx context.Context, req *GetOrderReq) (*OrderResp, error)

	// PayOrder 发起支付，返回支付链接
	PayOrder(ctx context.Context, req *PayOrderReq) (*PayOrderResp, error)

	// CancelOrder 取消订单
	CancelOrder(ctx context.Context, req *CancelOrderReq) (*CancelOrderResp, error)

	// RefundOrder 主动退款
	RefundOrder(ctx context.Context, req *RefundOrderReq) (*RefundOrderResp, error)
}

// CreateOrderHandler POST /orders —— 创建订单
func CreateOrderHandler(srv HTTPServer) http.HandlerFunc {
	return common.BindHandler(srv.CreateOrder)
}

// ListOrdersHandler GET /orders —— 分页查询订单列表
func ListOrdersHandler(srv HTTPServer) http.HandlerFunc {
	return common.BindHandler(srv.ListOrders)
}

// GetOrderHandler GET /orders/:orderNo —— 订单详情
func GetOrderHandler(srv HTTPServer) http.HandlerFunc {
	return common.BindHandler(srv.GetOrder)
}

// PayOrderHandler POST /orders/:orderNo/pay —— 发起支付
func PayOrderHandler(srv HTTPServer) http.HandlerFunc {
	return common.BindHandler(srv.PayOrder)
}

// CancelOrderHandler POST /orders/:orderNo/cancel —— 取消订单
func CancelOrderHandler(srv HTTPServer) http.HandlerFunc {
	return common.BindHandler(srv.CancelOrder)
}

// RefundOrderHandler POST /orders/:orderNo/refund —— 主动退款
func RefundOrderHandler(srv HTTPServer) http.HandlerFunc {
	return common.BindHandler(srv.RefundOrder)
}
