package outbox

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/aggregate"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/order/internal/error"
)

// fakeOutbox 内存版 outbox 仓储，供子包行为测试使用
type fakeOutbox struct {
	messages      map[string]*entity.OutboxMessage
	dispatchedAt  map[string]time.Time
	enqueueErr    error
	claimConflict bool
	claimCalls    int
	now           func() time.Time
}

var _ adapter.OutboxRepository = (*fakeOutbox)(nil)

func newFakeOutbox(now func() time.Time) *fakeOutbox {
	return &fakeOutbox{
		messages:     map[string]*entity.OutboxMessage{},
		dispatchedAt: map[string]time.Time{},
		now:          now,
	}
}

func (f *fakeOutbox) InsertMessage(_ context.Context, message *entity.OutboxMessage) error {
	if f.enqueueErr != nil {
		return f.enqueueErr
	}
	if _, ok := f.messages[message.MessageId]; ok {
		return nil
	}
	copied := *message
	f.messages[message.MessageId] = &copied
	return nil
}

func (f *fakeOutbox) SelectMessageByMessageId(_ context.Context, messageId string) (*entity.OutboxMessage, error) {
	message, ok := f.messages[messageId]
	if !ok {
		return nil, errorx.ErrMessageNotFound.Format(messageId)
	}
	copied := *message
	return &copied, nil
}

func (f *fakeOutbox) ListDueMessages(_ context.Context, now time.Time,
	maxRetry int8, limit int) ([]*entity.OutboxMessage, error) {
	due := make([]*entity.OutboxMessage, 0, limit)
	for _, message := range f.sortedMessages() {
		if !message.Status.Dispatchable() || message.RetryCount >= maxRetry {
			continue
		}
		if message.NextRetryAt != nil && message.NextRetryAt.After(now) {
			continue
		}
		copied := *message
		due = append(due, &copied)
		if len(due) >= limit {
			break
		}
	}
	return due, nil
}

func (f *fakeOutbox) UpdateMessageClaim(_ context.Context, messageId string) (int64, error) {
	f.claimCalls++
	message, ok := f.messages[messageId]
	if f.claimConflict || !ok || !message.Status.Dispatchable() {
		return 0, nil
	}
	message.Status = enum.MsgStatusDispatched
	f.dispatchedAt[messageId] = f.now()
	return 1, nil
}

func (f *fakeOutbox) UpdateMessageConsumed(_ context.Context, messageId string) error {
	if message, ok := f.messages[messageId]; ok {
		message.Status = enum.MsgStatusConsumed
	}
	return nil
}

func (f *fakeOutbox) UpdateMessageFailed(_ context.Context, messageId string, retryCount int8, nextRetryAt time.Time) error {
	message, ok := f.messages[messageId]
	if !ok {
		return nil
	}
	message.Status = enum.MsgStatusFailed
	message.RetryCount = retryCount
	at := nextRetryAt
	message.NextRetryAt = &at
	return nil
}

func (f *fakeOutbox) UpdateMessageReclaimed(_ context.Context, deadline, nextRetryAt time.Time) (int64, error) {
	var reclaimed int64
	for _, message := range f.messages {
		if message.Status != enum.MsgStatusDispatched {
			continue
		}
		at, ok := f.dispatchedAt[message.MessageId]
		if !ok || at.After(deadline) {
			continue
		}
		message.Status = enum.MsgStatusFailed
		next := nextRetryAt
		message.NextRetryAt = &next
		reclaimed++
	}
	return reclaimed, nil
}

func (f *fakeOutbox) UpdateMessageSuperseded(_ context.Context, messageId string) (int64, error) {
	message, ok := f.messages[messageId]
	if !ok || message.Status != enum.MsgStatusPending {
		return 0, nil
	}
	message.Status = enum.MsgStatusConsumed
	return 1, nil
}

func (f *fakeOutbox) UpdateMessagePayload(_ context.Context, messageId string,
	payload []byte, nextRetryAt *time.Time) (int64, error) {
	message, ok := f.messages[messageId]
	if !ok || message.Status != enum.MsgStatusPending {
		return 0, nil
	}
	message.Payload = payload
	message.NextRetryAt = nextRetryAt
	return 1, nil
}

func (f *fakeOutbox) sortedMessages() []*entity.OutboxMessage {
	messages := make([]*entity.OutboxMessage, 0, len(f.messages))
	for _, message := range f.messages {
		messages = append(messages, message)
	}
	slices.SortFunc(messages, func(a, b *entity.OutboxMessage) int {
		switch {
		case a.NextRetryAt == nil && b.NextRetryAt == nil:
		case a.NextRetryAt == nil:
			return -1
		case b.NextRetryAt == nil:
			return 1
		default:
			if c := a.NextRetryAt.Compare(*b.NextRetryAt); c != 0 {
				return c
			}
		}
		return strings.Compare(a.MessageId, b.MessageId)
	})
	return messages
}

// fakeDelay 内存版延迟取消 Handler，记录订单号与业务截止时间
type fakeDelay struct {
	pushed []int64
	dues   []time.Time
	err    error
}

var _ Handler = (*fakeDelay)(nil)

func (f *fakeDelay) MessageType() enum.MsgType { return enum.MsgTypeDelayCancel }

func (f *fakeDelay) Handle(_ context.Context, message *entity.OutboxMessage) error {
	var payload vo.DelayCancelPayload
	if err := json.Unmarshal(message.Payload, &payload); err != nil {
		return err
	}
	f.dues = append(f.dues, payload.DueAt)
	f.pushed = append(f.pushed, payload.OrderNo)
	return f.err
}

// fakeInventory 内存版库存客户端，记录三种座位操作的调用次数
type fakeInventory struct {
	releaseErr   error
	confirmErr   error
	reclaimErr   error
	releaseCalls int
	confirmCalls int
	reclaimCalls int
}

var _ adapter.SeatInventoryClient = (*fakeInventory)(nil)

func (f *fakeInventory) LockSeats(_ context.Context, _ *vo.SeatSelection) ([]*vo.LockedSeat, error) {
	return nil, nil
}

func (f *fakeInventory) ReleaseSeats(_ context.Context, _ *aggregate.OrderDetail) error {
	f.releaseCalls++
	return f.releaseErr
}

func (f *fakeInventory) ConfirmSeats(_ context.Context, _ *aggregate.OrderDetail) error {
	f.confirmCalls++
	return f.confirmErr
}

func (f *fakeInventory) ReclaimSeats(_ context.Context, _ *aggregate.OrderDetail) error {
	f.reclaimCalls++
	return f.reclaimErr
}

// fakePay 内存版支付客户端，记录关单与退款的调用参数
type fakePay struct {
	cancelErr   error
	refundErr   error
	cancelCalls int
	refundCalls int
	lastOrderNo int64
	lastAmount  string
	lastChannel string
}

var _ adapter.PayClient = (*fakePay)(nil)

func (f *fakePay) InitiatePay(_ context.Context, _ int64, _ common.Decimal, _ string) (string, error) {
	return "", nil
}

func (f *fakePay) CancelPay(_ context.Context, orderNo int64, channel string) error {
	f.cancelCalls++
	f.lastOrderNo, f.lastChannel = orderNo, channel
	return f.cancelErr
}

func (f *fakePay) RefundPay(_ context.Context, orderNo int64, amount common.Decimal, channel string) error {
	f.refundCalls++
	f.lastOrderNo, f.lastAmount, f.lastChannel = orderNo, amount.StringFixed(2), channel
	return f.refundErr
}
