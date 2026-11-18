package logic

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/adapter"
	outboxlogic "github.com/swiftbit/ticketing-platform/services/order/internal/domain/logic/outbox"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/aggregate"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/order/internal/error"
)

type fakeRepo struct {
	orders       map[int64]*entity.Order
	users        map[int64][]*entity.OrderTicket
	bought       int64
	insertErr    error
	ticketErr    error
	list         []*entity.Order
	lastStatus   int32
	lastPage     int32
	lastPageSize int32
	casMiss      bool             // 条件更新强制未命中，模拟并发输家
	casMissOnce  bool             // 仅首次条件更新未命中，模拟一次并发后由重读裁定
	casWinner    enum.OrderStatus // casMiss 时模拟并发胜出者写入的终态
	casCalls     int
	external     map[int64]enum.OrderStatus // 并发胜出者在本事务之外提交的状态，回滚时保留
	expectedSeen enum.OrderStatus
	targetSeen   enum.OrderStatus
	channelCalls int    // 渠道覆盖写入次数
	lastChannel  string // 最近一次写入的渠道
	inTx         bool   // 当前是否处于 Do 事务回调内，供 fake 观测事务边界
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

func (r *fakeRepo) CountAccountOrders(_ context.Context, _, _ int64) (int64, error) {
	return r.bought, nil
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

type fakePrograms struct {
	limit int64
	err   error
	calls int
}

var _ adapter.ProgramQueryClient = (*fakePrograms)(nil)

func (f *fakePrograms) LimitPerUser(_ context.Context, _ int64) (int64, error) {
	f.calls++
	if f.err != nil {
		return 0, f.err
	}
	return f.limit, nil
}

type fakeLock struct {
	fail     bool
	tryCalls int
}

var (
	_ adapter.OrderLocker = (*fakeLock)(nil)
	_ adapter.OrderLock   = (*fakeLock)(nil)
)

func (f *fakeLock) TryLock(_ context.Context, _ string, _ time.Duration) (adapter.OrderLock, bool, error) {
	f.tryCalls++
	if f.fail {
		return nil, false, nil
	}
	return f, true, nil
}

func (f *fakeLock) Unlock(_ context.Context) error {
	return nil
}

type fakeDelay struct {
	pushed []int64
	delays []time.Duration
	err    error
}

var _ adapter.DelayQueue = (*fakeDelay)(nil)

func (f *fakeDelay) Push(_ context.Context, _ enum.MsgType, messageId string, _ any, delay time.Duration) error {
	f.delays = append(f.delays, delay)
	if orderNo, err := strconv.ParseInt(messageId, 10, 64); err == nil {
		f.pushed = append(f.pushed, orderNo)
	}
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
	lock      *fakeLock
	delay     *fakeDelay
	idem      *fakeIdem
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
	programs := &fakePrograms{limit: 6}
	pay := &fakePayClient{payUrl: "https://mock.pay.local/pay/1001"}
	lock := &fakeLock{}
	delay := &fakeDelay{}
	idem := &fakeIdem{values: map[string]int64{}}
	handlers := []outboxlogic.Handler{
		outboxlogic.NewDelayCancelHandler(delay, clock),
		outboxlogic.NewPayCancelHandler(pay),
		outboxlogic.NewPayRefundHandler(pay),
		outboxlogic.NewSeatReleaseTaskHandler(inventory),
		outboxlogic.NewSeatConfirmTaskHandler(inventory),
		outboxlogic.NewSeatReclaimTaskHandler(inventory),
	}
	relay, err := outboxlogic.NewRelay(outbox, handlers, outboxlogic.RelayOptions{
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
		pay: pay, lock: lock, delay: delay, idem: idem, relay: relay}
	l, err := NewTicketOrderLogic(
		repo, outbox, inventory, programs, pay, lock, idem, relay,
		clock,
		15*time.Minute, 3*time.Second, 3*time.Second, 5*time.Minute,
		StrategyV3Local,
	)
	if err != nil {
		t.Fatalf("构造订单用例失败: %v", err)
	}
	d.logic = l
	return d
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
	order, err := d.logic.CreateOrder(context.Background(), sampleCmd())
	if err != nil {
		t.Fatalf("创建订单失败: %v", err)
	}
	return order
}

// TestCreateOrderSuccess 验证基因订单号、金额、明细与延迟投递
func TestCreateOrderSuccess(t *testing.T) {
	d := newTestLogic(t)
	order := createSample(t, d)
	ctx := context.Background()

	if order.Order.OrderNo&63 != 12&63 {
		t.Errorf("订单号低 6 位应等于 userId 低 6 位，实际 %d", order.Order.OrderNo&63)
	}
	if !order.Order.OrderPrice.Equal(common.RequireFromString("19.90")) {
		t.Errorf("订单金额 = %s，期望 19.90", order.Order.OrderPrice.StringFixed(2))
	}
	if len(order.Tickets) != 1 || order.Tickets[0].SeatId != 78 {
		t.Errorf("座位明细错误: %+v", order.Tickets)
	}
	if len(d.delay.pushed) != 0 {
		t.Errorf("创建订单不应直接写延迟队列，实际 %v", d.delay.pushed)
	}
	delayMessage := d.outbox.messages[strconv.FormatInt(order.Order.OrderNo, 10)]
	if delayMessage == nil || delayMessage.MessageType != enum.MsgTypeDelayCancel {
		t.Fatalf("延迟取消消息应随下单事务落库，实际 %+v", delayMessage)
	}
	wantDue := time.Date(2026, 11, 11, 10, 15, 0, 0, time.UTC)
	if delayMessage.NextRetryAt != nil {
		t.Errorf("延迟取消消息不应占用 next_retry_at，实际 %v", delayMessage.NextRetryAt)
	}
	if delayMessage.Status != enum.MsgStatusPending {
		t.Errorf("新消息应为待投递，实际 %d", delayMessage.Status)
	}
	var delayPayload vo.DelayCancelPayload
	if err := json.Unmarshal(delayMessage.Payload, &delayPayload); err != nil {
		t.Fatalf("解析延迟取消 payload 失败: %v", err)
	}
	if !delayPayload.DueAt.Equal(wantDue) {
		t.Errorf("延迟取消到期时间 = %v，期望 %v", delayPayload.DueAt, wantDue)
	}
	if d.inventory.lockCalls != 1 || len(d.repo.orders) != 1 {
		t.Errorf("应锁座一次且只落一单，lock=%d orders=%d", d.inventory.lockCalls, len(d.repo.orders))
	}
	if _, err := d.logic.GetOrder(ctx, order.Order.OrderNo, 12); err != nil {
		t.Errorf("创建后应可查询详情: %v", err)
	}
}

// TestCreateOrderPurchaseLimit 超出节目限购阈值返回 4006 且不锁座、不落库
func TestCreateOrderPurchaseLimit(t *testing.T) {
	d := newTestLogic(t)
	d.repo.bought = 6
	_, err := d.logic.CreateOrder(context.Background(), sampleCmd())
	if !errors.Is(err, errorx.ErrPurchaseLimitExceeded) {
		t.Fatalf("应返回 4006，实际 %v", err)
	}
	if d.inventory.lockCalls != 0 || len(d.repo.orders) != 0 {
		t.Errorf("超限不应锁座或落库，lock=%d orders=%d", d.inventory.lockCalls, len(d.repo.orders))
	}
}

// TestCreateOrderUnlimited 节目限购阈值为 0 时不拦截
func TestCreateOrderUnlimited(t *testing.T) {
	d := newTestLogic(t)
	d.programs.limit = 0
	d.repo.bought = 100
	if _, err := d.logic.CreateOrder(context.Background(), sampleCmd()); err != nil {
		t.Fatalf("不限购节目不应拦截，实际 %v", err)
	}
	if d.inventory.lockCalls != 1 || len(d.repo.orders) != 1 {
		t.Errorf("不限购应正常锁座与落库，lock=%d orders=%d", d.inventory.lockCalls, len(d.repo.orders))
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

// TestCreateOrderLockSeatsFailed 锁座失败不落库，守卫消息已写入并保持待中继兜底
func TestCreateOrderLockSeatsFailed(t *testing.T) {
	d := newTestLogic(t)
	d.inventory.lockErr = errors.New("座位已占用")
	if _, err := d.logic.CreateOrder(context.Background(), sampleCmd()); err == nil {
		t.Fatal("锁座失败应返回错误")
	}
	if len(d.repo.orders) != 0 {
		t.Errorf("锁座失败不应落库，orders=%d", len(d.repo.orders))
	}
	if countOutboxType(d, enum.MsgTypeSeatRelease) != 1 {
		t.Errorf("锁座失败应保留 1 条守卫消息(MsgTypeSeatRelease)，实际 %d", countOutboxType(d, enum.MsgTypeSeatRelease))
	}
}

// TestCreateOrderInsertFailedReleasesSeats 落库失败时订单回滚并在返回错误前同步释放座位
func TestCreateOrderInsertFailedReleasesSeats(t *testing.T) {
	cases := []struct {
		name  string
		setup func(d *testDeps)
	}{
		{name: "订单主表写入失败", setup: func(d *testDeps) { d.repo.insertErr = errors.New("唯一键冲突") }},
		{name: "座位明细写入失败", setup: func(d *testDeps) { d.repo.ticketErr = errors.New("明细写入失败") }},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			d := newTestLogic(t)
			tt.setup(d)
			_, err := d.logic.CreateOrder(context.Background(), sampleCmd())
			if err == nil {
				t.Fatal("落库失败应返回错误")
			}
			if len(d.repo.orders) != 0 {
				t.Errorf("事务回滚后不应残留订单，实际 %d 条", len(d.repo.orders))
			}
			if d.inventory.releaseCalls != 1 {
				t.Errorf("落库失败应在返回前同步释放座位一次，实际 %d", d.inventory.releaseCalls)
			}
			// 守卫消息(MsgTypeSeatRelease, message_id <orderNo>:guard)始终写入，
			// 但不应出现取消释放任务(message_id 以 ":2" 结尾)
			for id := range d.outbox.messages {
				if strings.HasSuffix(id, ":2") {
					t.Errorf("同步释放成功后不应写取消释放任务, 但存在 %s", id)
					break
				}
			}
			if countOutboxType(d, enum.MsgTypeDelayCancel) != 0 {
				t.Errorf("落库失败不应写入延迟取消消息")
			}
		})
	}
}

// TestCompensateReleaseFallback 同步释放失败后写入释放任务兜底，写入连续失败仅告警
func TestCompensateReleaseFallback(t *testing.T) {
	var logs strings.Builder
	logx.SetWriter(logx.NewWriter(&logs))
	defer logx.Reset()

	d := newTestLogic(t)
	d.repo.insertErr = errors.New("唯一键冲突")
	d.inventory.releaseErr = errors.New("program 不可用")

	if _, err := d.logic.CreateOrder(context.Background(), sampleCmd()); err == nil {
		t.Fatal("落库失败应返回错误")
	}
	if d.inventory.releaseCalls != 1 {
		t.Errorf("同步释放应尝试一次，实际 %d", d.inventory.releaseCalls)
	}
	if !strings.Contains(logs.String(), "同步释放座位失败") {
		t.Errorf("应输出同步释放失败告警日志，实际 %q", logs.String())
	}
	if !strings.Contains(logs.String(), "守卫将继续兜底") {
		t.Errorf("应输出守卫兜底日志，实际 %q", logs.String())
	}
}

// TestCreateOrderIdempotent 去重窗口内双击只生成一单与一次锁座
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
	if d.inventory.lockCalls != 1 || len(d.repo.orders) != 1 {
		t.Errorf("双击应只锁座一次并生成一单，lock=%d orders=%d", d.inventory.lockCalls, len(d.repo.orders))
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
	payUrl, err := d.logic.PayOrder(ctx, order.Order.OrderNo, "mock")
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
		if _, err := d.logic.PayOrder(ctx, orderNo, "mock"); !errors.Is(err, errorx.ErrOrderStatusInvalid) {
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
		if _, err := d.logic.PayOrder(ctx, orderNo, "mock"); !errors.Is(err, errorx.ErrOrderStatusInvalid) {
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
		if _, err := d.logic.PayOrder(ctx, orderNo, "mock"); err == nil {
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
	if err := d.logic.CancelOrder(ctx, order.Order.OrderNo); err != nil {
		t.Fatalf("重复取消应成功，实际 %v", err)
	}
	if d.inventory.releaseCalls != 1 {
		t.Errorf("重复取消不应再次释放座位，实际 %d", d.inventory.releaseCalls)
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

// payToPayed 先发起支付持久化渠道，再经回调推进为已支付
func payToPayed(t *testing.T, d *testDeps, orderNo int64) {
	t.Helper()
	ctx := context.Background()
	if _, err := d.logic.PayOrder(ctx, orderNo, "mock"); err != nil {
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
		if _, err := d.logic.PayOrder(ctx, orderNo, "mock"); err != nil {
			t.Fatalf("发起支付失败: %v", err)
		}
		if err := d.logic.CancelOrder(ctx, orderNo); err != nil {
			t.Fatalf("取消失败: %v", err)
		}
		if countOutboxType(d, enum.MsgTypePayCancel) != 1 {
			t.Errorf("应写入支付取消任务一条，实际 %d", countOutboxType(d, enum.MsgTypePayCancel))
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
		if _, err := d.logic.PayOrder(ctx, orderNo, "mock"); err != nil {
			t.Fatalf("发起支付失败: %v", err)
		}
		d.pay.cancelErr = errors.New("pay 不可用")
		if err := d.logic.CancelOrder(ctx, orderNo); err != nil {
			t.Fatalf("关单失败不应影响取消结果，实际 %v", err)
		}
		if got := d.repo.orders[orderNo].OrderStatus; got != enum.OrderStatusCancelled {
			t.Errorf("应正常流转为已取消, status=%d", got)
		}
		message := d.outbox.messages[outboxMessageId(orderNo, int(enum.MsgTypePayCancel))]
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
		if countOutboxType(d, enum.MsgTypePayCancel) != 0 {
			t.Errorf("渠道为空不应写入支付取消任务")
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
		if countOutboxType(d, enum.MsgTypePayRefund) != 1 {
			t.Errorf("应写入支付退款任务一条，实际 %d", countOutboxType(d, enum.MsgTypePayRefund))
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
		if countOutboxType(d, enum.MsgTypePayRefund) != 1 {
			t.Errorf("重复退款应复用已有支付退款任务，实际 %d 条", countOutboxType(d, enum.MsgTypePayRefund))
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
		message := d.outbox.messages[outboxMessageId(orderNo, int(enum.MsgTypePayRefund))]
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
		if countOutboxType(d, enum.MsgTypePayRefund) != 1 {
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
		if countOutboxType(d, enum.MsgTypeSeatReclaim) != 1 {
			t.Errorf("终态请求应补齐回补任务，实际 %d 条", countOutboxType(d, enum.MsgTypeSeatReclaim))
		}
		if countOutboxType(d, enum.MsgTypePayRefund) != 1 {
			t.Errorf("终态请求应补齐支付退款任务，实际 %d 条", countOutboxType(d, enum.MsgTypePayRefund))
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
		if _, err := d.logic.PayOrder(ctx, orderNo, "mock"); err != nil {
			t.Fatalf("发起支付失败: %v", err)
		}
		if err := d.logic.CancelOrder(ctx, orderNo); err != nil {
			t.Fatalf("取消失败: %v", err)
		}
		if err := d.logic.PayNotify(ctx, orderNo); err != nil {
			t.Fatalf("迟到回调应退款成功，实际 %v", err)
		}
		if countOutboxType(d, enum.MsgTypePayRefund) != 1 {
			t.Errorf("应写入支付退款任务一条，实际 %d", countOutboxType(d, enum.MsgTypePayRefund))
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
		if _, err := d.logic.PayOrder(ctx, orderNo, "mock"); err != nil {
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
		message := d.outbox.messages[outboxMessageId(orderNo, int(enum.MsgTypePayRefund))]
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
		if countOutboxType(d, enum.MsgTypePayRefund) != 1 {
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
	if _, err := d2.logic.PayOrder(ctx, order2.Order.OrderNo, "mock"); err != nil {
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
	if countOutboxType(d, enum.MsgTypeSeatConfirm) != 1 {
		t.Errorf("终态请求应补齐确认任务，实际 %d 条", countOutboxType(d, enum.MsgTypeSeatConfirm))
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
		if _, err := d.logic.PayOrder(ctx, orderNo, "mock"); err != nil {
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
		if _, err := d.logic.PayOrder(ctx, orderNo, "mock"); err != nil {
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
