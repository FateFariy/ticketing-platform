// Package grpc 实现 pay 服务的 gRPC handler：pb ↔ 领域调用编排 + 业务码透传
package grpc

import (
	"context"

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
	amount, err := common.NewFromString(req.GetAmount())
	if err != nil || req.GetOrderNo() <= 0 || req.GetChannel() == "" {
		return initiatePayError(common.ErrInvalidParam), nil
	}
	output, err := s.payLogic.InitiatePay(ctx, req.GetOrderNo(), amount, req.GetChannel())
	if err != nil {
		return initiatePayError(err), nil
	}
	return &pb.InitiatePayResp{Msg: "ok", PayUrl: output.PayUrl, TradeNo: output.TradeNo}, nil
}

// CancelPay 模拟关闭支付单，取消订单时同步关闭渠道支付单
func (s *PayRpcServer) CancelPay(ctx context.Context, req *pb.CancelPayReq) (*pb.CancelPayResp, error) {
	if req.GetOrderNo() <= 0 || req.GetChannel() == "" {
		return cancelPayError(common.ErrInvalidParam), nil
	}
	if err := s.payLogic.CancelPay(ctx, req.GetOrderNo(), req.GetChannel()); err != nil {
		return cancelPayError(err), nil
	}
	return &pb.CancelPayResp{Msg: "ok"}, nil
}

// RefundPay 模拟发起退款
func (s *PayRpcServer) RefundPay(ctx context.Context, req *pb.RefundPayReq) (*pb.RefundPayResp, error) {
	amount, err := common.NewFromString(req.GetAmount())
	if err != nil || req.GetOrderNo() <= 0 || req.GetChannel() == "" {
		return refundPayError(common.ErrInvalidParam), nil
	}
	if err = s.payLogic.RefundPay(ctx, req.GetOrderNo(), amount, req.GetChannel()); err != nil {
		return refundPayError(err), nil
	}
	return &pb.RefundPayResp{Msg: "ok"}, nil
}

// initiatePayError 把领域错误映射为发起支付响应的业务码与消息
func initiatePayError(err error) *pb.InitiatePayResp {
	code, msg := common.CodeMsg(err)
	return &pb.InitiatePayResp{Code: code, Msg: msg}
}

// cancelPayError 把领域错误映射为关单响应的业务码与消息
func cancelPayError(err error) *pb.CancelPayResp {
	code, msg := common.CodeMsg(err)
	return &pb.CancelPayResp{Code: code, Msg: msg}
}

// refundPayError 把领域错误映射为退款响应的业务码与消息
func refundPayError(err error) *pb.RefundPayResp {
	code, msg := common.CodeMsg(err)
	return &pb.RefundPayResp{Code: code, Msg: msg}
}
