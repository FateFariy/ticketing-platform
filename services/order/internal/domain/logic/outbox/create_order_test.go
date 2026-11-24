package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/order/internal/error"
)

// fakeCreateOrderRepo 内存版订单仓储，供创建消息 handler 测试使用
type fakeCreateOrderRepo struct {
	orders          map[int64]*entity.Order
	tickets         []*entity.OrderTicket
	insertOrderErr  error
	insertTicketErr error
}

var _ adapter.TicketOrderRepository = (*fakeCreateOrderRepo)(nil)

func newFakeRepoForCreateOrder() *fakeCreateOrderRepo {
	return &fakeCreateOrderRepo{orders: map[int64]*entity.Order{}}
}

func (f *fakeCreateOrderRepo) Do(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func (f *fakeCreateOrderRepo) InsertOrder(_ context.Context, order *entity.Order) error {
	if f.insertOrderErr != nil {
		return f.insertOrderErr
	}
	copied := *order
	f.orders[order.OrderNo] = &copied
	return nil
}

func (f *fakeCreateOrderRepo) InsertOrderTickets(_ context.Context, tickets []*entity.OrderTicket) error {
	if f.insertTicketErr != nil {
		return f.insertTicketErr
	}
	f.tickets = append(f.tickets, tickets...)
	return nil
}

func (f *fakeCreateOrderRepo) SelectOrderByNo(_ context.Context, orderNo int64) (*entity.Order, error) {
	order, ok := f.orders[orderNo]
	if !ok {
		return nil, errorx.ErrOrderNotFound.Format(orderNo)
	}
	copied := *order
	return &copied, nil
}

func (f *fakeCreateOrderRepo) ListOrderTickets(_ context.Context, _ int64) ([]*entity.OrderTicket, error) {
	return f.tickets, nil
}

func (f *fakeCreateOrderRepo) ListOrders(_ context.Context, _ int64, _ int32, _, _ int32) ([]*entity.Order, error) {
	return nil, nil
}

func (f *fakeCreateOrderRepo) UpdateOrder(_ context.Context, _ int64, _ *entity.Order) error {
	return nil
}

func (f *fakeCreateOrderRepo) UpdateOrderStatus(_ context.Context, _ int64, _, _ enum.OrderStatus) (int64, error) {
	return 0, nil
}

func (f *fakeCreateOrderRepo) ListActiveTicketCounts(_ context.Context, _, _ int64) (map[int64]int64, error) {
	return nil, nil
}

// fakeLimitCounter 内存版限购计数，记录扣减调用
type fakeLimitCounter struct {
	releaseCalls int
	releaseErr   error
}

var _ adapter.LimitCounter = (*fakeLimitCounter)(nil)

func newFakeLimitCounter() *fakeLimitCounter {
	return &fakeLimitCounter{}
}

func (f *fakeLimitCounter) TryReserve(_ context.Context, _, _, _, _, _ int64) (bool, error) {
	return true, nil
}

func (f *fakeLimitCounter) Release(_ context.Context, _, _, _, _ int64) error {
	f.releaseCalls++
	return f.releaseErr
}

func (f *fakeLimitCounter) Rebuild(_ context.Context, _, _ int64, _ map[int64]int64) error {
	return nil
}

// newCreateOrderMessage 构造指定阶段的创建订单消息
func newCreateOrderMessage(t *testing.T, payload *vo.CreateOrderPayload) *entity.OutboxMessage {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("序列化 payload 失败: %v", err)
	}
	return &entity.OutboxMessage{
		MessageId:   "2001:create",
		MessageType: enum.MsgTypeCreateOrder,
		Payload:     raw,
		Status:      enum.MsgStatusDispatched,
	}
}

func pendingPayload() *vo.CreateOrderPayload {
	return &vo.CreateOrderPayload{
		Stage:            enum.CreateOrderStagePending,
		OrderNo:          2001,
		UserId:           3001,
		ProgramId:        4001,
		TicketCategoryId: 5001,
		Count:            1,
		Price:            decimal.New(1990, -2),
	}
}

func readyPayload() *vo.CreateOrderPayload {
	payload := pendingPayload()
	dueAt := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	ready := *payload
	ready.Stage = enum.CreateOrderStageReady
	ready.DueAt = &dueAt
	ready.Seats = []*vo.LockedSeat{
		{SeatId: 78, RowNo: 2, ColNo: 9, Price: decimal.New(1990, -2), TicketCategoryId: 5001},
	}
	return &ready
}

// TestCreateOrderHandlerPending 验证 pending 消息触发幂等释放且不落库
func TestCreateOrderHandlerPending(t *testing.T) {
	repo := newFakeRepoForCreateOrder()
	inventory := &fakeInventory{}
	handler := NewCreateOrderHandler(repo, newFakeOutbox(func() time.Time { return time.Now() }),
		inventory, newFakeLimitCounter(), 10, 15*time.Minute, func() time.Time { return time.Now() })

	if err := handler.Handle(context.Background(), newCreateOrderMessage(t, pendingPayload())); err != nil {
		t.Fatalf("pending 消息处理失败: %v", err)
	}
	if inventory.releaseCalls != 1 {
		t.Errorf("释放调用次数 = %d，期望 1", inventory.releaseCalls)
	}
	if len(repo.orders) != 0 || len(repo.tickets) != 0 {
		t.Errorf("pending 消息不应落库，orders=%d tickets=%d", len(repo.orders), len(repo.tickets))
	}
}

// TestCreateOrderHandlerPendingReleaseError 验证 pending 释放失败向上返回，由中继退避
func TestCreateOrderHandlerPendingReleaseError(t *testing.T) {
	inventory := &fakeInventory{releaseErr: errors.New("库存不可用")}
	handler := NewCreateOrderHandler(newFakeRepoForCreateOrder(),
		newFakeOutbox(func() time.Time { return time.Now() }), inventory, newFakeLimitCounter(),
		10, 15*time.Minute, func() time.Time { return time.Now() })

	if err := handler.Handle(context.Background(), newCreateOrderMessage(t, pendingPayload())); err == nil {
		t.Fatal("pending 释放失败应返回错误")
	}
}

// TestCreateOrderHandlerReadyCommits 验证 ready 消息落库订单头、明细与延迟取消消息
func TestCreateOrderHandlerReadyCommits(t *testing.T) {
	repo := newFakeRepoForCreateOrder()
	outbox := newFakeOutbox(func() time.Time { return time.Now() })
	now := time.Date(2026, 12, 1, 11, 45, 0, 0, time.UTC)
	handler := NewCreateOrderHandler(repo, outbox, &fakeInventory{},
		newFakeLimitCounter(), 10, 15*time.Minute, func() time.Time { return now })

	if err := handler.Handle(context.Background(), newCreateOrderMessage(t, readyPayload())); err != nil {
		t.Fatalf("ready 消息处理失败: %v", err)
	}
	order, ok := repo.orders[2001]
	if !ok {
		t.Fatal("订单头未落库")
	}
	if order.OrderStatus != enum.OrderStatusNoPay {
		t.Errorf("订单状态 = %d，期望待支付", order.OrderStatus)
	}
	if !order.OrderPrice.Equal(decimal.New(1990, -2)) {
		t.Errorf("订单金额 = %s，期望 19.90", order.OrderPrice)
	}
	if len(repo.tickets) != 1 || repo.tickets[0].SeatId != 78 {
		t.Errorf("座位明细错误: %+v", repo.tickets)
	}
	if len(outbox.messages) != 1 {
		t.Fatalf("延迟取消消息数 = %d，期望 1", len(outbox.messages))
	}
	delay, err := outbox.SelectMessageByMessageId(context.Background(), "2001")
	if err != nil || delay.MessageType != enum.MsgTypeDelayCancel {
		t.Fatalf("延迟取消消息类型错误: type=%d err=%v", delay.MessageType, err)
	}
}

// TestCreateOrderHandlerReadyIdempotent 验证订单已存在时直接成功，不重复写入
func TestCreateOrderHandlerReadyIdempotent(t *testing.T) {
	repo := newFakeRepoForCreateOrder()
	repo.orders[2001] = &entity.Order{OrderNo: 2001}
	handler := NewCreateOrderHandler(repo, newFakeOutbox(func() time.Time { return time.Now() }),
		&fakeInventory{}, newFakeLimitCounter(), 10, 15*time.Minute, func() time.Time { return time.Now() })

	if err := handler.Handle(context.Background(), newCreateOrderMessage(t, readyPayload())); err != nil {
		t.Fatalf("重复投递应成功: %v", err)
	}
	if len(repo.tickets) != 0 {
		t.Errorf("重复投递不应重复写明细: %d", len(repo.tickets))
	}
}

// TestCreateOrderHandlerDeadLetterCompensates 验证重试耗尽时释放座位并扣减限购票数
func TestCreateOrderHandlerDeadLetterCompensates(t *testing.T) {
	repo := newFakeRepoForCreateOrder()
	repo.insertOrderErr = errors.New("数据库不可用")
	inventory := &fakeInventory{}
	limitCounter := newFakeLimitCounter()
	handler := NewCreateOrderHandler(repo, newFakeOutbox(func() time.Time { return time.Now() }),
		inventory, limitCounter, 1, 15*time.Minute, func() time.Time { return time.Now() })

	message := newCreateOrderMessage(t, readyPayload())
	if err := handler.Handle(context.Background(), message); !errors.Is(err, ErrUnrecoverable) {
		t.Fatalf("重试耗尽应返回不可重试错误，实际 %v", err)
	}
	if inventory.releaseCalls != 1 {
		t.Errorf("死信释放调用 = %d，期望 1", inventory.releaseCalls)
	}
	if limitCounter.releaseCalls != 1 {
		t.Errorf("限购扣减调用 = %d，期望 1", limitCounter.releaseCalls)
	}
}

// TestCreateOrderHandlerRetryKeepsMessage 验证未达上限时不补偿，交中继退避重试
func TestCreateOrderHandlerRetryKeepsMessage(t *testing.T) {
	repo := newFakeRepoForCreateOrder()
	repo.insertOrderErr = errors.New("数据库抖动")
	inventory := &fakeInventory{}
	limitCounter := newFakeLimitCounter()
	handler := NewCreateOrderHandler(repo, newFakeOutbox(func() time.Time { return time.Now() }),
		inventory, limitCounter, 10, 15*time.Minute, func() time.Time { return time.Now() })

	if err := handler.Handle(context.Background(), newCreateOrderMessage(t, readyPayload())); err == nil {
		t.Fatal("落库失败应返回错误")
	}
	if inventory.releaseCalls != 0 || limitCounter.releaseCalls != 0 {
		t.Error("未达重试上限不应补偿")
	}
}
