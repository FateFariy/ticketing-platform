package rpc

import (
	"context"

	"google.golang.org/grpc"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/pay"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/adapter"
)

// PayClientImpl 通过 pay.InitiatePay 发起支付
type PayClientImpl struct {
	client pb.PayClient
}

var _ adapter.PayClient = (*PayClientImpl)(nil)

// NewPayClientImpl 构造支付客户端
func NewPayClientImpl(client pb.PayClient) *PayClientImpl {
	return &PayClientImpl{client: client}
}

// NewPayClientFromConn 从出站连接构造支付客户端，供 bootstrap 使用
func NewPayClientFromConn(conn *grpc.ClientConn) *PayClientImpl {
	return NewPayClientImpl(pb.NewPayClient(conn))
}

// InitiatePay 发起支付，业务码非 0 原样上抛，传输失败映射为不可用
func (c *PayClientImpl) InitiatePay(ctx context.Context, orderNo int64, amount common.Decimal, channel string) (string, error) {
	resp, err := c.client.InitiatePay(ctx, &pb.InitiatePayReq{
		OrderNo: orderNo,
		Amount:  amount.StringFixed(2),
		Channel: channel,
	})
	if err != nil {
		return "", common.ErrUnavailable.Wrap(err)
	}
	if resp.GetCode() != 0 {
		return "", common.FromCode(int(resp.GetCode()), resp.GetMsg())
	}
	return resp.GetPayUrl(), nil
}

// CancelPay 关闭订单对应的支付单，业务码非 0 原样上抛，传输失败映射为不可用
func (c *PayClientImpl) CancelPay(ctx context.Context, orderNo int64, channel string) error {
	resp, err := c.client.CancelPay(ctx, &pb.CancelPayReq{
		OrderNo: orderNo,
		Channel: channel,
	})
	if err != nil {
		return common.ErrUnavailable.Wrap(err)
	}
	if resp.GetCode() != 0 {
		return common.FromCode(int(resp.GetCode()), resp.GetMsg())
	}
	return nil
}

// RefundPay 对订单发起全额退款，业务码非 0 原样上抛，传输失败映射为不可用
func (c *PayClientImpl) RefundPay(ctx context.Context, orderNo int64, amount common.Decimal, channel string) error {
	resp, err := c.client.RefundPay(ctx, &pb.RefundPayReq{
		OrderNo: orderNo,
		Amount:  amount.StringFixed(2),
		Channel: channel,
	})
	if err != nil {
		return common.ErrUnavailable.Wrap(err)
	}
	if resp.GetCode() != 0 {
		return common.FromCode(int(resp.GetCode()), resp.GetMsg())
	}
	return nil
}
