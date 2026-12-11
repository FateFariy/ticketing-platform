// Package mq 实现 pay 服务对订单领域事件的消费与业务映射
package mq

import (
	"context"
	"fmt"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	orderpb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/order"
	mq "github.com/swiftbit/ticketing-platform/pkg/infra/rocketmq"
	"github.com/swiftbit/ticketing-platform/services/pay/internal/domain/logic"
)

// OrderEventConsumer 把订单关单与退款事实映射为支付渠道操作
type OrderEventConsumer struct {
	pay logic.PayLogic
}

// NewOrderEventConsumer 构造订单事件消费者
func NewOrderEventConsumer(pay logic.PayLogic) *OrderEventConsumer {
	return &OrderEventConsumer{pay: pay}
}

// Handle 解析事件并调用支付用例，返回 error 触发 RocketMQ 重试
func (c *OrderEventConsumer) Handle(ctx context.Context, message *mq.Message) error {
	envelope, ok := message.Payload.(*orderpb.OrderEventEnvelope)
	if !ok {
		return fmt.Errorf("订单事件 %s 类型错误: %T", message.EventId, message.Payload)
	}
	switch envelope.EventType {
	case "cancelled":
		payload := envelope.GetCancelled()
		if payload == nil || payload.GetPayChannel() == "" {
			return nil
		}
		if err := c.pay.CancelPay(ctx, envelope.OrderNo, payload.GetPayChannel()); err != nil {
			return fmt.Errorf("订单 %d 关闭支付单失败: %w", envelope.OrderNo, err)
		}
	case "refunded":
		payload := envelope.GetRefunded()
		if payload == nil || payload.GetPayChannel() == "" || payload.GetAmount() == "" {
			return fmt.Errorf("订单 %d 退款事件缺少渠道或金额", envelope.OrderNo)
		}
		amount, err := common.NewFromString(payload.GetAmount())
		if err != nil {
			return fmt.Errorf("订单 %d 退款金额非法: %w", envelope.OrderNo, common.ErrInvalidParam)
		}
		if err := c.pay.RefundPay(ctx, envelope.OrderNo, amount, payload.GetPayChannel()); err != nil {
			return fmt.Errorf("订单 %d 发起退款失败: %w", envelope.OrderNo, err)
		}
	}
	return nil
}
