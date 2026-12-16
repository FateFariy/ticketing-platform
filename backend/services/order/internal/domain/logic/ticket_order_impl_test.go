package logic

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/adapter"
	outboxlogic "github.com/swiftbit/ticketing-platform/services/order/internal/domain/logic/outbox"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/aggregate"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/order/internal/error"
)

type fakeRepo struct {
	orders          map[int64]*entity.Order
	users           map[int64][]*entity.OrderTicket
	insertErr       error
	ticketErr       error
	list            []*entity.Order
	lastStatus      int32
	lastPage        int32
	lastPageSize    int32
	countTotal      int64
	lastCountStatus int32
	casMiss         bool             // 条件更新强制未命中，模拟并发输家
	casMissOnce     bool             // 仅首次条件更新未命中，模拟一次并发后由重读裁定
	casWinner       enum.OrderStatus // casMiss 时模拟并发胜出者写入的终态
	casCalls        int
	external        map[int64]enum.OrderStatus // 并发胜出者在本事务之外提交的状态，回滚时保留
	expectedSeen    enum.OrderStatus
	targetSeen      enum.OrderStatus
	channelCalls    int    // 渠道覆盖写入次数
	lastChannel     string // 最近一次写入的渠道
	inTx            bool   // 当前是否处于 Do 事务回调内，供 fake 观测事务边界
}

var _ adapter.TicketOrderRepository = (*fakeRepo)(nil)

// Do 模拟事务边界：回调失败时回滚本事务内的订单状态，但保留并发胜出者已提交的状态
func (r *fakeRepo) Do(ctx context.Context, fn func(context.Context) error) error {
	snapshot := make(map[int64]*entity.Order, len(r.orders))
	for orderNo, order := range r.orders {
		copied := *order
		snapshot[orderNo] = &copied
	}
	r.inTx = true
	err := fn(ctx)
	r.inTx = false
	if err != nil {
		r.orders = snapshot
		for orderNo, status := range r.external {
			if order, ok := r.orders[orderNo]; ok {
				order.OrderStatus = status
			}
		}
		r.external = nil
		return err
	}
	r.external = nil
	return nil
}

func (r *fakeRepo) InsertOrder(_ context.Context, order *entity.Order) error {
	if r.insertErr != nil {
		return r.insertErr
	}
	stored := *order
	r.orders[order.OrderNo] = &stored
	return nil
}

func (r *fakeRepo) InsertOrderTickets(_ context.Context, tickets []*entity.OrderTicket) error {
	if r.ticketErr != nil {
		return r.ticketErr
	}
	if len(tickets) > 0 {
		r.users[tickets[0].OrderNo] = tickets
	}
	return nil
}

func (r *fakeRepo) SelectOrderByNo(_ context.Context, orderNo int64) (*entity.Order, error) {
	order, ok := r.orders[orderNo]
	if !ok {
		return nil, errorx.ErrOrderNotFound.Format(orderNo)
	}
	copied := *order
	return &copied, nil
}

func (r *fakeRepo) ListOrderTickets(_ context.Context, orderNo int64) ([]*entity.OrderTicket, error) {
	return r.users[orderNo], nil
}

func (r *fakeRepo) ListOrders(_ context.Context, _ int64, status int32, page, pageSize int32) ([]*entity.Order, error) {
	r.lastStatus, r.lastPage, r.lastPageSize = status, page, pageSize
	return r.list, nil
}

func (r *fakeRepo) CountOrders(_ context.Context, _ int64, status int32) (int64, error) {
	r.lastCountStatus = status
	return r.countTotal, nil
}

func (r *fakeRepo) UpdateOrderStatus(_ context.Context, orderNo int64,
	prevStatus, toStatus enum.OrderStatus) (int64, error) {
	r.casCalls++
	r.expectedSeen, r.targetSeen = prevStatus, toStatus
	order, ok := r.orders[orderNo]
	if !ok || order.OrderStatus != prevStatus {
		return 0, nil
	}
	if r.casMiss || r.casMissOnce {
		r.casMissOnce = false
		order.OrderStatus = r.casWinner
		if r.external == nil {
			r.external = map[int64]enum.OrderStatus{}
		}
		r.external[orderNo] = r.casWinner
		return 0, nil
	}
	order.OrderStatus = toStatus
	return 1, nil
}

func (r *fakeRepo) ListActiveTicketCounts(_ context.Context, _, _ int64) (map[int64]int64, error) {
	return nil, nil
}

func (r *fakeRepo) UpdateOrder(_ context.Context, orderNo int64, order *entity.Order) error {
	r.channelCalls++
	r.lastChannel = order.PayChannel
	stored, ok := r.orders[orderNo]
	if !ok {
		return errorx.ErrOrderNotFound.Format(orderNo)
	}
	stored.PayChannel = order.PayChannel
	return nil
}

type fakeInventory struct {
	lockErr      error
	releaseErr   error
	confirmErr   error
	reclaimErr   error
	seats        []*vo.LockedSeat
	lockCalls    int
	releaseCalls int
	confirmCalls int
	reclaimCalls int
}

var _ adapter.SeatInventoryClient = (*fakeInventory)(nil)

// fakeLimitCounter 内存版限购计数，按成员集合模拟 SADD/SREM 幂等语义
type fakeLimitCounter struct {
	reserveOK    bool
	reserveErr   error
	releaseErr   error
	limit        int64
	members      map[string]struct{}
	reserveCalls int
	releaseCalls int
}

var _ adapter.LimitCounter = (*fakeLimitCounter)(nil)

func newFakeLimitCounter() *fakeLimitCounter {
	return &fakeLimitCounter{reserveOK: true, members: map[string]struct{}{}}
}

func (f *fakeLimitCounter) TryReserve(_ context.Context, _, _, orderNo, count, limit int64) (bool, error) {
	f.reserveCalls++
	if f.reserveErr != nil {
		return false, f.reserveErr
	}
	if !f.reserveOK {
		return false, nil
	}
	if limit <= 0 || count <= 0 {
		return true, nil
	}
	f.limit = limit
	for seq := int64(0); seq < count; seq++ {
		f.members[strconv.FormatInt(orderNo, 10)+":"+strconv.FormatInt(seq, 10)] = struct{}{}
	}
	if int64(len(f.members)) > limit {
		for seq := int64(0); seq < count; seq++ {
			delete(f.members, strconv.FormatInt(orderNo, 10)+":"+strconv.FormatInt(seq, 10))
		}
		return false, nil
	}
	return true, nil
}

func (f *fakeLimitCounter) Release(_ context.Context, _, _, orderNo, count int64) error {
	f.releaseCalls++
	if f.releaseErr != nil {
		return f.releaseErr
	}
	for seq := int64(0); seq < count; seq++ {
		delete(f.members, strconv.FormatInt(orderNo, 10)+":"+strconv.FormatInt(seq, 10))
	}
	return nil
}

func (f *fakeLimitCounter) Rebuild(_ context.Context, _, _ int64, counts map[int64]int64) error {
	f.members = map[string]struct{}{}
	for orderNo, count := range counts {
		for seq := int64(0); seq < count; seq++ {
			f.members[strconv.FormatInt(orderNo, 10)+":"+strconv.FormatInt(seq, 10)] = struct{}{}
		}
	}
	return nil
}

func (f *fakeInventory) LockSeats(_ context.Context, _ *vo.SeatSelection) ([]*vo.LockedSeat, error) {
	f.lockCalls++
	if f.lockErr != nil {
		return nil, f.lockErr
	}
	if f.seats != nil {
		return f.seats, nil
	}
	return []*vo.LockedSeat{{SeatId: 78, RowNo: 2, ColNo: 9,
		Price: common.RequireFromString("19.90"), TicketCategoryId: 56}}, nil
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

type fakePayClient struct {
	payUrl      string
	err         error
	calls       int
	lastAmount  string
	lastChannel string

	cancelErr         error
	cancelCalls       int
	lastCancelOrderNo int64
	lastCancelChannel string

	refundErr         error
	refundCalls       int
	lastRefundOrderNo int64
	lastRefundAmount  string
	lastRefundChannel string
}

var _ adapter.PayClient = (*fakePayClient)(nil)

func (f *fakePayClient) InitiatePay(_ context.Context, _ int64, amount common.Decimal, channel string) (string, error) {
	f.calls++
	f.lastAmount, f.lastChannel = amount.StringFixed(2), channel
	return f.payUrl, f.err
}

func (f *fakePayClient) CancelPay(_ context.Context, orderNo int64, channel string) error {
	f.cancelCalls++
	f.lastCancelOrderNo, f.lastCancelChannel = orderNo, channel
	return f.cancelErr
}

func (f *fakePayClient) RefundPay(_ context.Context, orderNo int64, amount common.Decimal, channel string) error {
	f.refundCalls++
	f.lastRefundOrderNo, f.lastRefundAmount, f.lastRefundChannel = orderNo, amount.StringFixed(2), channel
	return f.refundErr
}

// eventHandler 在测试中把领域事件还原为下游调用，保留既有端到端断言
type eventHandler struct {
	msgType   enum.MsgType
	inventory *fakeInventory
	pay       *fakePayClient
	limit     *fakeLimitCounter
}

var _ outboxlogic.Handler = (*eventHandler)(nil)

func (h *eventHandler) MessageType() enum.MsgType { return h.msgType }

func (h *eventHandler) Handle(ctx context.Context, message *entity.OutboxMessage) error {
	switch message.MessageType {
	case enum.MsgTypeOrderCancelled:
		var payload vo.OrderCancelledEventPayload
		if err := json.Unmarshal(message.Payload, &payload); err != nil {
			return err
		}
		if err := h.inventory.ReleaseSeats(ctx, eventSeatDetail(payload.Seat)); err != nil {
			return err
		}
		if payload.PayChannel != "" {
			if err := h.pay.CancelPay(ctx, payload.Seat.OrderNo, payload.PayChannel); err != nil {
				return err
			}
		}
		return h.limit.Release(ctx, payload.Seat.UserId, payload.Seat.ProgramId, payload.Seat.OrderNo,
			payload.Seat.Count)
	case enum.MsgTypeOrderPaid:
		var payload vo.OrderPaidEventPayload
		if err := json.Unmarshal(message.Payload, &payload); err != nil {
			return err
		}
		return h.inventory.ConfirmSeats(ctx, eventSeatDetail(payload.Seat))
	case enum.MsgTypeOrderRefunded:
		var payload vo.OrderRefundedEventPayload
		if err := json.Unmarshal(message.Payload, &payload); err != nil {
			return err
		}
		if err := h.inventory.ReclaimSeats(ctx, eventSeatDetail(payload.Seat)); err != nil {
			return err
		}
		if err := h.pay.RefundPay(ctx, payload.Seat.OrderNo, payload.Amount, payload.PayChannel); err != nil {
			return err
		}
		return h.limit.Release(ctx, payload.Seat.UserId, payload.Seat.ProgramId, payload.Seat.OrderNo,
			payload.Seat.Count)
	default:
		return nil
	}
}

func eventSeatDetail(seat *vo.OrderEventSeatPayload) *aggregate.OrderDetail {
	tickets := make([]*entity.OrderTicket, 0, len(seat.SeatIds))
	for _, seatId := range seat.SeatIds {
		tickets = append(tickets, &entity.OrderTicket{
			OrderNo: seat.OrderNo, ProgramId: seat.ProgramId,
			TicketCategoryId: seat.TicketCategoryId, SeatId: seatId,
		})
	}
	return &aggregate.OrderDetail{
		Order: &entity.Order{
			OrderNo: seat.OrderNo, UserId: seat.UserId,
			ProgramId: seat.ProgramId, TicketCategoryId: seat.TicketCategoryId,
		},
		Tickets: tickets,
	}
}

type fakePrograms struct {
	limit            int64
	state            enum.LockResultState
	seats            []*vo.LockedSeat
	ticketCategoryId int64
	err              error
	calls            int
	stateCalls       int
	briefs           []*vo.ProgramBrief
	listErr          error
	listCalls        int
	lastProgramIds   []int64
}

var _ adapter.ProgramQueryClient = (*fakePrograms)(nil)

func (f *fakePrograms) LimitPerUser(_ context.Context, _ int64) (int64, error) {
	f.calls++
	if f.err != nil {
		return 0, f.err
	}
	return f.limit, nil
}

func (f *fakePrograms) GetLockResult(_ context.Context, _, _, _ int64) (enum.LockResultState, []*vo.LockedSeat, error) {
	f.stateCalls++
	return f.state, f.seats, nil
}

func (f *fakePrograms) ListPrograms(_ context.Context, programIds []int64) ([]*vo.ProgramBrief, error) {
	f.listCalls++
	f.lastProgramIds = programIds
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.briefs, nil
}

type fakeDelay struct {
	pushed []int64
	dues   []time.Time
	err    error
}

var _ outboxlogic.Handler = (*fakeDelay)(nil)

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

type fakeIdem struct {
	values map[string]int64 // 存已持久化的 orderNo
	keys   []string         // 记录每次 TryAcquire 使用的幂等键
}

var _ adapter.IdempotencyGuard = (*fakeIdem)(nil)

func (f *fakeIdem) TryAcquire(_ context.Context, key string, _ time.Duration,
	result any, compute func() error) (bool, error) {
	f.keys = append(f.keys, key)
	if orderNo, ok := f.values[key]; ok && orderNo != 0 {
		// 命中幂等：反序列化到 result
		if p, ok := result.(*int64); ok {
			*p = orderNo
		}
		return false, nil
	}
	// 首次：占位
	f.values[key] = 0

	if err := compute(); err != nil {
		delete(f.values, key) // 业务失败清除占位
		return true, err
	}
	// 模拟持久化：result 是 &int64
	if p, ok := result.(*int64); ok {
		f.values[key] = *p
	}
	return true, nil
}

type testDeps struct {
	logic     *TicketOrderLogicImpl
	repo      *fakeRepo
	outbox    *fakeOutbox
	inventory *fakeInventory
	programs  *fakePrograms
	pay       *fakePayClient
	delay     *fakeDelay
	idem      *fakeIdem
	limit     *fakeLimitCounter
	relay     *outboxlogic.Relay
	sleeps    []time.Duration
}

func newTestLogic(t *testing.T) *testDeps {
	t.Helper()
	now := time.Date(2026, 11, 11, 10, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	repo := &fakeRepo{
		orders: map[int64]*entity.Order{},
		users:  map[int64][]*entity.OrderTicket{},
	}
	outbox := newFakeOutbox(clock)
	outbox.txActive = func() bool { return repo.inTx }
	inventory := &fakeInventory{}
	programs := &fakePrograms{limit: 6, state: enum.LockResultStateLocked,
		seats: []*vo.LockedSeat{{SeatId: 78, RowNo: 2, ColNo: 9,
			Price: common.RequireFromString("19.90"), TicketCategoryId: 56}},
		ticketCategoryId: 56}
	pay := &fakePayClient{payUrl: "https://mock.pay.local/pay/1001"}
	delay := &fakeDelay{}
	idem := &fakeIdem{values: map[string]int64{}}
	limit := newFakeLimitCounter()
	relay, err := outboxlogic.NewRelay(outbox, []outboxlogic.Handler{
		outboxlogic.NewCreateOrderHandler(repo, outbox, inventory, programs, limit, 10, 15*time.Minute, clock),
		delay,
		&eventHandler{msgType: enum.MsgTypeOrderCancelled, inventory: inventory, pay: pay, limit: limit},
		&eventHandler{msgType: enum.MsgTypeOrderPaid, inventory: inventory, pay: pay, limit: limit},
		&eventHandler{msgType: enum.MsgTypeOrderRefunded, inventory: inventory, pay: pay, limit: limit},
	}, outboxlogic.RelayOptions{
		Interval:    time.Second,
		BatchSize:   100,
		Lease:       30 * time.Second,
		MaxRetry:    10,
		BackoffBase: time.Second,
		BackoffMax:  time.Minute,
	}, clock)
	if err != nil {
		t.Fatalf("构造中继失败: %v", err)
	}
	d := &testDeps{repo: repo, outbox: outbox, inventory: inventory, programs: programs,
		pay: pay, delay: delay, idem: idem, limit: limit, relay: relay}
	d.logic = NewTicketOrderLogic(
		repo, outbox, inventory, programs, pay, idem, limit, relay,
		clock,
		15*time.Minute, 3*time.Second,
	)
	return d
}

// createOrder 下单并驱动中继完成落库，供生命周期测试使用
func (d *testDeps) createOrder(ctx context.Context, cmd *vo.OrderCommand) (*aggregate.OrderDetail, error) {
	detail, err := d.logic.CreateOrder(ctx, cmd)
	if err != nil {
		return nil, err
	}
	if _, err := d.relay.RunOnce(ctx); err != nil {
		return nil, err
	}
	return detail, nil
}

func sampleCmd() *vo.OrderCommand {
	return &vo.OrderCommand{
		UserId: 12, ProgramId: 34, TicketCategoryId: 56, Type: enum.SeatSelectSpecified,
		SeatIds: []int64{78}, Count: 1,
		Price: common.RequireFromString("19.90"), TicketUserIds: []int64{1},
	}
}

func createSample(t *testing.T, d *testDeps) *aggregate.OrderDetail {
	t.Helper()
	order, err := d.createOrder(context.Background(), sampleCmd())
	if err != nil {
		t.Fatalf("创建订单失败: %v", err)
	}
	return order
}

// TestCreateOrderSuccess 验证受理返回订单号、消息单阶段写入与后台落库
func TestCreateOrderSuccess(t *testing.T) {
	d := newTestLogic(t)
	ctx := context.Background()

	order, err := d.logic.CreateOrder(ctx, sampleCmd())
	if err != nil {
		t.Fatalf("创建订单失败: %v", err)
	}
	if order.Order.OrderNo <= 0 {
		t.Errorf("订单号应为正数普通雪花 ID，实际 %d", order.Order.OrderNo)
	}
	if !order.Order.OrderPrice.Equal(common.RequireFromString("19.90")) {
		t.Errorf("订单金额 = %s，期望 19.90", order.Order.OrderPrice.StringFixed(2))
	}
	if d.inventory.lockCalls != 1 || len(d.repo.orders) != 0 {
		t.Errorf("受理时应锁座一次且不落库，lock=%d orders=%d", d.inventory.lockCalls, len(d.repo.orders))
	}
	createMessage := d.outbox.messages[strconv.FormatInt(order.Order.OrderNo, 10)+":created"]
	if createMessage == nil || createMessage.MessageType != enum.MsgTypeOrderCreated {
		t.Fatalf("应存在创建订单消息，实际 %+v", createMessage)
	}
	var payload vo.CreateOrderPayload
	if err := json.Unmarshal(createMessage.Payload, &payload); err != nil {
		t.Fatalf("解析创建消息 payload 失败: %v", err)
	}
	if payload.OrderNo != order.Order.OrderNo || payload.Count != 1 ||
		!payload.Price.Equal(common.RequireFromString("19.90")) {
		t.Errorf("单阶段 payload 内容错误: %+v", payload)
	}
	var raw map[string]any
	if err := json.Unmarshal(createMessage.Payload, &raw); err != nil {
		t.Fatalf("解析原始 payload 失败: %v", err)
	}
	for _, key := range []string{"stage", "seats", "dueAt"} {
		if _, ok := raw[key]; ok {
			t.Errorf("单阶段 payload 不应包含 %s 字段: %v", key, raw)
		}
	}
	if createMessage.NextRetryAt != nil {
		t.Errorf("创建消息 NextRetryAt 应为 NULL，实际 %v", *createMessage.NextRetryAt)
	}
	if _, err := d.logic.GetOrder(ctx, order.Order.OrderNo, 12); !errors.Is(err, errorx.ErrOrderNotFound) {
		t.Errorf("落库前查询应返回订单不存在，实际 %v", err)
	}

	if _, err := d.relay.RunOnce(ctx); err != nil {
		t.Fatalf("中继落库失败: %v", err)
	}
	if len(d.repo.orders) != 1 || len(d.repo.orders[order.Order.OrderNo].OrderPrice.StringFixed(2)) == 0 {
		t.Fatalf("落库后应有一笔订单，实际 %d", len(d.repo.orders))
	}
	tickets := d.repo.users[order.Order.OrderNo]
	if len(tickets) != 1 || tickets[0].SeatId != 78 {
		t.Errorf("座位明细错误: %+v", tickets)
	}
	delayMessage := d.outbox.messages[strconv.FormatInt(order.Order.OrderNo, 10)]
	if delayMessage == nil || delayMessage.MessageType != enum.MsgTypeDelayCancel {
		t.Fatalf("落库后应写入延迟取消消息，实际 %+v", delayMessage)
	}
	if _, err := d.logic.GetOrder(ctx, order.Order.OrderNo, 12); err != nil {
		t.Errorf("落库后应可查询详情: %v", err)
	}
}

// TestCreateOrderPurchaseLimit 超出节目限购阈值返回 4006 且不锁座、不落库
func TestCreateOrderPurchaseLimit(t *testing.T) {
	d := newTestLogic(t)
	d.limit.reserveOK = false
	_, err := d.logic.CreateOrder(context.Background(), sampleCmd())
	if !errors.Is(err, errorx.ErrPurchaseLimitExceeded) {
		t.Fatalf("应返回 4006，实际 %v", err)
	}
	if d.inventory.lockCalls != 0 || len(d.repo.orders) != 0 {
		t.Errorf("超限不应锁座或落库，lock=%d orders=%d", d.inventory.lockCalls, len(d.repo.orders))
	}
}

// TestCreateOrderUnlimited 节目限购阈值为 0 时不拦截且不写计数
func TestCreateOrderUnlimited(t *testing.T) {
	d := newTestLogic(t)
	d.programs.limit = 0
	if _, err := d.createOrder(context.Background(), sampleCmd()); err != nil {
		t.Fatalf("不限购节目不应拦截，实际 %v", err)
	}
	if d.inventory.lockCalls != 1 || len(d.repo.orders) != 1 {
		t.Errorf("不限购应正常锁座与落库，lock=%d orders=%d", d.inventory.lockCalls, len(d.repo.orders))
	}
	if d.limit.reserveCalls != 0 {
		t.Errorf("不限购不应累加计数，reserve=%d", d.limit.reserveCalls)
	}
}

// TestCreateOrderProgramQueryFailed 读取限购阈值失败时在锁座前返回
func TestCreateOrderProgramQueryFailed(t *testing.T) {
	d := newTestLogic(t)
	d.programs.err = errors.New("program 不可用")
	if _, err := d.logic.CreateOrder(context.Background(), sampleCmd()); err == nil {
		t.Fatal("读取限购阈值失败应返回错误")
	}
	if d.inventory.lockCalls != 0 || len(d.repo.orders) != 0 || len(d.outbox.messages) != 0 {
		t.Errorf("阈值读取失败不应锁座、落库或写消息，lock=%d orders=%d messages=%d",
			d.inventory.lockCalls, len(d.repo.orders), len(d.outbox.messages))
	}
}

// TestCreateOrderLockSeatsFailed 锁座失败不落库，创建消息保留待中继回查
func TestCreateOrderLockSeatsFailed(t *testing.T) {
	d := newTestLogic(t)
	d.inventory.lockErr = errors.New("座位已占用")
	if _, err := d.logic.CreateOrder(context.Background(), sampleCmd()); err == nil {
		t.Fatal("锁座失败应返回错误")
	}
	if len(d.repo.orders) != 0 {
		t.Errorf("锁座失败不应落库，orders=%d", len(d.repo.orders))
	}
	if countOutboxType(d, enum.MsgTypeOrderCreated) != 1 {
		t.Errorf("锁座失败应保留 1 条 pending 创建消息，实际 %d", countOutboxType(d, enum.MsgTypeOrderCreated))
	}
	for _, message := range d.outbox.messages {
		if message.MessageType == enum.MsgTypeOrderCreated && message.NextRetryAt != nil {
			t.Errorf("锁座失败消息 NextRetryAt 应为 NULL，实际 %v", *message.NextRetryAt)
		}
	}
}

// TestCreateOrderIdempotent 去重窗口内双击返回同一订单号且只锁座一次
func TestCreateOrderIdempotent(t *testing.T) {
	d := newTestLogic(t)
	ctx := context.Background()
	first, err := d.logic.CreateOrder(ctx, sampleCmd())
	if err != nil {
		t.Fatalf("首次创建失败: %v", err)
	}
	second, err := d.logic.CreateOrder(ctx, sampleCmd())
	if err != nil {
		t.Fatalf("重复请求应返回一致结果，实际 %v", err)
	}
	if second.Order.OrderNo != first.Order.OrderNo {
		t.Errorf("重复请求订单号 %d，期望 %d", second.Order.OrderNo, first.Order.OrderNo)
	}
	if d.inventory.lockCalls != 1 {
		t.Errorf("双击应只锁座一次，实际 %d", d.inventory.lockCalls)
	}
	if _, err := d.relay.RunOnce(ctx); err != nil {
		t.Fatalf("中继落库失败: %v", err)
	}
	if len(d.repo.orders) != 1 {
		t.Errorf("双击应只落一单，实际 %d", len(d.repo.orders))
	}
}

// TestCreateOrderLimitByTicketCount 同一订单多张票按票数累加，重复受理不重复计数
func TestCreateOrderLimitByTicketCount(t *testing.T) {
	d := newTestLogic(t)
	d.programs.limit = 2
	cmd := sampleCmd()
	cmd.SeatIds = []int64{78, 79}
	cmd.Count = 2

	if _, err := d.logic.CreateOrder(context.Background(), cmd); err != nil {
		t.Fatalf("首次创建失败: %v", err)
	}
	if got := len(d.limit.members); got != 2 {
		t.Fatalf("占用成员数 = %d，期望 2", got)
	}
	if _, err := d.logic.CreateOrder(context.Background(), cmd); err != nil {
		t.Fatalf("幂等窗口内重复提交应成功: %v", err)
	}
	if got := len(d.limit.members); got != 2 {
		t.Fatalf("重复提交后成员数 = %d，期望 2", got)
	}
}

// TestCreateOrderLockSeatsFailedRollsBackLimit 锁座失败回滚限购计数
func TestCreateOrderLockSeatsFailedRollsBackLimit(t *testing.T) {
	d := newTestLogic(t)
	d.inventory.lockErr = errors.New("座位已占用")
	if _, err := d.logic.CreateOrder(context.Background(), sampleCmd()); err == nil {
		t.Fatal("锁座失败应返回错误")
	}
	if d.limit.releaseCalls != 1 {
		t.Fatalf("锁座失败应回滚一次，实际 %d", d.limit.releaseCalls)
	}
	if len(d.limit.members) != 0 {
		t.Fatalf("回滚后成员数应为 0，实际 %d", len(d.limit.members))
	}
}

// TestCreateOrderLimitCounterUnavailable Redis 计数不可用时拒绝下单
func TestCreateOrderLimitCounterUnavailable(t *testing.T) {
	d := newTestLogic(t)
	d.limit.reserveErr = errors.New("redis 不可用")
	if _, err := d.logic.CreateOrder(context.Background(), sampleCmd()); err == nil {
		t.Fatal("限购计数不可用应拒绝下单")
	}
	if d.inventory.lockCalls != 0 || len(d.outbox.messages) != 0 {
		t.Errorf("计数不可用不应锁座或写消息，lock=%d messages=%d",
			d.inventory.lockCalls, len(d.outbox.messages))
	}
	if d.limit.releaseCalls != 0 {
		t.Errorf("累加未成功不应执行回滚，release=%d", d.limit.releaseCalls)
	}
}

// TestCreateOrderInsertMessageFailedRollsBackLimit 写创建消息失败时回滚限购计数
func TestCreateOrderInsertMessageFailedRollsBackLimit(t *testing.T) {
	d := newTestLogic(t)
	d.outbox.enqueueErr = errors.New("outbox 不可用")
	if _, err := d.logic.CreateOrder(context.Background(), sampleCmd()); err == nil {
		t.Fatal("写入创建消息失败应返回错误")
	}
	if d.limit.releaseCalls != 1 || len(d.limit.members) != 0 {
		t.Fatalf("受理失败应回滚限购，release=%d members=%d", d.limit.releaseCalls, len(d.limit.members))
	}
}

// TestGetOrderOwnership 本人成功、他人与不存在均返回 4001
func TestGetOrderOwnership(t *testing.T) {
	d := newTestLogic(t)
	order := createSample(t, d)
	ctx := context.Background()
	if _, err := d.logic.GetOrder(ctx, order.Order.OrderNo, 12); err != nil {
		t.Errorf("本人查询应成功: %v", err)
	}
	for _, tt := range []struct {
		name    string
		orderNo int64
		userId  int64
	}{
		{name: "他人订单", orderNo: order.Order.OrderNo, userId: 13},
		{name: "不存在的订单", orderNo: 9999, userId: 12},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := d.logic.GetOrder(ctx, tt.orderNo, tt.userId); !errors.Is(err, errorx.ErrOrderNotFound) {
				t.Errorf("应返回 4001，实际 %v", err)
			}
		})
	}
}

// TestProgramBriefsDedupAndMap fake 端口单测：断言入参去重排序与返回值按 ID 映射
func TestProgramBriefsDedupAndMap(t *testing.T) {
	d := newTestLogic(t)
	d.programs.briefs = []*vo.ProgramBrief{
		{ProgramId: 56, Title: "节目B"}, {ProgramId: 34, Title: "节目A"},
	}
	got, err := d.logic.programBriefs(context.Background(), 56, 34, 56, 34)
	if err != nil {
		t.Fatalf("批量查询失败: %v", err)
	}
	if d.programs.listCalls != 1 {
		t.Fatalf("应只调用一次批量查询，实际 %d 次", d.programs.listCalls)
	}
	want := []int64{56, 34}
	if len(d.programs.lastProgramIds) != len(want) {
		t.Fatalf("去重后 ID 数 = %d，期望 %d: %+v", len(d.programs.lastProgramIds), len(want), d.programs.lastProgramIds)
	}
	for i, id := range want {
		if d.programs.lastProgramIds[i] != id {
			t.Errorf("第 %d 个 ID = %d，期望 %d", i, d.programs.lastProgramIds[i], id)
		}
	}
	if len(got) != 2 || got[34] == nil || got[56] == nil || got[34].Title != "节目A" || got[56].Title != "节目B" {
		t.Errorf("返回值映射错误: %+v", got)
	}
}

// TestListOrderViewsBackfill fake 单测：单次调用、顺序回填、未命中填空串、总数透传
func TestListOrderViewsBackfill(t *testing.T) {
	d := newTestLogic(t)
	ctx := context.Background()
	d.repo.list = []*entity.Order{
		{OrderNo: 1001, ProgramId: 56, OrderStatus: enum.OrderStatusNoPay},
		{OrderNo: 1002, ProgramId: 34, OrderStatus: enum.OrderStatusPayed},
		{OrderNo: 1003, ProgramId: 56, OrderStatus: enum.OrderStatusCancelled},
		{OrderNo: 1004, ProgramId: 78, OrderStatus: enum.OrderStatusNoPay},
	}
	d.repo.countTotal = 11
	d.programs.briefs = []*vo.ProgramBrief{
		{ProgramId: 34, Title: "节目A", ImageUrl: "poster-a"},
		{ProgramId: 56, Title: "节目B", ImageUrl: "poster-b"},
	}
	items, total, err := d.logic.ListOrderViews(ctx, 12, statusAll, 1, 20)
	if err != nil {
		t.Fatalf("查询列表视图失败: %v", err)
	}
	if total != 11 {
		t.Errorf("总数 = %d，期望 11", total)
	}
	if d.programs.listCalls != 1 {
		t.Errorf("应只调用一次批量查询，实际 %d 次", d.programs.listCalls)
	}
	wantIds := []int64{56, 34, 78}
	if len(d.programs.lastProgramIds) != len(wantIds) {
		t.Fatalf("去重后 ID = %+v，期望 %+v", d.programs.lastProgramIds, wantIds)
	}
	for i, id := range wantIds {
		if d.programs.lastProgramIds[i] != id {
			t.Errorf("第 %d 个 ID = %d，期望 %d", i, d.programs.lastProgramIds[i], id)
		}
	}
	if d.repo.lastCountStatus != statusAll {
		t.Errorf("计数状态 = %d，期望 %d", d.repo.lastCountStatus, statusAll)
	}
	if len(items) != 4 {
		t.Fatalf("列表条目数 = %d，期望 4", len(items))
	}
	// 按订单原顺序回填
	for i, wantNo := range []int64{1001, 1002, 1003, 1004} {
		if items[i].Order.OrderNo != wantNo {
			t.Errorf("第 %d 条订单号 = %d，期望 %d", i, items[i].Order.OrderNo, wantNo)
		}
	}
	if items[0].Program.Title != "节目B" || items[0].Program.ImageUrl != "poster-b" {
		t.Errorf("第一条节目回填错误: %+v", items[0].Program)
	}
	if items[1].Program.Title != "节目A" {
		t.Errorf("第二条节目回填错误: %+v", items[1].Program)
	}
	if items[2].Program.Title != "节目B" {
		t.Errorf("第三条节目回填错误: %+v", items[2].Program)
	}
	// 未命中填空串且视图非 nil
	miss := items[3].Program
	if miss == nil || miss.Title != "" || miss.ImageUrl != "" {
		t.Errorf("未命中节目应填零值视图，实际 %+v", miss)
	}
}

// TestListOrderViewsProgramError 节目业务/传输错误终止列表查询，不返回部分字段
func TestListOrderViewsProgramError(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"业务错误", common.NewBizError(3001, "批量查询失败")},
		{"传输错误", errors.New("rpc unavailable")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := newTestLogic(t)
			d.repo.list = []*entity.Order{{OrderNo: 1001, ProgramId: 34}}
			d.repo.countTotal = 1
			d.programs.listErr = tc.err
			items, _, err := d.logic.ListOrderViews(context.Background(), 12, statusAll, 1, 20)
			if err == nil {
				t.Fatal("节目查询失败应返回错误")
			}
			if items != nil {
				t.Errorf("失败时不应返回订单内容: %+v", items)
			}
		})
	}
}

// TestGetOrderProgramFields 详情回填标题与海报，海报为空返回空串，节目失败不返回订单
func TestGetOrderProgramFields(t *testing.T) {
	t.Run("正常返回展示字段", func(t *testing.T) {
		d := newTestLogic(t)
		orderNo := createSample(t, d).Order.OrderNo
		d.programs.briefs = []*vo.ProgramBrief{{
			ProgramId: 34, Title: "节目A", ImageUrl: "poster-a", Venue: "大剧院", City: "上海", ShowTime: "2026-12-20 19:30",
		}}
		detail, err := d.logic.GetOrder(context.Background(), orderNo, 12)
		if err != nil {
			t.Fatalf("查询详情失败: %v", err)
		}
		if detail.Program == nil || detail.Program.Title != "节目A" || detail.Program.ImageUrl != "poster-a" ||
			detail.Program.Venue != "大剧院" || detail.Program.City != "上海" || detail.Program.ShowTime != "2026-12-20 19:30" {
			t.Errorf("节目展示字段回填错误: %+v", detail.Program)
		}
		if d.programs.listCalls != 1 {
			t.Errorf("应只调用一次批量查询，实际 %d 次", d.programs.listCalls)
		}
	})

	t.Run("海报为空返回空串", func(t *testing.T) {
		d := newTestLogic(t)
		orderNo := createSample(t, d).Order.OrderNo
		d.programs.briefs = []*vo.ProgramBrief{{ProgramId: 34, Title: "节目A"}}
		detail, err := d.logic.GetOrder(context.Background(), orderNo, 12)
		if err != nil {
			t.Fatalf("查询详情失败: %v", err)
		}
		if detail.Program == nil || detail.Program.ImageUrl != "" {
			t.Errorf("海报为空应返回空串: %+v", detail.Program)
		}
	})

	t.Run("节目查询失败不返回订单", func(t *testing.T) {
		d := newTestLogic(t)
		orderNo := createSample(t, d).Order.OrderNo
		d.programs.listErr = errors.New("program unavailable")
		detail, err := d.logic.GetOrder(context.Background(), orderNo, 12)
		if err == nil {
			t.Fatal("节目查询失败应返回错误")
		}
		if detail != nil {
			t.Errorf("失败时不应返回订单内容: %+v", detail)
		}
	})
}

// TestListOrdersPaging 覆盖状态下限归一化与分页参数原样透传
func TestListOrdersPaging(t *testing.T) {
	d := newTestLogic(t)
	ctx := context.Background()
	if _, err := d.logic.ListOrders(ctx, 12, statusAll-2, 0, 0); err != nil {
		t.Fatalf("分页查询失败: %v", err)
	}
	if d.repo.lastPage != 0 || d.repo.lastPageSize != 0 || d.repo.lastStatus != statusAll {
		t.Errorf("状态下限应归一化为 %d，分页参数应原样透传: page=%d size=%d status=%d",
			statusAll, d.repo.lastPage, d.repo.lastPageSize, d.repo.lastStatus)
	}
	if _, err := d.logic.ListOrders(ctx, 12, int32(enum.OrderStatusNoPay), 5, 999); err != nil {
		t.Fatalf("状态过滤失败: %v", err)
	}
	if d.repo.lastPage != 5 || d.repo.lastPageSize != 999 || d.repo.lastStatus != int32(enum.OrderStatusNoPay) {
		t.Errorf("状态与分页参数应原样透传: page=%d size=%d status=%d",
			d.repo.lastPage, d.repo.lastPageSize, d.repo.lastStatus)
	}
}

// TestPayOrder 覆盖发起支付返回链接并覆盖渠道、金额取订单总价、不流转状态、已支付/已取消拒绝、支付失败不写渠道
func TestPayOrder(t *testing.T) {
	ctx := context.Background()

	d := newTestLogic(t)
	order := createSample(t, d)
	payUrl, err := d.logic.PayOrder(ctx, order.Order.OrderNo, 12, "mock")
	if err != nil {
		t.Fatalf("发起支付失败: %v", err)
	}
	if payUrl == "" || d.pay.calls != 1 {
		t.Errorf("应返回支付链接并调用 pay 一次, payUrl=%q calls=%d", payUrl, d.pay.calls)
	}
	if d.pay.lastAmount != "19.90" || d.pay.lastChannel != "mock" {
		t.Errorf("调 pay 应携带订单总价与渠道, amount=%q channel=%q", d.pay.lastAmount, d.pay.lastChannel)
	}
	if got := d.repo.orders[order.Order.OrderNo].PayChannel; got != "mock" || d.repo.channelCalls != 1 {
		t.Errorf("发起支付成功应覆盖渠道一次, channel=%q calls=%d", got, d.repo.channelCalls)
	}
	if got := d.repo.orders[order.Order.OrderNo].OrderStatus; got != enum.OrderStatusNoPay {
		t.Errorf("发起支付不应流转状态, status=%d", got)
	}
	if d.inventory.confirmCalls != 0 {
		t.Errorf("发起支付不应确认座位, confirm=%d", d.inventory.confirmCalls)
	}

	t.Run("已支付", func(t *testing.T) {
		d := newTestLogic(t)
		orderNo := createSample(t, d).Order.OrderNo
		if err := d.logic.PayNotify(ctx, orderNo); err != nil {
			t.Fatalf("支付回调失败: %v", err)
		}
		if _, err := d.logic.PayOrder(ctx, orderNo, 12, "mock"); !errors.Is(err, errorx.ErrOrderStatusInvalid) {
			t.Errorf("已支付订单发起支付应返回 4003，实际 %v", err)
		}
		if d.pay.calls != 0 || d.repo.channelCalls != 0 {
			t.Errorf("已支付订单不应调用 pay 或写渠道, pay=%d channel=%d", d.pay.calls, d.repo.channelCalls)
		}
	})

	t.Run("已取消", func(t *testing.T) {
		d := newTestLogic(t)
		orderNo := createSample(t, d).Order.OrderNo
		if err := d.logic.CancelOrder(ctx, orderNo); err != nil {
			t.Fatalf("取消失败: %v", err)
		}
		if _, err := d.logic.PayOrder(ctx, orderNo, 12, "mock"); !errors.Is(err, errorx.ErrOrderStatusInvalid) {
			t.Errorf("已取消订单发起支付应返回 4003，实际 %v", err)
		}
		if d.pay.calls != 0 {
			t.Errorf("已取消订单不应调用 pay, calls=%d", d.pay.calls)
		}
	})

	t.Run("支付失败仍写渠道", func(t *testing.T) {
		d := newTestLogic(t)
		orderNo := createSample(t, d).Order.OrderNo
		d.pay.err = errors.New("unreachable")
		if _, err := d.logic.PayOrder(ctx, orderNo, 12, "mock"); err == nil {
			t.Error("支付服务不可达应返回错误")
		}
		if d.repo.channelCalls != 1 || d.repo.orders[orderNo].PayChannel != "mock" {
			t.Errorf("渠道应先于发起支付写入, calls=%d channel=%q", d.repo.channelCalls, d.repo.orders[orderNo].PayChannel)
		}
		if got := d.repo.orders[orderNo].OrderStatus; got != enum.OrderStatusNoPay {
			t.Errorf("支付失败不应流转状态, status=%d", got)
		}
	})
}

// TestCancelOrder 表驱动覆盖取消成功、补释放、重复取消、非法流转与并发未命中重读
func TestCancelOrder(t *testing.T) {
	d := newTestLogic(t)
	ctx := context.Background()
	order := createSample(t, d)
	if err := d.logic.CancelOrder(ctx, order.Order.OrderNo); err != nil {
		t.Fatalf("取消失败: %v", err)
	}
	if d.repo.orders[order.Order.OrderNo].OrderStatus != enum.OrderStatusCancelled || d.inventory.releaseCalls != 1 {
		t.Errorf("取消应推进为已取消并释放座位，status=%d release=%d",
			d.repo.orders[order.Order.OrderNo].OrderStatus, d.inventory.releaseCalls)
	}
	if d.limit.releaseCalls != 1 || len(d.limit.members) != 0 {
		t.Errorf("取消应扣减限购票数一次并清空占用, calls=%d members=%d",
			d.limit.releaseCalls, len(d.limit.members))
	}
	if err := d.logic.CancelOrder(ctx, order.Order.OrderNo); err != nil {
		t.Fatalf("重复取消应成功，实际 %v", err)
	}
	if d.inventory.releaseCalls != 1 {
		t.Errorf("重复取消不应再次释放座位，实际 %d", d.inventory.releaseCalls)
	}
	if d.limit.releaseCalls != 1 {
		t.Errorf("重复取消不应重复扣减限购票数, calls=%d", d.limit.releaseCalls)
	}

	d2 := newTestLogic(t)
	order2 := createSample(t, d2)
	if err := d2.logic.PayNotify(ctx, order2.Order.OrderNo); err != nil {
		t.Fatalf("支付回调失败: %v", err)
	}
	if err := d2.logic.CancelOrder(ctx, order2.Order.OrderNo); !errors.Is(err, errorx.ErrOrderStatusInvalid) {
		t.Errorf("已支付订单取消应返回 4003，实际 %v", err)
	}
}

// TestCancelRefundReleaseLimitOnlyOwnOrder 覆盖取消与退款只释放本订单占用的限购票数，不影响其他订单
func TestCancelRefundReleaseLimitOnlyOwnOrder(t *testing.T) {
	d := newTestLogic(t)
	ctx := context.Background()
	first := createSample(t, d)
	secondCmd := sampleCmd()
	secondCmd.SeatIds = []int64{79} // 换座位避开创建幂等窗口，确保生成另一笔订单
	second, err := d.createOrder(ctx, secondCmd)
	if err != nil {
		t.Fatalf("创建第二笔订单失败: %v", err)
	}
	if len(d.limit.members) != 2 {
		t.Fatalf("两笔订单应各占用一张票, members=%d", len(d.limit.members))
	}
	if err := d.logic.CancelOrder(ctx, first.Order.OrderNo); err != nil {
		t.Fatalf("取消第一笔订单失败: %v", err)
	}
	if _, ok := d.limit.members[strconv.FormatInt(second.Order.OrderNo, 10)+":0"]; !ok {
		t.Fatalf("取消不应释放其他订单的限购票数: %+v", d.limit.members)
	}
	payToPayed(t, d, second.Order.OrderNo)
	if err := d.logic.RefundOrder(ctx, second.Order.OrderNo, 12); err != nil {
		t.Fatalf("退款第二笔订单失败: %v", err)
	}
	if len(d.limit.members) != 0 {
		t.Errorf("两笔订单取消与退款后应全部释放限购票数, members=%d", len(d.limit.members))
	}
}

// TestOrderOwnership 覆盖按上下文用户校验归属：越权取消与越权支付均返回 4001 且不产生副作用，
// 系统取消路径仍按订单号直接取消
func TestOrderOwnership(t *testing.T) {
	ctx := context.Background()

	t.Run("取消他人订单被拒绝", func(t *testing.T) {
		d := newTestLogic(t)
		orderNo := createSample(t, d).Order.OrderNo
		if err := d.logic.CancelOrderByUser(ctx, orderNo, 13); !errors.Is(err, errorx.ErrOrderNotFound) {
			t.Fatalf("取消他人订单应返回 4001，实际 %v", err)
		}
		if got := d.repo.orders[orderNo].OrderStatus; got != enum.OrderStatusNoPay {
			t.Errorf("越权取消不应改变订单状态，实际 %d", got)
		}
		if d.inventory.releaseCalls != 0 || countOutboxType(d, enum.MsgTypeOrderCancelled) != 0 {
			t.Errorf("越权取消不应释放座位或写入取消任务, release=%d cancelled=%d",
				d.inventory.releaseCalls, countOutboxType(d, enum.MsgTypeOrderCancelled))
		}
		if err := d.logic.CancelOrderByUser(ctx, orderNo, 12); err != nil {
			t.Fatalf("本人取消应成功，实际 %v", err)
		}
		if got := d.repo.orders[orderNo].OrderStatus; got != enum.OrderStatusCancelled {
			t.Errorf("本人取消应流转为已取消，实际 %d", got)
		}
	})

	t.Run("对他人订单发起支付被拒绝", func(t *testing.T) {
		d := newTestLogic(t)
		orderNo := createSample(t, d).Order.OrderNo
		if _, err := d.logic.PayOrder(ctx, orderNo, 13, "mock"); !errors.Is(err, errorx.ErrOrderNotFound) {
			t.Fatalf("对他人订单发起支付应返回 4001，实际 %v", err)
		}
		if d.repo.channelCalls != 0 || d.pay.calls != 0 {
			t.Errorf("越权支付不应写渠道或调用 pay, channel=%d pay=%d", d.repo.channelCalls, d.pay.calls)
		}
		if got := d.repo.orders[orderNo].PayChannel; got != "" {
			t.Errorf("越权支付不应改变渠道，实际 %q", got)
		}
		if got := d.repo.orders[orderNo].OrderStatus; got != enum.OrderStatusNoPay {
			t.Errorf("越权支付不应改变订单状态，实际 %d", got)
		}
	})

	t.Run("系统取消路径按订单号直接取消", func(t *testing.T) {
		d := newTestLogic(t)
		orderNo := createSample(t, d).Order.OrderNo
		if err := d.logic.CancelOrder(ctx, orderNo); err != nil {
			t.Fatalf("系统取消路径应成功，实际 %v", err)
		}
		if got := d.repo.orders[orderNo].OrderStatus; got != enum.OrderStatusCancelled {
			t.Errorf("系统取消应流转为已取消，实际 %d", got)
		}
		if d.inventory.releaseCalls != 1 {
			t.Errorf("系统取消应释放座位一次，实际 %d", d.inventory.releaseCalls)
		}
	})
}

// payToPayed 先发起支付持久化渠道，再经回调推进为已支付
func payToPayed(t *testing.T, d *testDeps, orderNo int64) {
	t.Helper()
	ctx := context.Background()
	if _, err := d.logic.PayOrder(ctx, orderNo, 12, "mock"); err != nil {
		t.Fatalf("发起支付失败: %v", err)
	}
	if err := d.logic.PayNotify(ctx, orderNo); err != nil {
		t.Fatalf("支付回调失败: %v", err)
	}
}

// TestCancelOrderClosesPay 覆盖支付取消任务与状态同事务落库、关单失败不影响取消、渠道为空不写任务
func TestCancelOrderClosesPay(t *testing.T) {
	ctx := context.Background()

	t.Run("渠道非空写入支付取消任务", func(t *testing.T) {
		d := newTestLogic(t)
		orderNo := createSample(t, d).Order.OrderNo
		if _, err := d.logic.PayOrder(ctx, orderNo, 12, "mock"); err != nil {
			t.Fatalf("发起支付失败: %v", err)
		}
		if err := d.logic.CancelOrder(ctx, orderNo); err != nil {
			t.Fatalf("取消失败: %v", err)
		}
		if countOutboxType(d, enum.MsgTypeOrderCancelled) != 1 {
			t.Errorf("应写入支付取消任务一条，实际 %d", countOutboxType(d, enum.MsgTypeOrderCancelled))
		}
		if d.pay.cancelCalls != 1 || d.pay.lastCancelChannel != "mock" || d.pay.lastCancelOrderNo != orderNo {
			t.Errorf("应由中继携带渠道关单一次, calls=%d orderNo=%d channel=%q",
				d.pay.cancelCalls, d.pay.lastCancelOrderNo, d.pay.lastCancelChannel)
		}
		if got := d.repo.orders[orderNo].OrderStatus; got != enum.OrderStatusCancelled {
			t.Errorf("应流转为已取消, status=%d", got)
		}
		if d.inventory.releaseCalls != 1 {
			t.Errorf("应释放座位一次, release=%d", d.inventory.releaseCalls)
		}
		if err := d.logic.CancelOrder(ctx, orderNo); err != nil {
			t.Fatalf("重复取消应成功，实际 %v", err)
		}
		if d.pay.cancelCalls != 1 || d.inventory.releaseCalls != 1 {
			t.Errorf("重复取消不应再关单或释放座位, cancel=%d release=%d", d.pay.cancelCalls, d.inventory.releaseCalls)
		}
	})

	t.Run("关单失败不影响取消", func(t *testing.T) {
		d := newTestLogic(t)
		orderNo := createSample(t, d).Order.OrderNo
		if _, err := d.logic.PayOrder(ctx, orderNo, 12, "mock"); err != nil {
			t.Fatalf("发起支付失败: %v", err)
		}
		d.pay.cancelErr = errors.New("pay 不可用")
		if err := d.logic.CancelOrder(ctx, orderNo); err != nil {
			t.Fatalf("关单失败不应影响取消结果，实际 %v", err)
		}
		if got := d.repo.orders[orderNo].OrderStatus; got != enum.OrderStatusCancelled {
			t.Errorf("应正常流转为已取消, status=%d", got)
		}
		message := d.outbox.messages[eventMessageId(orderNo, enum.EventOrderCancelled)]
		if message == nil || message.Status != enum.MsgStatusFailed || message.RetryCount != 1 {
			t.Errorf("支付取消任务应进入失败待重试，实际 %+v", message)
		}
		if d.inventory.releaseCalls != 1 {
			t.Errorf("应释放座位一次, release=%d", d.inventory.releaseCalls)
		}
	})

	t.Run("渠道为空不写支付取消任务", func(t *testing.T) {
		d := newTestLogic(t)
		orderNo := createSample(t, d).Order.OrderNo
		if err := d.logic.CancelOrder(ctx, orderNo); err != nil {
			t.Fatalf("取消失败: %v", err)
		}
		if d.pay.cancelCalls != 0 {
			t.Errorf("渠道为空不应调用关单, calls=%d", d.pay.cancelCalls)
		}
		if countOutboxType(d, enum.MsgTypeOrderCancelled) != 1 {
			t.Errorf("渠道为空仍应写入一条取消事件消息")
		}
		if got := d.repo.orders[orderNo].OrderStatus; got != enum.OrderStatusCancelled {
			t.Errorf("应正常取消, status=%d", got)
		}
	})
}

// TestRefundOrder 覆盖主动退款成功、归属校验、非已支付拒绝、已退款幂等与退款失败不流转
func TestRefundOrder(t *testing.T) {
	ctx := context.Background()

	t.Run("已支付退款成功", func(t *testing.T) {
		d := newTestLogic(t)
		orderNo := createSample(t, d).Order.OrderNo
		payToPayed(t, d, orderNo)
		if err := d.logic.RefundOrder(ctx, orderNo, 12); err != nil {
			t.Fatalf("退款失败: %v", err)
		}
		if countOutboxType(d, enum.MsgTypeOrderRefunded) != 1 {
			t.Errorf("应写入支付退款任务一条，实际 %d", countOutboxType(d, enum.MsgTypeOrderRefunded))
		}
		if d.pay.refundCalls != 1 || d.pay.lastRefundOrderNo != orderNo ||
			d.pay.lastRefundAmount != "19.90" || d.pay.lastRefundChannel != "mock" {
			t.Errorf("应由中继调用退款一次并携带金额与渠道, calls=%d orderNo=%d amount=%q channel=%q",
				d.pay.refundCalls, d.pay.lastRefundOrderNo, d.pay.lastRefundAmount, d.pay.lastRefundChannel)
		}
		if got := d.repo.orders[orderNo].OrderStatus; got != enum.OrderStatusRefunded {
			t.Errorf("应流转为已退款, status=%d", got)
		}
		if d.inventory.reclaimCalls != 1 {
			t.Errorf("退款成功应回补座位一次, reclaim=%d", d.inventory.reclaimCalls)
		}
		if d.limit.releaseCalls != 1 || len(d.limit.members) != 0 {
			t.Errorf("退款应扣减限购票数一次并清空占用, calls=%d members=%d",
				d.limit.releaseCalls, len(d.limit.members))
		}
	})

	t.Run("他人订单", func(t *testing.T) {
		d := newTestLogic(t)
		orderNo := createSample(t, d).Order.OrderNo
		payToPayed(t, d, orderNo)
		if err := d.logic.RefundOrder(ctx, orderNo, 13); !errors.Is(err, errorx.ErrOrderNotFound) {
			t.Errorf("他人订单应返回 4001，实际 %v", err)
		}
		if d.pay.refundCalls != 0 {
			t.Errorf("他人订单不应调用退款, calls=%d", d.pay.refundCalls)
		}
		if got := d.repo.orders[orderNo].OrderStatus; got != enum.OrderStatusPayed {
			t.Errorf("他人订单应保持已支付, status=%d", got)
		}
	})

	t.Run("不存在订单", func(t *testing.T) {
		d := newTestLogic(t)
		if err := d.logic.RefundOrder(ctx, 9999, 12); !errors.Is(err, errorx.ErrOrderNotFound) {
			t.Errorf("不存在订单应返回 4001，实际 %v", err)
		}
		if d.pay.refundCalls != 0 {
			t.Errorf("不存在订单不应调用退款, calls=%d", d.pay.refundCalls)
		}
	})

	t.Run("待支付拒绝", func(t *testing.T) {
		d := newTestLogic(t)
		orderNo := createSample(t, d).Order.OrderNo
		if err := d.logic.RefundOrder(ctx, orderNo, 12); !errors.Is(err, errorx.ErrOrderStatusInvalid) {
			t.Errorf("待支付订单退款应返回 4003，实际 %v", err)
		}
		if d.pay.refundCalls != 0 {
			t.Errorf("待支付订单不应调用退款, calls=%d", d.pay.refundCalls)
		}
	})

	t.Run("已取消拒绝", func(t *testing.T) {
		d := newTestLogic(t)
		orderNo := createSample(t, d).Order.OrderNo
		if err := d.logic.CancelOrder(ctx, orderNo); err != nil {
			t.Fatalf("取消失败: %v", err)
		}
		if err := d.logic.RefundOrder(ctx, orderNo, 12); !errors.Is(err, errorx.ErrOrderStatusInvalid) {
			t.Errorf("已取消订单退款应返回 4003，实际 %v", err)
		}
		if d.pay.refundCalls != 0 {
			t.Errorf("已取消订单不应调用退款, calls=%d", d.pay.refundCalls)
		}
	})

	t.Run("已退款幂等", func(t *testing.T) {
		d := newTestLogic(t)
		orderNo := createSample(t, d).Order.OrderNo
		payToPayed(t, d, orderNo)
		if err := d.logic.RefundOrder(ctx, orderNo, 12); err != nil {
			t.Fatalf("首次退款失败: %v", err)
		}
		if err := d.logic.RefundOrder(ctx, orderNo, 12); err != nil {
			t.Fatalf("重复退款应幂等成功，实际 %v", err)
		}
		if d.pay.refundCalls != 1 {
			t.Errorf("重复退款不应再调用 pay, calls=%d", d.pay.refundCalls)
		}
		if countOutboxType(d, enum.MsgTypeOrderRefunded) != 1 {
			t.Errorf("重复退款应复用已有支付退款任务，实际 %d 条", countOutboxType(d, enum.MsgTypeOrderRefunded))
		}
		if got := d.repo.orders[orderNo].OrderStatus; got != enum.OrderStatusRefunded {
			t.Errorf("应保持已退款, status=%d", got)
		}
		if d.inventory.reclaimCalls != 1 {
			t.Errorf("重复退款不应再回补座位, reclaim=%d", d.inventory.reclaimCalls)
		}
	})

	t.Run("退款失败仍流转并保留任务重试", func(t *testing.T) {
		d := newTestLogic(t)
		orderNo := createSample(t, d).Order.OrderNo
		payToPayed(t, d, orderNo)
		d.pay.refundErr = errors.New("pay 不可用")
		if err := d.logic.RefundOrder(ctx, orderNo, 12); err != nil {
			t.Fatalf("支付退款失败不应影响退款结果，实际 %v", err)
		}
		if got := d.repo.orders[orderNo].OrderStatus; got != enum.OrderStatusRefunded {
			t.Errorf("应流转为已退款, status=%d", got)
		}
		message := d.outbox.messages[eventMessageId(orderNo, enum.EventOrderRefunded)]
		if message == nil || message.Status != enum.MsgStatusFailed || message.RetryCount != 1 {
			t.Errorf("支付退款任务应进入失败待重试，实际 %+v", message)
		}
	})

	t.Run("渠道缺失仍发起退款", func(t *testing.T) {
		d := newTestLogic(t)
		orderNo := createSample(t, d).Order.OrderNo
		payToPayed(t, d, orderNo)
		d.repo.orders[orderNo].PayChannel = ""
		if err := d.logic.RefundOrder(ctx, orderNo, 12); err != nil {
			t.Fatalf("渠道非空由写入端保证，退款不应失败, 实际 %v", err)
		}
		if countOutboxType(d, enum.MsgTypeOrderRefunded) != 1 {
			t.Errorf("应写入支付退款任务")
		}
		if got := d.repo.orders[orderNo].OrderStatus; got != enum.OrderStatusRefunded {
			t.Errorf("应流转为已退款, status=%d", got)
		}
	})

	t.Run("ReclaimSeats 失败订单仍已退款且调用方收到成功", func(t *testing.T) {
		d := newTestLogic(t)
		orderNo := createSample(t, d).Order.OrderNo
		payToPayed(t, d, orderNo)
		d.inventory.reclaimErr = errors.New("redis 不可用")
		if err := d.logic.RefundOrder(ctx, orderNo, 12); err != nil {
			t.Fatalf("回补失败不应返回错误, 实际 %v", err)
		}
		if got := d.repo.orders[orderNo].OrderStatus; got != enum.OrderStatusRefunded {
			t.Errorf("回补失败订单仍应为已退款, status=%d", got)
		}
		if d.inventory.reclaimCalls != 1 {
			t.Errorf("应尝试回补一次, reclaim=%d", d.inventory.reclaimCalls)
		}
	})

	t.Run("并发对手已退款补齐回补任务", func(t *testing.T) {
		d := newTestLogic(t)
		orderNo := createSample(t, d).Order.OrderNo
		payToPayed(t, d, orderNo)
		d.repo.casMissOnce = true
		d.repo.casWinner = enum.OrderStatusRefunded
		if err := d.logic.RefundOrder(ctx, orderNo, 12); err != nil {
			t.Fatalf("并发对手已退款应幂等返回, 实际 %v", err)
		}
		if countOutboxType(d, enum.MsgTypeOrderRefunded) != 1 {
			t.Errorf("终态请求应补齐回补任务，实际 %d 条", countOutboxType(d, enum.MsgTypeOrderRefunded))
		}
		if countOutboxType(d, enum.MsgTypeOrderRefunded) != 1 {
			t.Errorf("终态请求应补齐支付退款任务，实际 %d 条", countOutboxType(d, enum.MsgTypeOrderRefunded))
		}
		if d.pay.refundCalls != 1 {
			t.Errorf("补齐的支付退款任务应被投递一次，实际 %d", d.pay.refundCalls)
		}
		if d.inventory.reclaimCalls != 1 {
			t.Errorf("补齐的回补任务应被投递一次，实际 %d", d.inventory.reclaimCalls)
		}
		if got := d.repo.orders[orderNo].OrderStatus; got != enum.OrderStatusRefunded {
			t.Errorf("终态应为已退款, status=%d", got)
		}
	})
}

// TestRefundCancelled 覆盖迟到回调写入退款任务并流转、退款失败仍流转、渠道为空跳过支付退款
func TestRefundCancelled(t *testing.T) {
	ctx := context.Background()

	t.Run("渠道非空写入退款任务再流转", func(t *testing.T) {
		d := newTestLogic(t)
		orderNo := createSample(t, d).Order.OrderNo
		if _, err := d.logic.PayOrder(ctx, orderNo, 12, "mock"); err != nil {
			t.Fatalf("发起支付失败: %v", err)
		}
		if err := d.logic.CancelOrder(ctx, orderNo); err != nil {
			t.Fatalf("取消失败: %v", err)
		}
		if err := d.logic.PayNotify(ctx, orderNo); err != nil {
			t.Fatalf("迟到回调应退款成功，实际 %v", err)
		}
		if countOutboxType(d, enum.MsgTypeOrderRefunded) != 1 {
			t.Errorf("应写入支付退款任务一条，实际 %d", countOutboxType(d, enum.MsgTypeOrderRefunded))
		}
		if d.pay.refundCalls != 1 || d.pay.lastRefundAmount != "19.90" || d.pay.lastRefundChannel != "mock" {
			t.Errorf("应由中继调用退款一次并携带金额与渠道, calls=%d amount=%q channel=%q",
				d.pay.refundCalls, d.pay.lastRefundAmount, d.pay.lastRefundChannel)
		}
		if got := d.repo.orders[orderNo].OrderStatus; got != enum.OrderStatusRefunded {
			t.Errorf("退款任务落库后应流转为已退款, status=%d", got)
		}
	})

	t.Run("退款失败仍流转并保留任务重试", func(t *testing.T) {
		d := newTestLogic(t)
		orderNo := createSample(t, d).Order.OrderNo
		if _, err := d.logic.PayOrder(ctx, orderNo, 12, "mock"); err != nil {
			t.Fatalf("发起支付失败: %v", err)
		}
		if err := d.logic.CancelOrder(ctx, orderNo); err != nil {
			t.Fatalf("取消失败: %v", err)
		}
		d.pay.refundErr = errors.New("pay 不可用")
		if err := d.logic.PayNotify(ctx, orderNo); err != nil {
			t.Fatalf("支付退款失败不应影响已退款结果，实际 %v", err)
		}
		if got := d.repo.orders[orderNo].OrderStatus; got != enum.OrderStatusRefunded {
			t.Errorf("应流转为已退款, status=%d", got)
		}
		message := d.outbox.messages[eventMessageId(orderNo, enum.EventOrderRefunded)]
		if message == nil || message.Status != enum.MsgStatusFailed || message.RetryCount != 1 {
			t.Errorf("支付退款任务应进入失败待重试，实际 %+v", message)
		}
	})

	t.Run("渠道缺失仍发起退款", func(t *testing.T) {
		d := newTestLogic(t)
		orderNo := createSample(t, d).Order.OrderNo
		if err := d.logic.CancelOrder(ctx, orderNo); err != nil {
			t.Fatalf("取消失败: %v", err)
		}
		if err := d.logic.PayNotify(ctx, orderNo); err != nil {
			t.Fatalf("渠道非空由写入端保证，迟到回调退款不应失败, 实际 %v", err)
		}
		if countOutboxType(d, enum.MsgTypeOrderRefunded) != 1 {
			t.Errorf("应写入支付退款任务")
		}
		if got := d.repo.orders[orderNo].OrderStatus; got != enum.OrderStatusRefunded {
			t.Errorf("应流转为已退款, status=%d", got)
		}
	})
}

// TestPayNotify 覆盖待支付推进、重复回调幂等、迟到回调自动退款
func TestPayNotify(t *testing.T) {
	ctx := context.Background()

	d := newTestLogic(t)
	order := createSample(t, d)
	if err := d.logic.PayNotify(ctx, order.Order.OrderNo); err != nil {
		t.Fatalf("回调推进失败: %v", err)
	}
	if d.repo.orders[order.Order.OrderNo].OrderStatus != enum.OrderStatusPayed || d.inventory.confirmCalls != 1 {
		t.Errorf("回调应推进为已支付并确认座位，status=%d confirm=%d",
			d.repo.orders[order.Order.OrderNo].OrderStatus, d.inventory.confirmCalls)
	}
	if err := d.logic.PayNotify(ctx, order.Order.OrderNo); err != nil {
		t.Fatalf("重复回调应成功，实际 %v", err)
	}
	if d.inventory.confirmCalls != 1 {
		t.Errorf("重复回调不应再次确认座位，实际 %d", d.inventory.confirmCalls)
	}

	d2 := newTestLogic(t)
	order2 := createSample(t, d2)
	if _, err := d2.logic.PayOrder(ctx, order2.Order.OrderNo, 12, "mock"); err != nil {
		t.Fatalf("发起支付失败: %v", err)
	}
	if err := d2.logic.CancelOrder(ctx, order2.Order.OrderNo); err != nil {
		t.Fatalf("取消失败: %v", err)
	}
	if err := d2.logic.PayNotify(ctx, order2.Order.OrderNo); err != nil {
		t.Fatalf("迟到回调应进入退款，实际 %v", err)
	}
	if d2.repo.orders[order2.Order.OrderNo].OrderStatus != enum.OrderStatusRefunded {
		t.Errorf("迟到回调应流转为已退款，实际 %d", d2.repo.orders[order2.Order.OrderNo].OrderStatus)
	}
}

// TestPayNotifyConcurrentLoser 条件更新未命中说明并发请求已抢先推进，重读终态后补齐确认任务并幂等返回
func TestPayNotifyConcurrentLoser(t *testing.T) {
	d := newTestLogic(t)
	ctx := context.Background()
	order := createSample(t, d)
	d.repo.casMissOnce = true
	d.repo.casWinner = enum.OrderStatusPayed
	if err := d.logic.PayNotify(ctx, order.Order.OrderNo); err != nil {
		t.Fatalf("并发未命中应幂等返回，实际 %v", err)
	}
	if countOutboxType(d, enum.MsgTypeOrderPaid) != 1 {
		t.Errorf("终态请求应补齐确认任务，实际 %d 条", countOutboxType(d, enum.MsgTypeOrderPaid))
	}
	if d.inventory.confirmCalls != 1 {
		t.Errorf("补齐的确认任务应被投递一次，实际 %d", d.inventory.confirmCalls)
	}
	if got := d.repo.orders[order.Order.OrderNo].OrderStatus; got != enum.OrderStatusPayed {
		t.Errorf("应保持并发胜出者的终态，实际 %d", got)
	}
}

// TestCancelOrderConcurrentPayWinner 取消条件更新未命中且终态为已支付时返回 4003 且不释放座位
func TestCancelOrderConcurrentPayWinner(t *testing.T) {
	d := newTestLogic(t)
	ctx := context.Background()
	order := createSample(t, d)
	d.repo.casMissOnce = true
	d.repo.casWinner = enum.OrderStatusPayed
	if err := d.logic.CancelOrder(ctx, order.Order.OrderNo); !errors.Is(err, errorx.ErrOrderStatusInvalid) {
		t.Fatalf("被支付抢时应返回 4003，实际 %v", err)
	}
	if d.inventory.releaseCalls != 0 {
		t.Errorf("未命中不应释放座位，实际 %d", d.inventory.releaseCalls)
	}
	if got := d.repo.orders[order.Order.OrderNo].OrderStatus; got != enum.OrderStatusPayed {
		t.Errorf("应保持并发胜出者的终态，实际 %d", got)
	}
}

// TestPayNotifyCancelRace 支付回调与取消交叉：无论谁先落库，终态与外部调用次数都确定
func TestPayNotifyCancelRace(t *testing.T) {
	ctx := context.Background()

	t.Run("取消先落库", func(t *testing.T) {
		d := newTestLogic(t)
		orderNo := createSample(t, d).Order.OrderNo
		if _, err := d.logic.PayOrder(ctx, orderNo, 12, "mock"); err != nil {
			t.Fatalf("发起支付失败: %v", err)
		}
		if err := d.logic.CancelOrder(ctx, orderNo); err != nil {
			t.Fatalf("取消失败: %v", err)
		}
		if err := d.logic.PayNotify(ctx, orderNo); err != nil {
			t.Fatalf("迟到回调失败: %v", err)
		}
		if got := d.repo.orders[orderNo].OrderStatus; got != enum.OrderStatusRefunded {
			t.Errorf("终态应为已退款，实际 %d", got)
		}
		if d.inventory.releaseCalls != 1 || d.inventory.confirmCalls != 0 {
			t.Errorf("应只释放一次且不确认座位，release=%d confirm=%d", d.inventory.releaseCalls, d.inventory.confirmCalls)
		}
	})

	t.Run("支付先落库", func(t *testing.T) {
		d := newTestLogic(t)
		orderNo := createSample(t, d).Order.OrderNo
		if err := d.logic.PayNotify(ctx, orderNo); err != nil {
			t.Fatalf("回调失败: %v", err)
		}
		if err := d.logic.CancelOrder(ctx, orderNo); !errors.Is(err, errorx.ErrOrderStatusInvalid) {
			t.Errorf("取消应被拒绝并返回 4003，实际 %v", err)
		}
		if got := d.repo.orders[orderNo].OrderStatus; got != enum.OrderStatusPayed {
			t.Errorf("终态应为已支付，实际 %d", got)
		}
		if d.inventory.confirmCalls != 1 || d.inventory.releaseCalls != 0 {
			t.Errorf("应只确认一次且不释放座位，confirm=%d release=%d", d.inventory.confirmCalls, d.inventory.releaseCalls)
		}
	})

	t.Run("回调未命中且取消胜出", func(t *testing.T) {
		d := newTestLogic(t)
		orderNo := createSample(t, d).Order.OrderNo
		if _, err := d.logic.PayOrder(ctx, orderNo, 12, "mock"); err != nil {
			t.Fatalf("发起支付失败: %v", err)
		}
		d.repo.casMissOnce = true
		d.repo.casWinner = enum.OrderStatusCancelled
		if err := d.logic.PayNotify(ctx, orderNo); err != nil {
			t.Fatalf("取消后迟到回调应自动退款，实际 %v", err)
		}
		if got := d.repo.orders[orderNo].OrderStatus; got != enum.OrderStatusRefunded {
			t.Errorf("终态应为已退款，实际 %d", got)
		}
		if d.inventory.confirmCalls != 0 {
			t.Errorf("不应确认座位，实际 %d", d.inventory.confirmCalls)
		}
	})

	t.Run("重复回调只确认一次", func(t *testing.T) {
		d := newTestLogic(t)
		orderNo := createSample(t, d).Order.OrderNo
		for i := 0; i < 3; i++ {
			if err := d.logic.PayNotify(ctx, orderNo); err != nil {
				t.Fatalf("第 %d 次回调失败: %v", i+1, err)
			}
		}
		if d.inventory.confirmCalls != 1 {
			t.Errorf("重复回调只应确认一次，实际 %d", d.inventory.confirmCalls)
		}
	})
}
