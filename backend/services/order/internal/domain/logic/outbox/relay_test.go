package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/order/internal/error"
)

type fakePublishHandler struct {
	messages []*entity.OutboxMessage
	err      error
}

var _ Handler = (*fakePublishHandler)(nil)

func (p *fakePublishHandler) MessageType() enum.MsgType { return enum.MsgTypeOrderCancelled }

type fakeTypedPublishHandler struct {
	msgType enum.MsgType
	sink    *fakePublishHandler
}

var _ Handler = (*fakeTypedPublishHandler)(nil)

func (h *fakeTypedPublishHandler) MessageType() enum.MsgType { return h.msgType }

func (h *fakeTypedPublishHandler) Handle(ctx context.Context, message *entity.OutboxMessage) error {
	return h.sink.Handle(ctx, message)
}

func (p *fakePublishHandler) Handle(_ context.Context, message *entity.OutboxMessage) error {
	if p.err != nil {
		return p.err
	}
	p.messages = append(p.messages, message)
	return nil
}

type relayDeps struct {
	relay     *Relay
	outbox    *fakeOutbox
	publisher *fakePublishHandler
	delay     *fakeDelay
	advance   func(time.Duration)
	now       func() time.Time
}

func newRelayDeps(t *testing.T, maxRetry int8) *relayDeps {
	t.Helper()
	now := time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	outbox := newFakeOutbox(clock)
	publisher := &fakePublishHandler{}
	delay := &fakeDelay{}
	relay, err := NewRelay(outbox, []Handler{
		publisher,
		&fakeTypedPublishHandler{msgType: enum.MsgTypeOrderPaid, sink: publisher},
		&fakeTypedPublishHandler{msgType: enum.MsgTypeOrderRefunded, sink: publisher},
		delay,
	}, RelayOptions{
		Interval:    time.Second,
		BatchSize:   100,
		Lease:       30 * time.Second,
		MaxRetry:    maxRetry,
		BackoffBase: time.Second,
		BackoffMax:  time.Minute,
	}, clock)
	if err != nil {
		t.Fatalf("构造中继失败: %v", err)
	}
	return &relayDeps{
		relay: relay, outbox: outbox, publisher: publisher, delay: delay,
		now:     clock,
		advance: func(d time.Duration) { now = now.Add(d) },
	}
}

func testEventSeat(orderNo int64) *vo.OrderEventSeatPayload {
	return &vo.OrderEventSeatPayload{
		OrderNo: orderNo, UserId: 12, ProgramId: 34, TicketCategoryId: 56, SeatIds: []int64{78, 79},
	}
}

func TestRelayPublishEvent(t *testing.T) {
	d := newRelayDeps(t, 10)
	message := entity.NewOrderCancelledMessage(testEventSeat(1001), "mock")
	if err := d.outbox.InsertMessage(context.Background(), message); err != nil {
		t.Fatalf("写入事件消息失败: %v", err)
	}
	result, err := d.relay.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("中继执行失败: %v", err)
	}
	if result.Dispatched != 1 || result.Failed != 0 {
		t.Errorf("投递结果错误: %+v", result)
	}
	if len(d.publisher.messages) != 1 || d.publisher.messages[0].MessageId != "1001:cancelled" {
		t.Errorf("应派发一条取消事件消息，实际 %+v", d.publisher.messages)
	}
	if got := d.outbox.messages[message.MessageId].Status; got != enum.MsgStatusConsumed {
		t.Errorf("投递成功应置为已消费，实际 %d", got)
	}
}

func TestRelayPublishAllEvents(t *testing.T) {
	d := newRelayDeps(t, 10)
	ctx := context.Background()
	paid := entity.NewOrderPaidMessage(testEventSeat(1001))
	refund := entity.NewOrderRefundedMessage(testEventSeat(1002),
		common.RequireFromString("19.90"), "mock")
	if err := d.outbox.InsertMessage(ctx, paid); err != nil {
		t.Fatalf("写入支付事件失败: %v", err)
	}
	if err := d.outbox.InsertMessage(ctx, refund); err != nil {
		t.Fatalf("写入退款事件失败: %v", err)
	}

	result, err := d.relay.RunOnce(ctx)
	if err != nil {
		t.Fatalf("中继执行失败: %v", err)
	}
	if result.Dispatched != 2 || result.Failed != 0 || len(d.publisher.messages) != 2 {
		t.Errorf("投递结果错误: %+v, messages=%d", result, len(d.publisher.messages))
	}
	for _, messageId := range []string{paid.MessageId, refund.MessageId} {
		if got := d.outbox.messages[messageId].Status; got != enum.MsgStatusConsumed {
			t.Errorf("消息 %s 应置为已消费，实际 %d", messageId, got)
		}
	}
}

func TestRelayBackoffSequence(t *testing.T) {
	d := newRelayDeps(t, 10)
	d.publisher.err = errors.New("broker 不可用")
	message := entity.NewOrderPaidMessage(testEventSeat(1001))
	if err := d.outbox.InsertMessage(context.Background(), message); err != nil {
		t.Fatalf("写入事件消息失败: %v", err)
	}

	wantDelays := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}
	for i, want := range wantDelays {
		if _, err := d.relay.RunOnce(context.Background()); err != nil {
			t.Fatalf("第 %d 轮中继失败: %v", i+1, err)
		}
		stored := d.outbox.messages[message.MessageId]
		if stored.Status != enum.MsgStatusFailed || stored.RetryCount != int8(i+1) {
			t.Fatalf("第 %d 轮状态错误: %+v", i+1, stored)
		}
		if stored.NextRetryAt == nil || !stored.NextRetryAt.Equal(d.now().Add(want)) {
			t.Errorf("第 %d 轮下次重试时间 = %v，期望 %v", i+1, stored.NextRetryAt, d.now().Add(want))
		}
		d.advance(want)
	}
}

func TestRelayRetryLimitStops(t *testing.T) {
	d := newRelayDeps(t, 2)
	d.publisher.err = errors.New("broker 不可用")
	message := entity.NewOrderPaidMessage(testEventSeat(1001))
	if err := d.outbox.InsertMessage(context.Background(), message); err != nil {
		t.Fatalf("写入事件消息失败: %v", err)
	}
	for range 2 {
		if _, err := d.relay.RunOnce(context.Background()); err != nil {
			t.Fatalf("中继执行失败: %v", err)
		}
		d.advance(time.Second)
	}
	stored := d.outbox.messages[message.MessageId]
	if stored.Status != enum.MsgStatusFailed || stored.RetryCount != 2 {
		t.Fatalf("达到上限应保持失败态且 retry=2，实际 %+v", stored)
	}
	d.advance(time.Hour)
	if _, err := d.relay.RunOnce(context.Background()); err != nil {
		t.Fatalf("中继执行失败: %v", err)
	}
	if len(d.publisher.messages) != 0 {
		t.Errorf("达到上限后不应继续投递，实际发送 %d 次", len(d.publisher.messages))
	}
}

func TestRelayClaimConflict(t *testing.T) {
	d := newRelayDeps(t, 10)
	d.outbox.claimConflict = true
	message := entity.NewOrderPaidMessage(testEventSeat(1001))
	if err := d.outbox.InsertMessage(context.Background(), message); err != nil {
		t.Fatalf("写入事件消息失败: %v", err)
	}
	if _, err := d.relay.RunOnce(context.Background()); err != nil {
		t.Fatalf("中继执行失败: %v", err)
	}
	if len(d.publisher.messages) != 0 {
		t.Errorf("未抢到消息不应投递，实际发送 %d 次", len(d.publisher.messages))
	}
	if got := d.outbox.messages[message.MessageId].Status; got != enum.MsgStatusPending {
		t.Errorf("抢占未命中不应推进状态，实际 %d", got)
	}
}

func TestRelayReclaimExpired(t *testing.T) {
	d := newRelayDeps(t, 10)
	message := entity.NewOrderPaidMessage(testEventSeat(1001))
	message.Status = enum.MsgStatusDispatched
	d.outbox.messages[message.MessageId] = message
	d.outbox.dispatchedAt[message.MessageId] = d.now().Add(-31 * time.Second)

	result, err := d.relay.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("中继执行失败: %v", err)
	}
	if result.Reclaimed != 1 {
		t.Errorf("应回收 1 条滞留消息，实际 %d", result.Reclaimed)
	}
	if len(d.publisher.messages) != 1 {
		t.Errorf("回收后应重新投递一次，实际 %d", len(d.publisher.messages))
	}
	if got := d.outbox.messages[message.MessageId].Status; got != enum.MsgStatusConsumed {
		t.Errorf("重投成功应置为已消费，实际 %d", got)
	}
}

func TestRelayDelayCancelBackfill(t *testing.T) {
	d := newRelayDeps(t, 10)
	message := entity.NewDelayCancelMessage(&vo.DelayCancelPayload{
		OrderNo: 1001,
		DueAt:   d.now().Add(15 * time.Minute),
	})
	if err := d.outbox.InsertMessage(context.Background(), message); err != nil {
		t.Fatalf("写入延迟取消消息失败: %v", err)
	}

	if _, err := d.relay.RunOnce(context.Background()); err != nil {
		t.Fatalf("中继执行失败: %v", err)
	}
	if len(d.delay.pushed) != 1 || d.delay.pushed[0] != 1001 {
		t.Fatalf("到期延迟消息应发布，实际 %v", d.delay.pushed)
	}
	if got := d.outbox.messages["1001"].Status; got != enum.MsgStatusConsumed {
		t.Errorf("投递成功应置为已消费，实际 %d", got)
	}

	d.advance(time.Second)
	if _, err := d.relay.RunOnce(context.Background()); err != nil {
		t.Fatalf("中继执行失败: %v", err)
	}
	if len(d.delay.pushed) != 1 {
		t.Errorf("终态消息不应重复发布，实际 %v", d.delay.pushed)
	}
}

func TestRelayDelayCancelDueAt(t *testing.T) {
	due := time.Date(2026, 11, 17, 10, 15, 0, 0, time.UTC)
	past := time.Date(2026, 11, 17, 9, 59, 0, 0, time.UTC)
	cases := []struct {
		name    string
		payload *vo.DelayCancelPayload
		wantDue time.Time
	}{
		{name: "未到期", payload: &vo.DelayCancelPayload{OrderNo: 1001, DueAt: due}, wantDue: due},
		{name: "已过期", payload: &vo.DelayCancelPayload{OrderNo: 1001, DueAt: past}, wantDue: past},
		{name: "缺失截止时间", payload: &vo.DelayCancelPayload{OrderNo: 1001}},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			d := newRelayDeps(t, 10)
			if err := d.outbox.InsertMessage(context.Background(), entity.NewDelayCancelMessage(tt.payload)); err != nil {
				t.Fatalf("写入延迟取消消息失败: %v", err)
			}
			if _, err := d.relay.RunOnce(context.Background()); err != nil {
				t.Fatalf("中继执行失败: %v", err)
			}
			if len(d.delay.dues) != 1 || !d.delay.dues[0].Equal(tt.wantDue) {
				t.Errorf("发布截止时间 = %v，期望 %v", d.delay.dues, tt.wantDue)
			}
		})
	}
}

func TestRelayDelayCancelRetryKeepsDueAt(t *testing.T) {
	d := newRelayDeps(t, 10)
	due := d.now().Add(15 * time.Minute)
	if err := d.outbox.InsertMessage(context.Background(), entity.NewDelayCancelMessage(&vo.DelayCancelPayload{
		OrderNo: 1001,
		DueAt:   due,
	})); err != nil {
		t.Fatalf("写入延迟取消消息失败: %v", err)
	}

	d.delay.err = errors.New("redis 不可达")
	if _, err := d.relay.RunOnce(context.Background()); err != nil {
		t.Fatalf("中继执行失败: %v", err)
	}
	failed := d.outbox.messages["1001"]
	if failed.Status != enum.MsgStatusFailed || failed.RetryCount != 1 {
		t.Fatalf("首轮失败应进入失败态并累计一次重试，实际 %+v", failed)
	}
	var failedPayload vo.DelayCancelPayload
	if err := json.Unmarshal(failed.Payload, &failedPayload); err != nil {
		t.Fatalf("解析延迟取消 payload 失败: %v", err)
	}
	if !failedPayload.DueAt.Equal(due) {
		t.Errorf("重试不应清除业务截止时间，实际 %v，期望 %v", failedPayload.DueAt, due)
	}

	d.advance(2 * time.Second)
	d.delay.err = nil
	if _, err := d.relay.RunOnce(context.Background()); err != nil {
		t.Fatalf("中继执行失败: %v", err)
	}
	if len(d.delay.dues) != 2 {
		t.Fatalf("应发布两次延迟取消消息，实际 %v", d.delay.dues)
	}
	if !d.delay.dues[1].Equal(due) {
		t.Errorf("重试发布时间 = %v，期望按原始截止时间 %v", d.delay.dues[1], due)
	}
	if got := d.outbox.messages["1001"].Status; got != enum.MsgStatusConsumed {
		t.Errorf("重试成功应置为已消费，实际 %d", got)
	}
}

func TestRelayUnrecoverablePayload(t *testing.T) {
	cases := []struct {
		name       string
		message    *entity.OutboxMessage
		handlerErr error
	}{
		{name: "payload 非法", message: &entity.OutboxMessage{
			MessageId: "1001:Cancelled", MessageType: enum.MsgTypeOrderCancelled,
			Payload: []byte("not-json"), Status: enum.MsgStatusPending,
		}, handlerErr: errorx.ErrUnrecoverable},
		{name: "消息类型未知", message: &entity.OutboxMessage{
			MessageId: "1001:9", MessageType: 9,
			Payload: []byte(`{}`), Status: enum.MsgStatusPending,
		}},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			d := newRelayDeps(t, 10)
			d.publisher.err = tt.handlerErr
			if err := d.outbox.InsertMessage(context.Background(), tt.message); err != nil {
				t.Fatalf("写入消息失败: %v", err)
			}
			if _, err := d.relay.RunOnce(context.Background()); err != nil {
				t.Fatalf("中继执行失败: %v", err)
			}
			got := d.outbox.messages[tt.message.MessageId]
			if got.Status != enum.MsgStatusFailed || got.RetryCount != 10 {
				t.Fatalf("不可重试消息应直接停在重试上限，实际 %+v", got)
			}
			if len(d.publisher.messages) != 0 {
				t.Errorf("不可重试消息不应发布事件")
			}
		})
	}
}

func TestNewRelayRejectsNilProcessor(t *testing.T) {
	outbox := newFakeOutbox(func() time.Time { return time.Now() })
	opts := RelayOptions{Interval: time.Second, BatchSize: 10, Lease: time.Second,
		MaxRetry: 2, BackoffBase: time.Second, BackoffMax: time.Minute}
	if _, err := NewRelay(outbox, nil, opts, time.Now); err == nil {
		t.Error("缺少消息处理器应在装配期返回错误")
	}
}
