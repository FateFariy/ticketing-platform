package logic

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
	errorx "github.com/swiftbit/ticketing-platform/services/order/internal/error"
)

// fakeOutbox 内存版 outbox 仓储，事务边界由 fakeRepo.Do 与本类型共同模拟
type fakeOutbox struct {
	messages       map[string]*entity.OutboxMessage
	dispatchedAt   map[string]time.Time
	enqueueErr     error
	insertErr      error
	insertFailures int    // 接下来连续失败的写入次数，用于模拟瞬时不可用
	insertCalls    int    // 写入尝试次数
	insertTx       []bool // 每次写入时是否处于事务回调内
	claimTx        []bool // 每次抢占时是否处于事务回调内
	claimConflict  bool   // 模拟被其他实例抢先抢占
	claimCalls     int
	txActive       func() bool // 供测试观测事务边界
	now            func() time.Time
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
	f.insertCalls++
	if f.txActive != nil {
		f.insertTx = append(f.insertTx, f.txActive())
	}
	if f.insertFailures > 0 {
		f.insertFailures--
		return f.insertErr
	}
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
	if f.txActive != nil {
		f.claimTx = append(f.claimTx, f.txActive())
	}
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
	sortMessages(messages)
	return messages
}

func sortMessages(messages []*entity.OutboxMessage) {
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
}

// countOutboxType 统计指定类型的 outbox 消息条数
func countOutboxType(d *testDeps, messageType enum.MsgType) int {
	count := 0
	for _, message := range d.outbox.messages {
		if message.MessageType == messageType {
			count++
		}
	}
	return count
}

// outboxMessageId 按订单号与操作/消息类型值拼出 outbox 业务唯一 ID
func outboxMessageId(orderNo int64, typeValue int) string {
	return strconv.FormatInt(orderNo, 10) + ":" + strconv.Itoa(typeValue)
}

// eventMessageId 按订单号与事件名称拼出 outbox 业务唯一 ID
func eventMessageId(orderNo int64, event string) string {
	return strconv.FormatInt(orderNo, 10) + ":" + event
}

// outboxGuardId 返回锁座守卫的特殊 message_id
func outboxGuardId(orderNo int64) string {
	return strconv.FormatInt(orderNo, 10) + ":guard"
}

// hasOutboxMessage 按 message_id 判断 outbox 中是否存在消息
func hasOutboxMessage(d *testDeps, messageId string) bool {
	_, ok := d.outbox.messages[messageId]
	return ok
}

// TestTransitAndEnqueueRollback 消息写入失败时订单状态回滚且不留下任务
func TestTransitAndEnqueueRollback(t *testing.T) {
	d := newTestLogic(t)
	orderNo := createSample(t, d).Order.OrderNo
	d.outbox.enqueueErr = errors.New("消息表不可用")

	if err := d.logic.CancelOrder(context.Background(), orderNo); err == nil {
		t.Fatal("消息写入失败应返回错误")
	}
	if got := d.repo.orders[orderNo].OrderStatus; got != enum.OrderStatusNoPay {
		t.Errorf("事务应回滚为待支付，实际 %d", got)
	}
	if hasOutboxMessage(d, eventMessageId(orderNo, enum.EventOrderCancelled)) {
		t.Errorf("回滚后不应残留取消释放任务")
	}
	if d.inventory.releaseCalls != 0 {
		t.Errorf("状态未提交不应释放座位，实际 %d", d.inventory.releaseCalls)
	}
}

// TestTransitAndEnqueueConcurrentMissNoMessage 条件更新未命中时不写入重复任务
func TestTransitAndEnqueueConcurrentMissNoMessage(t *testing.T) {
	d := newTestLogic(t)
	orderNo := createSample(t, d).Order.OrderNo
	d.repo.casMissOnce = true
	d.repo.casWinner = enum.OrderStatusPayed

	if err := d.logic.CancelOrder(context.Background(), orderNo); !errors.Is(err, errorx.ErrOrderStatusInvalid) {
		t.Fatalf("并发败者应返回 4003，实际 %v", err)
	}
	if hasOutboxMessage(d, eventMessageId(orderNo, enum.EventOrderCancelled)) {
		t.Errorf("并发败者不应写入取消释放任务")
	}
	if d.inventory.releaseCalls != 0 {
		t.Errorf("并发败者不应释放座位，实际 %d", d.inventory.releaseCalls)
	}
}

// TestCancelOrderInventoryFailureStillSucceeds 提交后库存调用失败时接口仍成功，任务保留待重试
func TestCancelOrderInventoryFailureStillSucceeds(t *testing.T) {
	d := newTestLogic(t)
	orderNo := createSample(t, d).Order.OrderNo
	d.inventory.releaseErr = errors.New("program 不可用")

	if err := d.logic.CancelOrder(context.Background(), orderNo); err != nil {
		t.Fatalf("库存调用失败不应影响取消结果，实际 %v", err)
	}
	if got := d.repo.orders[orderNo].OrderStatus; got != enum.OrderStatusCancelled {
		t.Errorf("订单应为已取消，实际 %d", got)
	}
	message := d.outbox.messages[eventMessageId(orderNo, enum.EventOrderCancelled)]
	if message == nil {
		t.Fatal("应保留释放任务")
	}
	if message.Status != enum.MsgStatusFailed || message.RetryCount != 1 {
		t.Errorf("释放任务应进入失败待重试，实际 %+v", message)
	}
}

// TestEnsureSeatTaskBackfill 终态补齐：幂等插入缺失任务，插入后在事务外尝试快路径投递
func TestEnsureSeatTaskBackfill(t *testing.T) {
	d := newTestLogic(t)
	ctx := context.Background()
	orderNo := createSample(t, d).Order.OrderNo
	if err := d.logic.CancelOrder(ctx, orderNo); err != nil {
		t.Fatalf("取消失败: %v", err)
	}
	messageId := eventMessageId(orderNo, enum.EventOrderCancelled)
	delete(d.outbox.messages, messageId) // 模拟释放任务缺失
	d.outbox.insertTx, d.outbox.claimTx = nil, nil

	if err := d.logic.CancelOrder(ctx, orderNo); err != nil {
		t.Fatalf("重复取消应补齐任务并成功，实际 %v", err)
	}
	if d.outbox.messages[messageId] == nil {
		t.Fatal("应补齐释放任务")
	}
	if len(d.outbox.insertTx) != 1 {
		t.Errorf("应补齐写入一次，实际 %v", d.outbox.insertTx)
	}
	if len(d.outbox.claimTx) != 1 || d.outbox.claimTx[0] {
		t.Errorf("快路径投递必须在事务外，实际 %v", d.outbox.claimTx)
	}
	if d.inventory.releaseCalls != 2 {
		t.Errorf("补齐后应再释放一次，实际 %d", d.inventory.releaseCalls)
	}
}

// TestEnsureSeatTaskInsertFailed 终态补齐写入失败时返回错误而非静默成功
func TestEnsureSeatTaskInsertFailed(t *testing.T) {
	d := newTestLogic(t)
	ctx := context.Background()
	orderNo := createSample(t, d).Order.OrderNo
	if err := d.logic.CancelOrder(ctx, orderNo); err != nil {
		t.Fatalf("取消失败: %v", err)
	}
	delete(d.outbox.messages, eventMessageId(orderNo, enum.EventOrderCancelled))
	d.outbox.enqueueErr = errors.New("消息表不可用")

	if err := d.logic.CancelOrder(ctx, orderNo); err == nil {
		t.Fatal("补齐写入失败应返回错误")
	}
	if d.repo.inTx {
		t.Error("返回错误后事务应已结束")
	}
}

// TestFastPathDispatchConsumes 快路径投递成功后消息置为已消费
func TestFastPathDispatchConsumes(t *testing.T) {
	d := newTestLogic(t)
	orderNo := createSample(t, d).Order.OrderNo
	if err := d.logic.CancelOrder(context.Background(), orderNo); err != nil {
		t.Fatalf("取消失败: %v", err)
	}
	message := d.outbox.messages[eventMessageId(orderNo, enum.EventOrderCancelled)]
	if message == nil || message.Status != enum.MsgStatusConsumed {
		t.Errorf("快路径成功应置为已消费，实际 %+v", message)
	}
	if d.inventory.releaseCalls != 1 {
		t.Errorf("快路径应投递一次，实际 %d", d.inventory.releaseCalls)
	}
}
