package rpc

import (
	"context"

	"google.golang.org/grpc"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/order"
	"github.com/swiftbit/ticketing-platform/services/pay/internal/domain/adapter"
)

// OrderNotifierClient 通过 order.PayNotify 通知订单支付成功
type OrderNotifierClient struct {
	client pb.OrderClient
}

var _ adapter.OrderNotifier = (*OrderNotifierClient)(nil)

// NewOrderNotifierClient 构造订单通知客户端
func NewOrderNotifierClient(client pb.OrderClient) *OrderNotifierClient {
	return &OrderNotifierClient{client: client}
}

// NewOrderNotifierClientFromConn 从出站连接构造订单通知客户端，供 bootstrap 使用
func NewOrderNotifierClientFromConn(conn *grpc.ClientConn) *OrderNotifierClient {
	return NewOrderNotifierClient(pb.NewOrderClient(conn))
}

// NotifyPaid 以系统身份通知订单改状态，业务码非 0 原样上抛，传输失败映射为不可用
func (c *OrderNotifierClient) NotifyPaid(ctx context.Context, orderNo int64) error {
	resp, err := c.client.PayNotify(ctx, &pb.OrderIdentityReq{OrderNo: orderNo, UserId: 0})
	if err != nil {
		return common.ErrUnavailable.Wrap(err)
	}
	if resp.GetCode() != 0 {
		return common.FromCode(int(resp.GetCode()), resp.GetMsg())
	}
	return nil
}
