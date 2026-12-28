// Package entity 定义订单领域实体
package entity

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/vo"
)

// OutboxMessage outbox 消息实体，作为 order 私有 outbox 的唯一真相源
type OutboxMessage struct {
	common.Model
	MessageId   string         `gorm:"column:message_id"`        // 消息业务唯一 ID
	MessageType enum.MsgType   `gorm:"column:message_type"`      // 消息类型
	Payload     common.JSON    `gorm:"column:payload;type:json"` // JSON 原文
	Status      enum.MsgStatus `gorm:"column:status"`            // 消息状态
	RetryCount  int8           `gorm:"column:retry_count"`       // 已重试次数
	NextRetryAt *time.Time     `gorm:"column:next_retry_at"`     // 下次投递时间，为空表示立即到期
}

// NewDelayCancelMessage 构造延迟取消消息，业务截止时间固化在 payload 中，不占用 next_retry_at
func NewDelayCancelMessage(payload *vo.DelayCancelPayload) *OutboxMessage {
	raw, _ := json.Marshal(payload)
	return &OutboxMessage{
		MessageId:   fmt.Sprintf("%d", payload.OrderNo),
		MessageType: enum.MsgTypeDelayCancel,
		Payload:     raw,
		Status:      enum.MsgStatusPending,
	}
}

// NewOrderCreatedMessage 构造创建订单消息，以 <orderNo>:Created 为 message_id，不设就绪闸门
func NewOrderCreatedMessage(payload *vo.CreateOrderPayload) *OutboxMessage {
	raw, _ := json.Marshal(payload)
	return &OutboxMessage{
		MessageId:   fmt.Sprintf("%d:created", payload.OrderNo),
		MessageType: enum.MsgTypeOrderCreated,
		Payload:     raw,
		Status:      enum.MsgStatusPending,
	}
}

// NewOrderCancelledMessage 构造订单取消事件消息，座位与渠道在写入时固化
func NewOrderCancelledMessage(payload *vo.OrderEventSeatPayload, payChannel string) *OutboxMessage {
	raw, _ := json.Marshal(&vo.OrderCancelledEventPayload{Seat: payload, PayChannel: payChannel})
	return &OutboxMessage{
		MessageId:   fmt.Sprintf("%d:%s", payload.OrderNo, enum.EventOrderCancelled),
		MessageType: enum.MsgTypeOrderCancelled,
		Payload:     raw,
		Status:      enum.MsgStatusPending,
	}
}

// NewOrderPaidMessage 构造订单支付成功事件消息
func NewOrderPaidMessage(payload *vo.OrderEventSeatPayload) *OutboxMessage {
	raw, _ := json.Marshal(&vo.OrderPaidEventPayload{Seat: payload})
	return &OutboxMessage{
		MessageId:   fmt.Sprintf("%d:%s", payload.OrderNo, enum.EventOrderPaid),
		MessageType: enum.MsgTypeOrderPaid,
		Payload:     raw,
		Status:      enum.MsgStatusPending,
	}
}

// NewOrderRefundedMessage 构造订单退款事件消息，金额与渠道在写入时固化
func NewOrderRefundedMessage(payload *vo.OrderEventSeatPayload, amount common.Decimal, channel string) *OutboxMessage {
	raw, _ := json.Marshal(&vo.OrderRefundedEventPayload{
		Seat:       payload,
		PayChannel: channel,
		Amount:     amount,
	})
	return &OutboxMessage{
		MessageId:   fmt.Sprintf("%d:%s", payload.OrderNo, enum.EventOrderRefunded),
		MessageType: enum.MsgTypeOrderRefunded,
		Payload:     raw,
		Status:      enum.MsgStatusPending,
	}
}
