// Package mq 把 order 领域消息映射为协议消息并通过 MQ 基础设施发送
package mq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	orderpb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/order"
	"github.com/swiftbit/ticketing-platform/pkg/infra/rocketmq"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/logic/outbox"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/order/internal/error"
)

// mqSender 底层消息发送端口
type mqSender interface {
	SendSync(ctx context.Context, message *rocketmq.Message) error
}

// messageSender 私有发送器，只持有发送依赖、主题与时钟
type messageSender struct {
	sender mqSender
	topic  string
	now    func() time.Time
}

func newMessageSender(sender mqSender, topic string, now func() time.Time) (*messageSender, error) {
	if sender == nil {
		return nil, errors.New("构造消息发送器: sender 不能为空")
	}
	if topic == "" {
		return nil, errors.New("构造消息发送器: topic 不能为空")
	}
	if now == nil {
		now = time.Now
	}
	return &messageSender{sender: sender, topic: topic, now: now}, nil
}

func (s *messageSender) send(ctx context.Context, message *rocketmq.Message) error {
	message.Topic = s.topic
	return s.sender.SendSync(ctx, message)
}

// NewOrderEventHandlers 一次构造三个事件 Handler，共享同一个私有发送器与限购计数端口
func NewOrderEventHandlers(sender mqSender, topic string, limitCounter adapter.LimitCounter, now func() time.Time) (
	*CancelledEventHandler, *PaidEventHandler, *RefundedEventHandler, error) {
	base, err := newMessageSender(sender, topic, now)
	if err != nil {
		return nil, nil, nil, err
	}
	if limitCounter == nil {
		return nil, nil, nil, errors.New("构造订单事件 Handler 失败: 限购计数端口未注入")
	}
	return &CancelledEventHandler{base, limitCounter}, &PaidEventHandler{base},
		&RefundedEventHandler{base, limitCounter}, nil
}

// CancelledEventHandler 发布订单取消事件并释放限购票数
type CancelledEventHandler struct {
	*messageSender
	limitCounter adapter.LimitCounter
}

var _ outbox.Handler = (*CancelledEventHandler)(nil)

// MessageType 返回取消事件类型
func (h *CancelledEventHandler) MessageType() enum.MsgType { return enum.MsgTypeOrderCancelled }

// Handle 解析取消负载并发布事件，发布成功后释放本订单占用的限购票数
func (h *CancelledEventHandler) Handle(ctx context.Context, message *entity.OutboxMessage) error {
	payload, err := decodePayload[vo.OrderCancelledEventPayload](message)
	if err != nil {
		return err
	}
	envelope := newEnvelope(message, enum.EventOrderCancelled, payload.Seat.OrderNo, h.now)
	envelope.Payload = &orderpb.OrderEventEnvelope_Cancelled{
		Cancelled: &orderpb.OrderCancelledPayload{
			Seat:       toOrderEventSeat(payload.Seat),
			PayChannel: payload.PayChannel,
		},
	}
	if err := h.send(ctx, envelopeMessage(envelope)); err != nil {
		return err
	}
	return h.limitCounter.Release(ctx, payload.Seat.UserId, payload.Seat.ProgramId,
		payload.Seat.OrderNo, payload.Seat.Count)
}

// PaidEventHandler 发布订单支付成功事件
type PaidEventHandler struct {
	*messageSender
}

var _ outbox.Handler = (*PaidEventHandler)(nil)

// MessageType 返回支付成功事件类型
func (h *PaidEventHandler) MessageType() enum.MsgType { return enum.MsgTypeOrderPaid }

// Handle 解析支付负载并发布事件
func (h *PaidEventHandler) Handle(ctx context.Context, message *entity.OutboxMessage) error {
	payload, err := decodePayload[vo.OrderPaidEventPayload](message)
	if err != nil {
		return err
	}
	envelope := newEnvelope(message, enum.EventOrderPaid, payload.Seat.OrderNo, h.now)
	envelope.Payload = &orderpb.OrderEventEnvelope_Paid{
		Paid: &orderpb.OrderPaidPayload{Seat: toOrderEventSeat(payload.Seat)},
	}
	return h.send(ctx, envelopeMessage(envelope))
}

// RefundedEventHandler 发布订单退款事件并释放限购票数
type RefundedEventHandler struct {
	*messageSender
	limitCounter adapter.LimitCounter
}

var _ outbox.Handler = (*RefundedEventHandler)(nil)

// MessageType 返回退款事件类型
func (h *RefundedEventHandler) MessageType() enum.MsgType { return enum.MsgTypeOrderRefunded }

// Handle 解析退款负载并发布事件，发布成功后释放本订单占用的限购票数
func (h *RefundedEventHandler) Handle(ctx context.Context, message *entity.OutboxMessage) error {
	payload, err := decodePayload[vo.OrderRefundedEventPayload](message)
	if err != nil {
		return err
	}
	envelope := newEnvelope(message, enum.EventOrderRefunded, payload.Seat.OrderNo, h.now)
	envelope.Payload = &orderpb.OrderEventEnvelope_Refunded{
		Refunded: &orderpb.OrderRefundedPayload{
			Seat:       toOrderEventSeat(payload.Seat),
			PayChannel: payload.PayChannel,
			Amount:     payload.Amount.String(),
		},
	}
	if err := h.send(ctx, envelopeMessage(envelope)); err != nil {
		return err
	}
	return h.limitCounter.Release(ctx, payload.Seat.UserId, payload.Seat.ProgramId,
		payload.Seat.OrderNo, payload.Seat.Count)
}

func newEnvelope(message *entity.OutboxMessage, eventType string, orderNo int64, now func() time.Time) *orderpb.OrderEventEnvelope {
	occurredAt := now().Format(time.RFC3339Nano)
	if !message.CreatedAt.IsZero() {
		occurredAt = message.CreatedAt.Format(time.RFC3339Nano)
	}
	return &orderpb.OrderEventEnvelope{
		EventId:    message.MessageId,
		EventType:  eventType,
		OrderNo:    orderNo,
		OccurredAt: occurredAt,
	}
}

func envelopeMessage(envelope *orderpb.OrderEventEnvelope) *rocketmq.Message {
	key := strconv.FormatInt(envelope.OrderNo, 10)
	return &rocketmq.Message{
		Key:     key,
		Group:   key,
		EventId: envelope.EventId,
		Payload: envelope,
	}
}

// DelayCancelEventHandler 发布延迟取消定时消息
type DelayCancelEventHandler struct {
	*messageSender
}

var _ outbox.Handler = (*DelayCancelEventHandler)(nil)

// NewDelayCancelHandler 构造延迟取消消息 Handler，与订单事件 Handler 共享发送依赖
func NewDelayCancelHandler(sender mqSender, topic string, now func() time.Time) (*DelayCancelEventHandler, error) {
	base, err := newMessageSender(sender, topic, now)
	if err != nil {
		return nil, err
	}
	return &DelayCancelEventHandler{messageSender: base}, nil
}

// MessageType 返回延迟取消消息类型
func (h *DelayCancelEventHandler) MessageType() enum.MsgType { return enum.MsgTypeDelayCancel }

// Handle 解析延迟取消负载并按 DueAt 设置精确投递时刻
func (h *DelayCancelEventHandler) Handle(ctx context.Context, message *entity.OutboxMessage) error {
	payload, err := decodePayload[vo.DelayCancelPayload](message)
	if err != nil {
		return err
	}

	key := strconv.FormatInt(payload.OrderNo, 10)
	native := &rocketmq.Message{
		Key:     key,
		EventId: key,
		Payload: &orderpb.OrderDelayCancel{OrderNo: payload.OrderNo, DueAt: payload.DueAt.Format(time.RFC3339Nano)},
	}
	if payload.DueAt.After(h.now()) {
		native.DelayAt = payload.DueAt
	}
	return h.send(ctx, native)
}

func toOrderEventSeat(payload *vo.OrderEventSeatPayload) *orderpb.OrderEventSeat {
	if payload == nil {
		return &orderpb.OrderEventSeat{}
	}
	return &orderpb.OrderEventSeat{
		OrderNo:          payload.OrderNo,
		UserId:           payload.UserId,
		ProgramId:        payload.ProgramId,
		TicketCategoryId: payload.TicketCategoryId,
		SeatIds:          payload.SeatIds,
	}
}

// decodePayload 解析 outbox payload，并按不可重试错误包装解析失败
func decodePayload[T any](message *entity.OutboxMessage) (*T, error) {
	var payload T
	if err := json.Unmarshal(message.Payload, &payload); err != nil {
		return &payload, fmt.Errorf("%w: outbox 消息 %s payload 解析失败: %v", errorx.ErrUnrecoverable, message.MessageId, err)
	}
	return &payload, nil
}
