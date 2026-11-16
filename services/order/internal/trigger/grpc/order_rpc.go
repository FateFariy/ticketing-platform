// Package grpc 实现 order 服务的 gRPC handler：pb ↔ 领域调用编排 + 业务码透传
package grpc

import (
	"context"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/order"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/logic"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
)

const listStatusAll int32 = -1 // 列表查询全部状态

// OrderRpcServer 实现订单 gRPC 服务，范围外 RPC 由 Unimplemented 提供默认实现
type OrderRpcServer struct {
	pb.UnimplementedOrderServer

	orderLogic logic.TicketOrderLogic
}

var _ pb.OrderServer = (*OrderRpcServer)(nil)

// NewOrderRpcServer 构造 gRPC handler
func NewOrderRpcServer(orderLogic logic.TicketOrderLogic) *OrderRpcServer {
	return &OrderRpcServer{orderLogic: orderLogic}
}

// ListOrders 按状态过滤与 offset 分页返回订单列表，status 省略时返回全部状态
func (s *OrderRpcServer) ListOrders(ctx context.Context, req *pb.ListOrdersReq) (*pb.ListOrdersResp, error) {
	status := listStatusAll
	if req.Status != nil {
		status = req.GetStatus()
	}
	orders, err := s.orderLogic.ListOrders(ctx, req.GetUserId(), status, req.GetPage(), req.GetPageSize())
	if err != nil {
		return listError(err), nil
	}
	return &pb.ListOrdersResp{Msg: "ok", Orders: utils.Map(orders, toOrderItem)}, nil
}

// PayOrder 调 pay 发起支付，返回支付链接
func (s *OrderRpcServer) PayOrder(ctx context.Context, req *pb.PayOrderReq) (*pb.PayOrderResp, error) {
	payUrl, err := s.orderLogic.PayOrder(ctx, req.GetOrderNo())
	if err != nil {
		return payError(err), nil
	}
	return &pb.PayOrderResp{Msg: "ok", PayUrl: payUrl}, nil
}

// CancelOrder 取消订单
func (s *OrderRpcServer) CancelOrder(ctx context.Context, req *pb.OrderIdentityReq) (*pb.OrderResp, error) {
	if err := s.orderLogic.CancelOrder(ctx, req.GetOrderNo()); err != nil {
		return orderError(err), nil
	}
	return &pb.OrderResp{Msg: "ok", OrderNo: req.GetOrderNo(), Tickets: []*pb.OrderTicket{}}, nil
}

// PayNotify 支付回调幂等推进
func (s *OrderRpcServer) PayNotify(ctx context.Context, req *pb.OrderIdentityReq) (*pb.OrderResp, error) {
	if err := s.orderLogic.PayNotify(ctx, req.GetOrderNo()); err != nil {
		return orderError(err), nil
	}
	return &pb.OrderResp{Msg: "ok", OrderNo: req.GetOrderNo(), Tickets: []*pb.OrderTicket{}}, nil
}

// toOrderItem 把订单头转换为列表条目
func toOrderItem(order *entity.Order) *pb.OrderItem {
	return &pb.OrderItem{
		OrderNo:          order.OrderNo,
		ProgramId:        order.ProgramId,
		TicketCategoryId: order.TicketCategoryId,
		Status:           int32(order.OrderStatus),
		Price:            order.OrderPrice.StringFixed(2),
		CreatedAt:        utils.FormatDateTime(order.CreatedAt),
	}
}

// orderError 把领域错误映射为订单详情响应的业务码与消息
func orderError(err error) *pb.OrderResp {
	code, msg := common.CodeMsg(err)
	return &pb.OrderResp{Code: code, Msg: msg}
}

// listError 把领域错误映射为列表响应的业务码与消息
func listError(err error) *pb.ListOrdersResp {
	code, msg := common.CodeMsg(err)
	return &pb.ListOrdersResp{Code: code, Msg: msg}
}

// payError 把领域错误映射为支付响应的业务码与消息
func payError(err error) *pb.PayOrderResp {
	code, msg := common.CodeMsg(err)
	return &pb.PayOrderResp{Code: code, Msg: msg}
}
