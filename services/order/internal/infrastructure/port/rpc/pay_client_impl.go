package rpc

import (
	"context"

	"google.golang.org/grpc"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	paypb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/pay"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/adapter"
)

// PayClientImpl 通过 pay.InitiatePay 发起支付
type PayClientImpl struct {
	client paypb.PayClient
}

var _ adapter.PayClient = (*PayClientImpl)(nil)

// NewPayClientImpl 构造支付客户端
func NewPayClientImpl(client paypb.PayClient) *PayClientImpl {
	return &PayClientImpl{client: client}
}

// NewPayClientFromConn 从出站连接构造支付客户端，供 bootstrap 使用
func NewPayClientFromConn(conn *grpc.ClientConn) *PayClientImpl {
	return NewPayClientImpl(paypb.NewPayClient(conn))
}

// InitiatePay 发起支付，业务码非 0 原样上抛，传输失败映射为不可用
func (c *PayClientImpl) InitiatePay(ctx context.Context, orderNo int64, amount, channel string) (string, string, error) {
	resp, err := c.client.InitiatePay(ctx, &paypb.InitiatePayReq{
		OrderNo: orderNo, Amount: amount, Channel: channel,
	})
	if err != nil {
		return "", "", common.ErrUnavailable.Wrap(err)
	}
	if resp.GetCode() != 0 {
		return "", "", common.FromCode(int(resp.GetCode()), resp.GetMsg())
	}
	return resp.GetPayUrl(), resp.GetTradeNo(), nil
}
