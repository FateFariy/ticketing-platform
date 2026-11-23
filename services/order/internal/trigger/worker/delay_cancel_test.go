package worker

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/logic"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/aggregate"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/order/internal/error"
)

const (
	testBackoff = 5 * time.Second
	testNow     = 1700000000
)

var (
	_ adapter.DelayTaskQueue = (*fakeQueue)(nil)
	_ logic.TicketOrderLogic = (*fakeOrders)(nil)
)

type fakeQueue struct {
	due           []string
	scores        map[string]time.Time
	removeFails   map[string]int
	rescheduleErr error
	removed       []string
	rescheduled   map[string]time.Time
}

func newFakeQueue(members ...string) *fakeQueue {
	q := &fakeQueue{
		due:         members,
		scores:      make(map[string]time.Time, len(members)),
		removeFails: make(map[string]int),
		rescheduled: make(map[string]time.Time),
	}
	for _, member := range members {
		q.scores[member] = time.Unix(testNow, 0)
	}
	return q
}

func (f *fakeQueue) ListDue(context.Context, time.Time, int) ([]string, error) {
	return slices.Clone(f.due), nil
}

func (f *fakeQueue) Reschedule(_ context.Context, member string, at time.Time) error {
	if f.rescheduleErr != nil {
		return f.rescheduleErr
	}
	f.rescheduled[member] = at
	f.scores[member] = at
	return nil
}

func (f *fakeQueue) Remove(_ context.Context, member string) error {
	if f.removeFails[member] > 0 {
		f.removeFails[member]--
		return errors.New("清理失败")
	}
	f.removed = append(f.removed, member)
	delete(f.scores, member)
	return nil
}

type fakeOrders struct {
	cancelErr error
	calls     int
}

func (f *fakeOrders) CreateOrder(context.Context, *vo.OrderCommand) (*aggregate.OrderDetail, error) {
	return nil, nil
}

func (f *fakeOrders) GetOrder(context.Context, int64, int64) (*aggregate.OrderDetail, error) {
	return nil, nil
}

func (f *fakeOrders) ListOrders(context.Context, int64, int32, int32, int32) ([]*entity.Order, error) {
	return nil, nil
}

func (f *fakeOrders) PayOrder(context.Context, int64, string) (string, error) {
	return "", nil
}

func (f *fakeOrders) PayNotify(context.Context, int64) error {
	return nil
}

func (f *fakeOrders) CancelOrder(context.Context, int64) error {
	f.calls++
	return f.cancelErr
}

func (f *fakeOrders) RefundOrder(context.Context, int64, int64) error {
	return nil
}

func newTestWorker(t *testing.T, queue adapter.DelayTaskQueue, orders logic.TicketOrderLogic) *DelayCancelWorker {
	t.Helper()
	return NewDelayCancelWorker(queue, orders, 10, testBackoff, time.Minute,
		func() time.Time { return time.Unix(testNow, 0) })
}

func TestDelayCancelWorkerRunOnce(t *testing.T) {
	tests := []struct {
		name          string
		members       []string
		cancelErr     error
		rescheduleErr error
		check         func(*testing.T, *fakeQueue, *fakeOrders)
	}{
		{
			name:    "成功取消后清理任务",
			members: []string{"1001"},
			check: func(t *testing.T, q *fakeQueue, o *fakeOrders) {
				if o.calls != 1 || !slices.Equal(q.removed, []string{"1001"}) || len(q.rescheduled) != 0 {
					t.Fatalf("成功取消结果不符: calls=%d removed=%v rescheduled=%v", o.calls, q.removed, q.rescheduled)
				}
			},
		},
		{
			name:      "已支付终态清理任务",
			members:   []string{"1001"},
			cancelErr: errorx.ErrOrderStatusInvalid.Format(1001),
			check: func(t *testing.T, q *fakeQueue, o *fakeOrders) {
				if o.calls != 1 || !slices.Equal(q.removed, []string{"1001"}) || len(q.rescheduled) != 0 {
					t.Fatalf("已支付结果不符: calls=%d removed=%v rescheduled=%v", o.calls, q.removed, q.rescheduled)
				}
			},
		},
		{
			name:      "订单不存在清理任务",
			members:   []string{"1001"},
			cancelErr: errorx.ErrOrderNotFound.Format(1001),
			check: func(t *testing.T, q *fakeQueue, o *fakeOrders) {
				if o.calls != 1 || !slices.Equal(q.removed, []string{"1001"}) || len(q.rescheduled) != 0 {
					t.Fatalf("订单不存在结果不符: calls=%d removed=%v rescheduled=%v", o.calls, q.removed, q.rescheduled)
				}
			},
		},
		{
			name:      "瞬时失败改期保留任务",
			members:   []string{"1001"},
			cancelErr: errors.New("数据库不可用"),
			check: func(t *testing.T, q *fakeQueue, o *fakeOrders) {
				want := map[string]time.Time{"1001": time.Unix(testNow, 0).Add(testBackoff)}
				if o.calls != 1 || len(q.removed) != 0 || !maps.Equal(q.rescheduled, want) {
					t.Fatalf("瞬时失败结果不符: calls=%d removed=%v rescheduled=%v", o.calls, q.removed, q.rescheduled)
				}
			},
		},
		{
			name:          "改期失败保留原到期时间",
			members:       []string{"1001"},
			cancelErr:     errors.New("下游不可用"),
			rescheduleErr: errors.New("Redis 不可用"),
			check: func(t *testing.T, q *fakeQueue, o *fakeOrders) {
				want := map[string]time.Time{"1001": time.Unix(testNow, 0)}
				if o.calls != 1 || len(q.removed) != 0 || !maps.Equal(q.scores, want) {
					t.Fatalf("改期失败结果不符: calls=%d removed=%v scores=%v", o.calls, q.removed, q.scores)
				}
			},
		},
		{
			name:    "非法订单号清理任务",
			members: []string{"bad"},
			check: func(t *testing.T, q *fakeQueue, o *fakeOrders) {
				if o.calls != 0 || !slices.Equal(q.removed, []string{"bad"}) {
					t.Fatalf("非法订单号结果不符: calls=%d removed=%v", o.calls, q.removed)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			queue := newFakeQueue(tt.members...)
			queue.rescheduleErr = tt.rescheduleErr
			orders := &fakeOrders{cancelErr: tt.cancelErr}
			if err := newTestWorker(t, queue, orders).RunOnce(context.Background()); err != nil {
				t.Fatalf("单轮消费失败: %v", err)
			}
			tt.check(t, queue, orders)
		})
	}
}

func TestDelayCancelWorkerRemoveFailureRetried(t *testing.T) {
	queue := newFakeQueue("1001")
	queue.removeFails["1001"] = 1
	orders := &fakeOrders{}
	worker := newTestWorker(t, queue, orders)
	ctx := context.Background()

	if err := worker.RunOnce(ctx); err != nil {
		t.Fatalf("首轮消费失败: %v", err)
	}
	if len(queue.removed) != 0 || orders.calls != 1 {
		t.Fatalf("清理失败时不应标记完成: removed=%v calls=%d", queue.removed, orders.calls)
	}

	if err := worker.RunOnce(ctx); err != nil {
		t.Fatalf("次轮消费失败: %v", err)
	}
	if !slices.Equal(queue.removed, []string{"1001"}) || orders.calls != 2 {
		t.Fatalf("次轮应清理成功: removed=%v calls=%d", queue.removed, orders.calls)
	}
}
