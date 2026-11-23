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

// NewPayCancelMessage 构造支付取消消息，支付渠道在写入时固化
func NewPayCancelMessage(orderNo int64, channel string) *OutboxMessage {
	raw, _ := json.Marshal(&vo.PayTaskPayload{OrderNo: orderNo, Channel: channel})
	return &OutboxMessage{
		MessageId:   fmt.Sprintf("%d:%d", orderNo, enum.MsgTypePayCancel),
		MessageType: enum.MsgTypePayCancel,
		Payload:     raw,
		Status:      enum.MsgStatusPending,
	}
}

// NewPayRefundMessage 构造支付退款消息，退款金额与渠道在写入时固化
func NewPayRefundMessage(orderNo int64, amount common.Decimal, channel string) *OutboxMessage {
	raw, _ := json.Marshal(&vo.PayTaskPayload{OrderNo: orderNo, Amount: amount, Channel: channel})
	return &OutboxMessage{
		MessageId:   fmt.Sprintf("%d:%d", orderNo, enum.MsgTypePayRefund),
		MessageType: enum.MsgTypePayRefund,
		Payload:     raw,
		Status:      enum.MsgStatusPending,
	}
}

// NewSeatTaskMessage 构造座位任务消息，座位集合在写入时固化
func NewSeatTaskMessage(payload *vo.SeatTaskPayload, operate enum.SeatOperateType) *OutboxMessage {
	raw, _ := json.Marshal(payload)
	return &OutboxMessage{
		MessageId:   fmt.Sprintf("%d:%d", payload.OrderNo, operate),
		MessageType: operate.MessageType(),
		Payload:     raw,
		Status:      enum.MsgStatusPending,
	}
}

// NewCreateOrderMessage 构造创建订单消息，以 <orderNo>:create 为 message_id 并设置就绪闸门
func NewCreateOrderMessage(payload *vo.CreateOrderPayload, nextRetryAt *time.Time) *OutboxMessage {
	raw, _ := json.Marshal(payload)
	return &OutboxMessage{
		MessageId:   fmt.Sprintf("%d:create", payload.OrderNo),
		MessageType: enum.MsgTypeCreateOrder,
		Payload:     raw,
		Status:      enum.MsgStatusPending,
		NextRetryAt: nextRetryAt,
	}
}

// NewReadyCreateOrderPayload 由受理 payload 与锁座结果生成 ready payload，不修改 base
func NewReadyCreateOrderPayload(base *vo.CreateOrderPayload, seats []*vo.LockedSeat, dueAt time.Time) *vo.CreateOrderPayload {
	return &vo.CreateOrderPayload{
		Stage:            enum.CreateOrderStageReady,
		OrderNo:          base.OrderNo,
		UserId:           base.UserId,
		ProgramId:        base.ProgramId,
		TicketCategoryId: base.TicketCategoryId,
		Count:            base.Count,
		Price:            base.Price,
		DueAt:            &dueAt,
		Seats:            seats,
	}
}
