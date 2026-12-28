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

func (f *fakeCreateOrderRepo) CountOrders(_ context.Context, _ int64, _ int32) (int64, error) {
	return 0, nil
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

// fakePrograms 内存版节目查询端口，可控回查三态、座位与票档
type fakePrograms struct {
	state            enum.LockResultState
	seats            []*vo.LockedSeat
	ticketCategoryId int64
	err              error
	calls            int
}

var _ adapter.ProgramQueryClient = (*fakePrograms)(nil)

func (f *fakePrograms) LimitPerUser(_ context.Context, _ int64) (int64, error) {
	return 0, nil
}

func (f *fakePrograms) GetLockResult(_ context.Context, _, _, _ int64) (enum.LockResultState, []*vo.LockedSeat, error) {
	f.calls++
	if f.err != nil {
		return enum.LockResultStatePending, nil, f.err
	}
	return f.state, f.seats, nil
}

func (f *fakePrograms) ListPrograms(_ context.Context, _ []int64) ([]*vo.ProgramBrief, error) {
	return nil, nil
}

// lockedPrograms 构造回查锁定成功的端口，座位由回查结果提供
func lockedPrograms() *fakePrograms {
	return &fakePrograms{
		state:            enum.LockResultStateLocked,
		seats:            []*vo.LockedSeat{{SeatId: 78, RowNo: 2, ColNo: 9, Price: decimal.New(1990, -2), TicketCategoryId: 5001}},
		ticketCategoryId: 5001,
	}
}

// newOrderCreatedMessage 构造创建订单消息
func newOrderCreatedMessage(t *testing.T, payload *vo.CreateOrderPayload) *entity.OutboxMessage {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("序列化 payload 失败: %v", err)
	}
	return &entity.OutboxMessage{
		MessageId:   "2001:Created",
		MessageType: enum.MsgTypeOrderCreated,
		Payload:     raw,
		Status:      enum.MsgStatusDispatched,
	}
}

// createPayload 构造创建订单消息 payload，只保留受理参数，阶段由回查决定
func createPayload() *vo.CreateOrderPayload {
	return &vo.CreateOrderPayload{
		OrderNo:          2001,
		UserId:           3001,
		ProgramId:        4001,
		TicketCategoryId: 5001,
		Count:            1,
		Price:            decimal.New(1990, -2),
	}
}

// TestCreateOrderHandlerFailed 验证回查 failed 时零释放、零落库、静默终结
// program 侧失败定论意味着未锁定任何座位，限购已在同步链路回滚，无需再调释放 RPC
func TestCreateOrderHandlerFailed(t *testing.T) {
	repo := newFakeRepoForCreateOrder()
	inventory := &fakeInventory{}
	limitCounter := newFakeLimitCounter()
	programs := &fakePrograms{state: enum.LockResultStateFailed}
	handler := NewCreateOrderHandler(repo, newFakeOutbox(func() time.Time { return time.Now() }),
		inventory, programs, limitCounter, 10, 15*time.Minute, func() time.Time { return time.Now() })

	if err := handler.Handle(context.Background(), newOrderCreatedMessage(t, createPayload())); err != nil {
		t.Fatalf("failed 消息应静默终结: %v", err)
	}
	if programs.calls != 1 {
		t.Errorf("回查调用次数 = %d，期望 1", programs.calls)
	}
	if inventory.releaseCalls != 0 {
		t.Errorf("failed 定论下不应调释放座位，实际 %d 次", inventory.releaseCalls)
	}
	if limitCounter.releaseCalls != 0 {
		t.Errorf("failed 定论下不应再回滚限购，实际 %d 次", limitCounter.releaseCalls)
	}
	if len(repo.orders) != 0 || len(repo.tickets) != 0 {
		t.Errorf("failed 消息不应落库，orders=%d tickets=%d", len(repo.orders), len(repo.tickets))
	}
}

// TestCreateOrderHandlerPendingRetries 验证回查 pending 返回普通可重试错误且不补偿
func TestCreateOrderHandlerPendingRetries(t *testing.T) {
	repo := newFakeRepoForCreateOrder()
	inventory := &fakeInventory{}
	limitCounter := newFakeLimitCounter()
	programs := &fakePrograms{state: enum.LockResultStatePending}
	handler := NewCreateOrderHandler(repo, newFakeOutbox(func() time.Time { return time.Now() }),
		inventory, programs, limitCounter, 10, 15*time.Minute, func() time.Time { return time.Now() })

	err := handler.Handle(context.Background(), newOrderCreatedMessage(t, createPayload()))
	if err == nil {
		t.Fatal("pending 应返回可重试错误")
	}
	if errors.Is(err, errorx.ErrUnrecoverable) {
		t.Fatalf("pending 不应是不可重试错误: %v", err)
	}
	if inventory.releaseCalls != 0 || limitCounter.releaseCalls != 0 || len(repo.orders) != 0 {
		t.Error("未达重试上限不应补偿或落库")
	}
}

// TestCreateOrderHandlerLockedCommits 验证回查 locked 时按回查座位落库并写延迟取消消息
func TestCreateOrderHandlerLockedCommits(t *testing.T) {
	repo := newFakeRepoForCreateOrder()
	outbox := newFakeOutbox(func() time.Time { return time.Now() })
	now := time.Date(2026, 12, 1, 11, 45, 0, 0, time.UTC)
	programs := lockedPrograms()
	handler := NewCreateOrderHandler(repo, outbox, &fakeInventory{},
		programs, newFakeLimitCounter(), 10, 15*time.Minute, func() time.Time { return now })

	if err := handler.Handle(context.Background(), newOrderCreatedMessage(t, createPayload())); err != nil {
		t.Fatalf("locked 消息处理失败: %v", err)
	}
	if programs.calls != 1 {
		t.Errorf("回查调用次数 = %d，期望 1", programs.calls)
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
	if len(repo.tickets) != 1 || repo.tickets[0].SeatId != 78 ||
		repo.tickets[0].RowNo != 2 || repo.tickets[0].ColNo != 9 ||
		repo.tickets[0].TicketCategoryId != 5001 {
		t.Fatalf("回查座位明细错误: %+v", repo.tickets)
	}
	if len(outbox.messages) != 1 {
		t.Fatalf("延迟取消消息数 = %d，期望 1", len(outbox.messages))
	}
	delay, err := outbox.SelectMessageByMessageId(context.Background(), "2001")
	if err != nil || delay.MessageType != enum.MsgTypeDelayCancel {
		t.Fatalf("延迟取消消息类型错误: type=%d err=%v", delay.MessageType, err)
	}
	var delayPayload vo.DelayCancelPayload
	if err := json.Unmarshal(delay.Payload, &delayPayload); err != nil {
		t.Fatalf("解析延迟取消 payload 失败: %v", err)
	}
	wantDueAt := now.Add(15 * time.Minute)
	if !delayPayload.DueAt.Equal(wantDueAt) {
		t.Errorf("延迟取消到期时间 = %v，期望 %v", delayPayload.DueAt, wantDueAt)
	}
	if !order.CreatedAt.Equal(now) || !order.PayDeadline.Equal(wantDueAt) {
		t.Errorf("落库时间锚点错误: created_at=%v pay_deadline=%v，期望 %v / %v",
			order.CreatedAt, order.PayDeadline, now, wantDueAt)
	}
	if !order.PayDeadline.Equal(delayPayload.DueAt) {
		t.Errorf("支付截止时间与延迟取消 DueAt 不同源: %v != %v", order.PayDeadline, delayPayload.DueAt)
	}
}

// TestCreateOrderHandlerLockedIdempotent 验证订单已存在时直接成功，不重复写入
func TestCreateOrderHandlerLockedIdempotent(t *testing.T) {
	repo := newFakeRepoForCreateOrder()
	repo.orders[2001] = &entity.Order{OrderNo: 2001}
	handler := NewCreateOrderHandler(repo, newFakeOutbox(func() time.Time { return time.Now() }),
		&fakeInventory{}, lockedPrograms(), newFakeLimitCounter(),
		10, 15*time.Minute, func() time.Time { return time.Now() })

	if err := handler.Handle(context.Background(), newOrderCreatedMessage(t, createPayload())); err != nil {
		t.Fatalf("重复投递应成功: %v", err)
	}
	if len(repo.tickets) != 0 {
		t.Errorf("重复投递不应重复写明细: %d", len(repo.tickets))
	}
}

// TestCreateOrderHandlerDeadLetterCompensates 验证落库失败耗尽与回查 pending 耗尽都走死信补偿
func TestCreateOrderHandlerDeadLetterCompensates(t *testing.T) {
	t.Run("落库失败耗尽", func(t *testing.T) {
		repo := newFakeRepoForCreateOrder()
		repo.insertOrderErr = errors.New("数据库不可用")
		inventory := &fakeInventory{}
		limitCounter := newFakeLimitCounter()
		handler := NewCreateOrderHandler(repo, newFakeOutbox(func() time.Time { return time.Now() }),
			inventory, lockedPrograms(), limitCounter, 1, 15*time.Minute, func() time.Time { return time.Now() })

		message := newOrderCreatedMessage(t, createPayload())
		if err := handler.Handle(context.Background(), message); !errors.Is(err, errorx.ErrUnrecoverable) {
			t.Fatalf("落库重试耗尽应返回不可重试错误，实际 %v", err)
		}
		if inventory.releaseCalls != 1 {
			t.Errorf("死信释放调用 = %d，期望 1", inventory.releaseCalls)
		}
		if limitCounter.releaseCalls != 1 {
			t.Errorf("限购扣减调用 = %d，期望 1", limitCounter.releaseCalls)
		}
	})

	t.Run("回查 pending 耗尽", func(t *testing.T) {
		repo := newFakeRepoForCreateOrder()
		inventory := &fakeInventory{}
		limitCounter := newFakeLimitCounter()
		programs := &fakePrograms{state: enum.LockResultStatePending}
		handler := NewCreateOrderHandler(repo, newFakeOutbox(func() time.Time { return time.Now() }),
			inventory, programs, limitCounter, 1, 15*time.Minute, func() time.Time { return time.Now() })

		message := newOrderCreatedMessage(t, createPayload())
		if err := handler.Handle(context.Background(), message); !errors.Is(err, errorx.ErrUnrecoverable) {
			t.Fatalf("pending 重试耗尽应返回不可重试错误，实际 %v", err)
		}
		if programs.calls != 1 {
			t.Errorf("回查调用次数 = %d，期望 1", programs.calls)
		}
		if inventory.releaseCalls != 1 {
			t.Errorf("死信释放调用 = %d，期望 1", inventory.releaseCalls)
		}
		if limitCounter.releaseCalls != 1 {
			t.Errorf("限购扣减调用 = %d，期望 1", limitCounter.releaseCalls)
		}
	})
}

// TestCreateOrderHandlerRetryKeepsMessage 验证未达上限时不补偿，交中继退避重试
func TestCreateOrderHandlerRetryKeepsMessage(t *testing.T) {
	repo := newFakeRepoForCreateOrder()
	repo.insertOrderErr = errors.New("数据库抖动")
	inventory := &fakeInventory{}
	limitCounter := newFakeLimitCounter()
	handler := NewCreateOrderHandler(repo, newFakeOutbox(func() time.Time { return time.Now() }),
		inventory, lockedPrograms(), limitCounter, 10, 15*time.Minute, func() time.Time { return time.Now() })

	if err := handler.Handle(context.Background(), newOrderCreatedMessage(t, createPayload())); err == nil {
		t.Fatal("落库失败应返回错误")
	}
	if inventory.releaseCalls != 0 || limitCounter.releaseCalls != 0 {
		t.Error("未达重试上限不应补偿")
	}
}

// TestBuildTicketsFromSeatsFallback 验证座位价格与票档为零时回退到受理 payload
func TestBuildTicketsFromSeatsFallback(t *testing.T) {
	payload := createPayload()
	payload.TicketCategoryId = 6001
	seats := []*vo.LockedSeat{{SeatId: 79, RowNo: 3, ColNo: 4}}
	tickets := buildTicketsFromSeats(payload, seats)
	if len(tickets) != 1 {
		t.Fatalf("票务数量 = %d，期望 1", len(tickets))
	}
	if !tickets[0].Price.Equal(payload.Price) {
		t.Errorf("零价回退错误: %s，期望 %s", tickets[0].Price, payload.Price)
	}
	if tickets[0].TicketCategoryId != 6001 {
		t.Errorf("零票档回退 = %d，期望 6001", tickets[0].TicketCategoryId)
	}
}
