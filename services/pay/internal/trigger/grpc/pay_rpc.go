// Package grpc 实现 pay 服务的 gRPC handler：pb ↔ 领域调用编排 + 业务码透传
package grpc

import (
	"context"
	"strconv"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/pay"
	"github.com/swiftbit/ticketing-platform/services/pay/internal/domain/logic"
)

// PayRpcServer 实现支付 gRPC 服务
type PayRpcServer struct {
	pb.UnimplementedPayServer

	payLogic logic.PayLogic
}

var _ pb.PayServer = (*PayRpcServer)(nil)

// NewPayRpcServer 构造 gRPC handler
func NewPayRpcServer(payLogic logic.PayLogic) *PayRpcServer {
	return &PayRpcServer{payLogic: payLogic}
}

// InitiatePay 模拟发起第三方支付，返回支付链接与交易号
func (s *PayRpcServer) InitiatePay(ctx context.Context, req *pb.InitiatePayReq) (*pb.InitiatePayResp, error) {
	payUrl, err := s.payLogic.InitiatePay(ctx, req.GetOrderNo(), req.GetAmount(), req.GetChannel())
	if err != nil {
		code, msg := common.CodeMsg(err)
		return &pb.InitiatePayResp{Code: code, Msg: msg}, nil
	}
	return &pb.InitiatePayResp{Msg: "ok", PayUrl: payUrl, TradeNo: strconv.FormatInt(req.GetOrderNo(), 10)}, nil
}

// PayNotify 模拟渠道回调，通知订单流转状态
func (s *PayRpcServer) PayNotify(ctx context.Context, req *pb.PayNotifyReq) (*pb.PayNotifyResp, error) {
	if err := s.payLogic.PayNotify(ctx, req.GetTradeNo()); err != nil {
		code, msg := common.CodeMsg(err)
		return &pb.PayNotifyResp{Code: code, Msg: msg}, nil
	}
	return &pb.PayNotifyResp{Msg: "ok"}, nil
}

// CancelPay 模拟关闭支付单，取消订单时同步关闭渠道支付单
func (s *PayRpcServer) CancelPay(ctx context.Context, req *pb.CancelPayReq) (*pb.CancelPayResp, error) {
	if err := s.payLogic.CancelPay(ctx, req.GetOrderNo(), req.GetChannel()); err != nil {
		code, msg := common.CodeMsg(err)
		return &pb.CancelPayResp{Code: code, Msg: msg}, nil
	}
	return &pb.CancelPayResp{Msg: "ok"}, nil
}

// RefundPay 模拟发起退款
func (s *PayRpcServer) RefundPay(ctx context.Context, req *pb.RefundPayReq) (*pb.RefundPayResp, error) {
	if err := s.payLogic.RefundPay(ctx, req.GetOrderNo(), req.GetAmount(), req.GetChannel()); err != nil {
		code, msg := common.CodeMsg(err)
		return &pb.RefundPayResp{Code: code, Msg: msg}, nil
	}
	return &pb.RefundPayResp{Msg: "ok"}, nil
}
