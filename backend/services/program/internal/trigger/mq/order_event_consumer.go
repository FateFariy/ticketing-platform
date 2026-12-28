// Package mq 实现 program 服务对订单领域事件的消费与业务映射
package mq

import (
	"context"
	"fmt"

	orderpb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/order"
	mq "github.com/swiftbit/ticketing-platform/pkg/infra/rocketmq"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/logic"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/vo"
)

// OrderEventConsumer 把订单事实映射为座位库存目标态操作
type OrderEventConsumer struct {
	inventory logic.SeatInventoryLogic
}

// NewOrderEventConsumer 构造订单事件消费者
func NewOrderEventConsumer(inventory logic.SeatInventoryLogic) *OrderEventConsumer {
	if inventory == nil {
		panic("[program] 订单事件消费者需要座位库存逻辑")
	}
	return &OrderEventConsumer{inventory: inventory}
}

// Handle 解析事件并调用目标态幂等的库存操作，返回 error 触发 RocketMQ 重试
func (c *OrderEventConsumer) Handle(ctx context.Context, message *mq.Message) error {
	envelope, ok := message.Payload.(*orderpb.OrderEventEnvelope)
	if !ok {
		return fmt.Errorf("订单事件 %s 类型错误: %T", message.EventId, message.Payload)
	}
	input, ok := orderEventToSeatInput(envelope)
	if !ok {
		return nil
	}
	if _, err := c.inventory.OperateSeats(ctx, input); err != nil {
		return fmt.Errorf("订单 %d 处理 %s 座位操作失败: %w",
			envelope.OrderNo, envelope.EventType, err)
	}
	return nil
}

func orderEventToSeatInput(envelope *orderpb.OrderEventEnvelope) (*vo.OperateSeatsInput, bool) {
	var (
		seat    *orderpb.OrderEventSeat
		operate enum.SeatOperateType
	)
	switch envelope.EventType {
	case "cancelled":
		payload := envelope.GetCancelled()
		if payload == nil {
			return nil, false
		}
		seat, operate = payload.GetSeat(), enum.SeatOperateRelease
	case "paid":
		payload := envelope.GetPaid()
		if payload == nil {
			return nil, false
		}
		seat, operate = payload.GetSeat(), enum.SeatOperateConfirm
	case "refunded":
		payload := envelope.GetRefunded()
		if payload == nil {
			return nil, false
		}
		seat, operate = payload.GetSeat(), enum.SeatOperateRefund
	default:
		return nil, false
	}
	if seat == nil {
		return nil, false
	}
	return &vo.OperateSeatsInput{
		ProgramId:        seat.GetProgramId(),
		TicketCategoryId: seat.GetTicketCategoryId(),
		OrderNo:          seat.GetOrderNo(),
		UserId:           seat.GetUserId(),
		Status:           operate,
		SeatIds:          seat.GetSeatIds(),
	}, true
}
