package mq

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	orderpb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/order"
	rocketmq "github.com/swiftbit/ticketing-platform/pkg/infra/rocketmq"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/order/internal/error"
)

type fakeMqSender struct {
	messages []*rocketmq.Message
	err      error
}

var _ mqSender = (*fakeMqSender)(nil)

func (f *fakeMqSender) SendSync(_ context.Context, message *rocketmq.Message) error {
	if f.err != nil {
		return f.err
	}
	copied := *message
	f.messages = append(f.messages, &copied)
	return nil
}

type limitRelease struct {
	userId    int64
	programId int64
	orderNo   int64
	count     int64
}

// fakeLimitCounter 记录限购扣减调用，不依赖 Redis
type fakeLimitCounter struct {
	releases   []limitRelease
	releaseErr error
}

var _ adapter.LimitCounter = (*fakeLimitCounter)(nil)

func (f *fakeLimitCounter) TryReserve(context.Context, int64, int64, int64, int64, int64) (bool, error) {
	return true, nil
}

func (f *fakeLimitCounter) Release(_ context.Context, userId, programId, orderNo, count int64) error {
	f.releases = append(f.releases, limitRelease{userId, programId, orderNo, count})
	return f.releaseErr
}

func (f *fakeLimitCounter) Rebuild(context.Context, int64, int64, map[int64]int64) error {
	return nil
}

func testEventSeat() *vo.OrderEventSeatPayload {
	return &vo.OrderEventSeatPayload{
		OrderNo: 1001, UserId: 2001, ProgramId: 3001, TicketCategoryId: 4001, SeatIds: []int64{11, 12}, Count: 3,
	}
}

func TestOrderEventHandlers(t *testing.T) {
	occurredAt := time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC)
	clock := func() time.Time { return occurredAt }
	amount := common.RequireFromString("380.00")
	cases := []struct {
		name         string
		message      *entity.OutboxMessage
		wantType     enum.MsgType
		wantEvent    string
		wantEventId  string
		wantKind     string
		wantReleases int
	}{
		{
			name:         "取消事件",
			message:      entity.NewOrderCancelledMessage(testEventSeat(), "mock"),
			wantType:     enum.MsgTypeOrderCancelled,
			wantEvent:    enum.EventOrderCancelled,
			wantEventId:  "1001:" + enum.EventOrderCancelled,
			wantKind:     "cancelled",
			wantReleases: 1,
		},
		{
			name:        "支付事件",
			message:     entity.NewOrderPaidMessage(testEventSeat()),
			wantType:    enum.MsgTypeOrderPaid,
			wantEvent:   enum.EventOrderPaid,
			wantEventId: "1001:" + enum.EventOrderPaid,
			wantKind:    "paid",
		},
		{
			name:         "退款事件",
			message:      entity.NewOrderRefundedMessage(testEventSeat(), amount, "mock"),
			wantType:     enum.MsgTypeOrderRefunded,
			wantEvent:    enum.EventOrderRefunded,
			wantEventId:  "1001:" + enum.EventOrderRefunded,
			wantKind:     "refund",
			wantReleases: 1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeMqSender{}
			limit := &fakeLimitCounter{}
			cancelled, paid, refunded, err := NewOrderEventHandlers(fake, "order-events", limit, clock)
			if err != nil {
				t.Fatalf("构造事件 Handler 失败: %v", err)
			}
			handlers := map[enum.MsgType]interface {
				Handle(context.Context, *entity.OutboxMessage) error
			}{
				cancelled.MessageType(): cancelled,
				paid.MessageType():      paid,
				refunded.MessageType():  refunded,
			}
			handler, ok := handlers[tc.wantType]
			if !ok {
				t.Fatalf("事件类型 %d 缺少 Handler", tc.wantType)
			}
			if err := handler.Handle(context.Background(), tc.message); err != nil {
				t.Fatalf("发送事件失败: %v", err)
			}
			if len(fake.messages) != 1 {
				t.Fatalf("发送消息数 = %d, want 1", len(fake.messages))
			}
			sent := fake.messages[0]
			if sent.Topic != "order-events" || sent.Key != "1001" || sent.Group != "1001" || sent.EventId != tc.wantEventId {
				t.Fatalf("消息信封不符合预期: %+v", sent)
			}
			envelope, ok := sent.Payload.(*orderpb.OrderEventEnvelope)
			if !ok {
				t.Fatalf("事件类型错误: %T", sent.Payload)
			}
			if envelope.EventId != tc.wantEventId || envelope.EventType != tc.wantEvent ||
				envelope.OrderNo != 1001 || envelope.OccurredAt != occurredAt.Format(time.RFC3339Nano) {
				t.Fatalf("事件信封不符合预期: %+v", envelope)
			}
			assertEnvelopePayload(t, envelope, tc.wantKind, amount)
			if len(limit.releases) != tc.wantReleases {
				t.Fatalf("限购扣减次数 = %d, want %d", len(limit.releases), tc.wantReleases)
			}
			for _, release := range limit.releases {
				if release != (limitRelease{userId: 2001, programId: 3001, orderNo: 1001, count: 3}) {
					t.Fatalf("限购扣减参数错误: %+v", release)
				}
			}
		})
	}
}

func TestOrderEventHandlersReleaseError(t *testing.T) {
	want := errors.New("redis unavailable")
	fake := &fakeMqSender{}
	limit := &fakeLimitCounter{releaseErr: want}
	cancelled, _, _, err := NewOrderEventHandlers(fake, "order-events", limit, time.Now)
	if err != nil {
		t.Fatalf("构造事件 Handler 失败: %v", err)
	}
	if err := cancelled.Handle(context.Background(), entity.NewOrderCancelledMessage(testEventSeat(), "mock")); !errors.Is(err, want) {
		t.Fatalf("Handle 错误 = %v, want %v", err, want)
	}
	if len(fake.messages) != 1 {
		t.Fatalf("限购扣减失败不应阻断事件发布，实际发送 %d 条", len(fake.messages))
	}
}

func TestDelayCancelHandler(t *testing.T) {
	now := time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)
	future := now.Add(15 * time.Minute)
	past := now.Add(-time.Minute)
	cases := []struct {
		name        string
		dueAt       time.Time
		wantDelayAt time.Time
	}{
		{name: "未到期按 DueAt 投递", dueAt: future, wantDelayAt: future},
		{name: "已过期立即投递", dueAt: past},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			fake := &fakeMqSender{}
			handler, err := NewDelayCancelHandler(fake, "order-delay-cancel", func() time.Time { return now })
			if err != nil {
				t.Fatalf("构造延迟取消 Handler 失败: %v", err)
			}
			if handler.MessageType() != enum.MsgTypeDelayCancel {
				t.Fatalf("消息类型 = %v, want %v", handler.MessageType(), enum.MsgTypeDelayCancel)
			}
			message := entity.NewDelayCancelMessage(&vo.DelayCancelPayload{OrderNo: 1001, DueAt: item.dueAt})
			if err := handler.Handle(context.Background(), message); err != nil {
				t.Fatalf("发布延迟取消消息失败: %v", err)
			}
			if len(fake.messages) != 1 {
				t.Fatalf("发送消息数 = %d, want 1", len(fake.messages))
			}
			sent := fake.messages[0]
			if sent.Topic != "order-delay-cancel" || sent.Key != "1001" || sent.EventId != "1001" || sent.Group != "" {
				t.Fatalf("延迟消息元数据不符合预期: %+v", sent)
			}
			if !sent.DelayAt.Equal(item.wantDelayAt) {
				t.Errorf("投递时刻 = %v, want %v", sent.DelayAt, item.wantDelayAt)
			}
			payload, ok := sent.Payload.(*orderpb.OrderDelayCancel)
			if !ok || payload.GetOrderNo() != 1001 || payload.GetDueAt() != item.dueAt.Format(time.RFC3339Nano) {
				t.Fatalf("延迟消息载荷不符合预期: %+v", sent.Payload)
			}
		})
	}
}

func TestDelayCancelHandlerUnrecoverablePayload(t *testing.T) {
	fake := &fakeMqSender{}
	handler, err := NewDelayCancelHandler(fake, "order-delay-cancel", time.Now)
	if err != nil {
		t.Fatalf("构造延迟取消 Handler 失败: %v", err)
	}
	message := &entity.OutboxMessage{MessageId: "1001:delayCancel", MessageType: enum.MsgTypeDelayCancel, Payload: []byte("not-json")}
	if err := handler.Handle(context.Background(), message); !errors.Is(err, errorx.ErrUnrecoverable) {
		t.Fatalf("非法 payload 应返回不可重试错误, got %v", err)
	}
}

func TestEventHandlersUnrecoverable(t *testing.T) {
	fake := &fakeMqSender{}
	cancelled, _, _, err := NewOrderEventHandlers(fake, "order-events", &fakeLimitCounter{}, time.Now)
	if err != nil {
		t.Fatalf("构造事件 Handler 失败: %v", err)
	}
	message := &entity.OutboxMessage{
		MessageId: "1001:cancelled", MessageType: enum.MsgTypeOrderCancelled, Payload: []byte("not-json"),
	}
	if err := cancelled.Handle(context.Background(), message); !errors.Is(err, errorx.ErrUnrecoverable) {
		t.Fatalf("错误 = %v, want ErrUnrecoverable", err)
	}
	if len(fake.messages) != 0 {
		t.Fatalf("不可重试消息不应发送，实际发送 %d 条", len(fake.messages))
	}
}

func TestEventHandlersSendError(t *testing.T) {
	want := errors.New("broker unavailable")
	fake := &fakeMqSender{err: want}
	_, paid, _, err := NewOrderEventHandlers(fake, "order-events", &fakeLimitCounter{}, time.Now)
	if err != nil {
		t.Fatalf("构造事件 Handler 失败: %v", err)
	}
	if err := paid.Handle(context.Background(), entity.NewOrderPaidMessage(testEventSeat())); !errors.Is(err, want) {
		t.Fatalf("Handle 错误 = %v, want %v", err, want)
	}
}

func TestNewMessageSendersInvalid(t *testing.T) {
	cases := []struct {
		name   string
		sender mqSender
		topic  string
	}{
		{name: "sender 为空"},
		{name: "topic 为空", sender: &fakeMqSender{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, _, err := NewOrderEventHandlers(tc.sender, tc.topic, &fakeLimitCounter{}, time.Now); err == nil {
				t.Fatal("构造非法参数应返回错误")
			}
			if _, err := NewDelayCancelHandler(tc.sender, tc.topic, time.Now); err == nil {
				t.Fatal("构造非法参数应返回错误")
			}
		})
	}
}

func TestNewOrderEventHandlersNilLimit(t *testing.T) {
	if _, _, _, err := NewOrderEventHandlers(&fakeMqSender{}, "order-events", nil, time.Now); err == nil {
		t.Fatal("限购计数依赖为空应返回错误")
	}
}

func assertEnvelopePayload(t *testing.T, envelope *orderpb.OrderEventEnvelope, kind string, amount common.Decimal) {
	t.Helper()
	switch kind {
	case "cancelled":
		payload := envelope.GetCancelled()
		if payload == nil || payload.GetPayChannel() != "mock" {
			t.Fatalf("取消事件 payload 错误: %+v", payload)
		}
		assertEventSeat(t, payload.GetSeat())
	case "paid":
		if envelope.GetPaid() == nil {
			t.Fatal("支付事件缺少 payload")
		}
		assertEventSeat(t, envelope.GetPaid().GetSeat())
	case "refund":
		payload := envelope.GetRefunded()
		if payload == nil || payload.GetPayChannel() != "mock" || payload.GetAmount() != amount.String() {
			t.Fatalf("退款事件 payload 错误: %+v", payload)
		}
		assertEventSeat(t, payload.GetSeat())
	default:
		t.Fatalf("未知事件分支 %s", kind)
	}
}

func assertEventSeat(t *testing.T, seat *orderpb.OrderEventSeat) {
	t.Helper()
	if seat.GetOrderNo() != 1001 || seat.GetUserId() != 2001 || seat.GetProgramId() != 3001 ||
		seat.GetTicketCategoryId() != 4001 || len(seat.GetSeatIds()) != 2 {
		t.Fatalf("事件座位不符合预期: %+v", seat)
	}
}
