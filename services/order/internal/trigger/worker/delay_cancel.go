// Package worker 承载 order 进程的后台入站触发器
package worker

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/logic"
	errorx "github.com/swiftbit/ticketing-platform/services/order/internal/error"
)

// DelayCancelWorker 延迟关单消费者，按到期订单号调用订单取消用例
type DelayCancelWorker struct {
	queue       adapter.DelayTaskQueue
	orders      logic.TicketOrderLogic
	batchSize   int
	backoffBase time.Duration
	backoffMax  time.Duration
	now         func() time.Time
}

// NewDelayCancelWorker 构造延迟关单消费者
func NewDelayCancelWorker(queue adapter.DelayTaskQueue, orders logic.TicketOrderLogic, batchSize int,
	backoffBase, backoffMax time.Duration, now func() time.Time) *DelayCancelWorker {
	return &DelayCancelWorker{
		queue:       queue,
		orders:      orders,
		batchSize:   batchSize,
		backoffBase: backoffBase,
		backoffMax:  backoffMax,
		now:         now,
	}
}

// RunOnce 执行一轮到期消费，单条失败不影响同轮其他任务
func (w *DelayCancelWorker) RunOnce(ctx context.Context) error {
	members, err := w.queue.ListDue(ctx, w.now(), w.batchSize)
	if err != nil {
		return fmt.Errorf("读取到期延迟任务: %w", err)
	}
	for _, member := range members {
		if ctx.Err() != nil {
			break
		}
		w.handleOne(ctx, member)
	}
	return nil
}

// handleOne 处理单个到期任务：终态清理，非终态失败改期
func (w *DelayCancelWorker) handleOne(ctx context.Context, member string) {
	orderNo, err := strconv.ParseInt(member, 10, 64)
	if err != nil {
		logx.WithContext(ctx).Errorf("[order] 延迟任务 %s 订单号非法: %v", member, err)
		w.remove(ctx, member)
		return
	}
	err = w.orders.CancelOrder(ctx, orderNo)
	if isTerminal(err) {
		w.remove(ctx, member)
		return
	}
	at := w.now().Add(min(w.backoffBase, w.backoffMax))
	logx.WithContext(ctx).Errorf("[order] 延迟任务 %s 关单失败，改期至 %s: %v", member, at.Format(time.DateTime), err)
	if err := w.queue.Reschedule(ctx, member, at); err != nil {
		logx.WithContext(ctx).Errorf("[order] 延迟任务 %s 改期失败，保留原到期时间: %v", member, err)
	}
}

// isTerminal 判定订单不存在、状态流转非法或已成功处理为终态
func isTerminal(err error) bool {
	return err == nil || errors.Is(err, errorx.ErrOrderNotFound) || errors.Is(err, errorx.ErrOrderStatusInvalid)
}

// remove 清理到期任务，清理失败时保留原任务由下一轮重试
func (w *DelayCancelWorker) remove(ctx context.Context, member string) {
	if err := w.queue.Remove(ctx, member); err != nil {
		logx.WithContext(ctx).Errorf("[order] 清理延迟任务 %s 失败: %v", member, err)
	}
}
