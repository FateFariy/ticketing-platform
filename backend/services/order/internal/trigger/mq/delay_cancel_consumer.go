package mq

import (
	"context"
	"errors"
	"fmt"

	orderpb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/order"
	"github.com/swiftbit/ticketing-platform/pkg/infra/rocketmq"
	errorx "github.com/swiftbit/ticketing-platform/services/order/internal/error"
)

// OrderCanceler 延迟取消消费所需的订单取消能力
type OrderCanceler interface {
	CancelOrder(ctx context.Context, orderNo int64) error
}

// DelayCancelConsumer 消费定时消息并按订单号执行幂等取消
type DelayCancelConsumer struct {
	orders OrderCanceler
}

// NewDelayCancelConsumer 构造延迟取消消费者
func NewDelayCancelConsumer(orders OrderCanceler) *DelayCancelConsumer {
	return &DelayCancelConsumer{orders: orders}
}

// Handle 按订单号取消；投递时刻由 broker 保证，瞬时错误返回 Failure 触发重试
func (c *DelayCancelConsumer) Handle(ctx context.Context, message *rocketmq.Message) error {
	if message == nil {
		return errors.New("延迟取消消息不能为空")
	}
	payload, ok := message.Payload.(*orderpb.OrderDelayCancel)
	if !ok || payload == nil {
		return fmt.Errorf("延迟取消消息类型错误: %T", message.Payload)
	}
	orderNo := payload.GetOrderNo()
	if err := c.orders.CancelOrder(ctx, orderNo); isCancelTerminal(err) {
		return nil
	} else if err != nil {
		return fmt.Errorf("订单 %d 延迟取消失败: %w", orderNo, err)
	}
	return nil
}

func isCancelTerminal(err error) bool {
	return err == nil || errors.Is(err, errorx.ErrOrderNotFound) || errors.Is(err, errorx.ErrOrderStatusInvalid)
}
