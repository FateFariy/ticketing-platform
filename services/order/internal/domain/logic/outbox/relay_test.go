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
)

type relayDeps struct {
	relay     *Relay
	outbox    *fakeOutbox
	inventory *fakeInventory
	pay       *fakePay
	delay     *fakeDelay
	advance   func(time.Duration)
	now       func() time.Time
}

func newRelayDeps(t *testing.T, maxRetry int8) *relayDeps {
	t.Helper()
	now := time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	outbox := newFakeOutbox(clock)
	inventory := &fakeInventory{}
	pay := &fakePay{}
	delay := &fakeDelay{}
	handlers := []Handler{
		NewDelayCancelHandler(delay, clock),
		NewPayCancelHandler(pay),
		NewPayRefundHandler(pay),
		NewSeatReleaseTaskHandler(inventory, newFakeLimitCounter()),
		NewSeatConfirmTaskHandler(inventory),
		NewSeatReclaimTaskHandler(inventory, newFakeLimitCounter()),
	}
	relay, err := NewRelay(outbox, handlers, RelayOptions{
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
		relay: relay, outbox: outbox, inventory: inventory, pay: pay, delay: delay,
		now:     clock,
		advance: func(d time.Duration) { now = now.Add(d) },
	}
}

func newSeatMessage(t *testing.T, messageId string, messageType enum.MsgType) *entity.OutboxMessage {
	t.Helper()
	payload, err := json.Marshal(vo.SeatTaskPayload{
		OrderNo: 1001, UserId: 12, ProgramId: 34, TicketCategoryId: 56, SeatIds: []int64{78, 79},
	})
	if err != nil {
		t.Fatalf("序列化座位任务失败: %v", err)
	}
	return &entity.OutboxMessage{
		MessageId:   messageId,
		MessageType: messageType,
		Payload:     payload,
		Status:      enum.MsgStatusPending,
	}
}

// TestRelayDispatchSeatTask 座位任务投递成功后置为已消费
func TestRelayDispatchSeatTask(t *testing.T) {
	d := newRelayDeps(t, 10)
	message := newSeatMessage(t, "1001:2", enum.MsgTypeSeatRelease)
	if err := d.outbox.InsertMessage(context.Background(), message); err != nil {
		t.Fatalf("写入任务失败: %v", err)
	}
	result, err := d.relay.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("中继执行失败: %v", err)
	}
	if result.Dispatched != 1 || result.Failed != 0 {
		t.Errorf("投递结果错误: %+v", result)
	}
	if d.inventory.releaseCalls != 1 {
		t.Errorf("应调用释放座位一次，实际 %d", d.inventory.releaseCalls)
	}
	if got := d.outbox.messages["1001:2"].Status; got != enum.MsgStatusConsumed {
		t.Errorf("投递成功应置为已消费，实际 %d", got)
	}
}

// TestRelayDispatchPayTask 支付取消与退款任务按 payload 调用支付服务后置为已消费
func TestRelayDispatchPayTask(t *testing.T) {
	d := newRelayDeps(t, 10)
	ctx := context.Background()
	if err := d.outbox.InsertMessage(ctx, entity.NewPayCancelMessage(1001, "mock")); err != nil {
		t.Fatalf("写入支付取消消息失败: %v", err)
	}
	if err := d.outbox.InsertMessage(ctx,
		entity.NewPayRefundMessage(1002, common.RequireFromString("19.90"), "mock")); err != nil {
		t.Fatalf("写入支付退款消息失败: %v", err)
	}

	result, err := d.relay.RunOnce(ctx)
	if err != nil {
		t.Fatalf("中继执行失败: %v", err)
	}
	if result.Dispatched != 2 || result.Failed != 0 {
		t.Errorf("投递结果错误: %+v", result)
	}
	if d.pay.cancelCalls != 1 || d.pay.lastChannel != "mock" {
		t.Errorf("应调用关单一次并携带渠道, calls=%d channel=%q", d.pay.cancelCalls, d.pay.lastChannel)
	}
	if d.pay.refundCalls != 1 || d.pay.lastOrderNo != 1002 ||
		d.pay.lastAmount != "19.90" || d.pay.lastChannel != "mock" {
		t.Errorf("应调用退款一次并携带金额与渠道, calls=%d orderNo=%d amount=%q channel=%q",
			d.pay.refundCalls, d.pay.lastOrderNo, d.pay.lastAmount, d.pay.lastChannel)
	}
	for _, messageId := range []string{
		entity.NewPayCancelMessage(1001, "mock").MessageId,
		entity.NewPayRefundMessage(1002, common.RequireFromString("19.90"), "mock").MessageId,
	} {
		if got := d.outbox.messages[messageId].Status; got != enum.MsgStatusConsumed {
			t.Errorf("消息 %s 应置为已消费，实际 %d", messageId, got)
		}
	}
}

// TestRelayBackoffSequence 投递失败按 1s/2s/4s 指数退避推进重试次数
func TestRelayBackoffSequence(t *testing.T) {
	d := newRelayDeps(t, 10)
	d.inventory.releaseErr = errors.New("program 不可用")
	if err := d.outbox.InsertMessage(context.Background(), newSeatMessage(t, "1001:2", enum.MsgTypeSeatRelease)); err != nil {
		t.Fatalf("写入任务失败: %v", err)
	}

	wantDelays := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}
	for i, want := range wantDelays {
		if _, err := d.relay.RunOnce(context.Background()); err != nil {
			t.Fatalf("第 %d 轮中继失败: %v", i+1, err)
		}
		message := d.outbox.messages["1001:2"]
		if message.Status != enum.MsgStatusFailed || message.RetryCount != int8(i+1) {
			t.Fatalf("第 %d 轮状态错误: %+v", i+1, message)
		}
		if message.NextRetryAt == nil || !message.NextRetryAt.Equal(d.now().Add(want)) {
			t.Errorf("第 %d 轮下次重试时间 = %v，期望 %v", i+1, message.NextRetryAt, d.now().Add(want))
		}
		d.advance(want)
	}
}

// TestRelayRetryLimitStops 达到重试上限后停止自动重试并保持失败态
func TestRelayRetryLimitStops(t *testing.T) {
	d := newRelayDeps(t, 2)
	d.inventory.releaseErr = errors.New("program 不可用")
	if err := d.outbox.InsertMessage(context.Background(), newSeatMessage(t, "1001:2", enum.MsgTypeSeatRelease)); err != nil {
		t.Fatalf("写入任务失败: %v", err)
	}
	for range 2 {
		if _, err := d.relay.RunOnce(context.Background()); err != nil {
			t.Fatalf("中继执行失败: %v", err)
		}
		d.advance(time.Second)
	}
	message := d.outbox.messages["1001:2"]
	if message.Status != enum.MsgStatusFailed || message.RetryCount != 2 {
		t.Fatalf("达到上限应保持失败态且 retry=2，实际 %+v", message)
	}
	d.advance(time.Hour)
	if _, err := d.relay.RunOnce(context.Background()); err != nil {
		t.Fatalf("中继执行失败: %v", err)
	}
	if d.inventory.releaseCalls != 2 {
		t.Errorf("达到上限后不应继续投递，实际调用 %d 次", d.inventory.releaseCalls)
	}
}

// TestRelayClaimConflict 抢占未命中说明其他实例已接手，本轮不投递
func TestRelayClaimConflict(t *testing.T) {
	d := newRelayDeps(t, 10)
	d.outbox.claimConflict = true
	if err := d.outbox.InsertMessage(context.Background(), newSeatMessage(t, "1001:2", enum.MsgTypeSeatRelease)); err != nil {
		t.Fatalf("写入任务失败: %v", err)
	}
	if _, err := d.relay.RunOnce(context.Background()); err != nil {
		t.Fatalf("中继执行失败: %v", err)
	}
	if d.inventory.releaseCalls != 0 {
		t.Errorf("未抢到消息不应投递，实际 %d", d.inventory.releaseCalls)
	}
	if got := d.outbox.messages["1001:2"].Status; got != enum.MsgStatusPending {
		t.Errorf("抢占未命中不应推进状态，实际 %d", got)
	}
}

// TestRelayReclaimExpired 超过租约仍处于已分发的座位任务被回收并重新投递
func TestRelayReclaimExpired(t *testing.T) {
	d := newRelayDeps(t, 10)
	message := newSeatMessage(t, "1001:3", enum.MsgTypeSeatConfirm)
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
	if d.inventory.confirmCalls != 1 {
		t.Errorf("回收后应重新投递一次，实际 %d", d.inventory.confirmCalls)
	}
	if got := d.outbox.messages["1001:3"].Status; got != enum.MsgStatusConsumed {
		t.Errorf("重投成功应置为已消费，实际 %d", got)
	}
}

// TestRelayDelayCancelBackfill 历史 next_retry_at 为空的延迟取消消息被补投，重复轮询不重复写入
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
		t.Fatalf("到期延迟消息应写入延迟队列，实际 %v", d.delay.pushed)
	}
	if got := d.outbox.messages["1001"].Status; got != enum.MsgStatusConsumed {
		t.Errorf("投递成功应置为已消费，实际 %d", got)
	}

	d.advance(time.Second)
	if _, err := d.relay.RunOnce(context.Background()); err != nil {
		t.Fatalf("中继执行失败: %v", err)
	}
	if len(d.delay.pushed) != 1 {
		t.Errorf("终态消息不应重复写入延迟队列，实际 %v", d.delay.pushed)
	}
}

// TestRelayDelayCancelDueAtScore 按 payload 的业务截止时间计算 ZSet 延迟，缺失 DueAt 视为已到期
func TestRelayDelayCancelDueAtScore(t *testing.T) {
	cases := []struct {
		name      string
		payload   *vo.DelayCancelPayload
		wantDelay time.Duration
	}{
		{name: "未到期", payload: &vo.DelayCancelPayload{OrderNo: 1001, DueAt: time.Date(2026, 11, 17, 10, 15, 0, 0, time.UTC)}, wantDelay: 15 * time.Minute},
		{name: "已过期", payload: &vo.DelayCancelPayload{OrderNo: 1001, DueAt: time.Date(2026, 11, 17, 9, 59, 0, 0, time.UTC)}, wantDelay: 0},
		{name: "缺失截止时间", payload: &vo.DelayCancelPayload{OrderNo: 1001}, wantDelay: 0},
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
			if len(d.delay.delays) != 1 || d.delay.delays[0] != tt.wantDelay {
				t.Errorf("ZSet 延迟 = %v，期望 %v", d.delay.delays, tt.wantDelay)
			}
		})
	}
}

// TestRelayDelayCancelRetryKeepsDueAt 写 ZSet 失败后按退避重试，仍以原始业务截止时间计算延迟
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
	if len(d.delay.delays) != 2 {
		t.Fatalf("应写入两次 ZSet，实际 %v", d.delay.delays)
	}
	if want := due.Sub(d.now()); d.delay.delays[1] != want {
		t.Errorf("重试延迟 = %v，期望按原始截止时间计算 %v", d.delay.delays[1], want)
	}
	if got := d.outbox.messages["1001"].Status; got != enum.MsgStatusConsumed {
		t.Errorf("重试成功应置为已消费，实际 %d", got)
	}
}

// TestRelayUnrecoverablePayload payload 解析失败与未知类型直接停在失败态，不再重试
func TestRelayUnrecoverablePayload(t *testing.T) {
	cases := []struct {
		name    string
		message *entity.OutboxMessage
	}{
		{name: "payload 非法", message: &entity.OutboxMessage{
			MessageId: "1001:2", MessageType: enum.MsgTypeSeatRelease,
			Payload: []byte("not-json"), Status: enum.MsgStatusPending,
		}},
		{name: "消息类型未知", message: &entity.OutboxMessage{
			MessageId: "1001:9", MessageType: 9,
			Payload: []byte(`{}`), Status: enum.MsgStatusPending,
		}},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			d := newRelayDeps(t, 10)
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
			if d.inventory.releaseCalls != 0 || d.inventory.confirmCalls != 0 || d.inventory.reclaimCalls != 0 {
				t.Errorf("不可重试消息不应调用库存接口")
			}
		})
	}
}

// TestNewRelayRejectsInvalidHandlers 空处理器集合与重复消息类型在装配期失败
func TestNewRelayRejectsInvalidHandlers(t *testing.T) {
	outbox := newFakeOutbox(func() time.Time { return time.Now() })
	opts := RelayOptions{Interval: time.Second, BatchSize: 10, Lease: time.Second,
		MaxRetry: 2, BackoffBase: time.Second, BackoffMax: time.Minute}
	if _, err := NewRelay(outbox, nil, opts, time.Now); err == nil {
		t.Error("空处理器集合应在装配期返回错误")
	}
	duplicate := []Handler{
		NewDelayCancelHandler(&fakeDelay{}, time.Now),
		NewDelayCancelHandler(&fakeDelay{}, time.Now),
	}
	if _, err := NewRelay(outbox, duplicate, opts, time.Now); err == nil {
		t.Error("重复消息类型应在装配期返回错误")
	}
}
