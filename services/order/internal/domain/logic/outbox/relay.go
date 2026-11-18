package outbox

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
)

// outboxTaskTimeout 单轮中继执行时长上限，避免下游异常时长期占用调度 goroutine
const outboxTaskTimeout = 30 * time.Second

// RelayOptions outbox 中继配置，全部有界
type RelayOptions struct {
	Interval    time.Duration // 扫描间隔
	BatchSize   int           // 单轮扫描上限
	Lease       time.Duration // 已分发状态租约
	MaxRetry    int8          // 重试次数上限
	BackoffBase time.Duration // 退避基数
	BackoffMax  time.Duration // 退避上限
}

// RunResult 单轮中继执行结果
type RunResult struct {
	Reclaimed  int64 // 回收的滞留消息数
	Scanned    int   // 本轮扫描到的到期消息数
	Dispatched int   // 本轮投递成功数
	Failed     int   // 本轮投递失败数
}

// Relay 本地消息中继：扫描到期消息、条件抢占、按注册表派发、失败退避与滞留回收
type Relay struct {
	outbox   adapter.OutboxRepository
	handlers map[enum.MsgType]Handler
	opts     RelayOptions
	now      func() time.Time

	startOnce sync.Once
	stopOnce  sync.Once
	cancel    context.CancelFunc
	wg        sync.WaitGroup
}

// NewRelay 构造中继并按消息类型注册处理器，空集合或重复类型拒绝装配
func NewRelay(outbox adapter.OutboxRepository, handlers []Handler,
	opts RelayOptions, now func() time.Time) (*Relay, error) {
	if len(handlers) == 0 {
		return nil, errors.New("outbox 中继至少需要一个消息处理器")
	}
	registered := make(map[enum.MsgType]Handler, len(handlers))
	for _, handler := range handlers {
		messageType := handler.MessageType()
		if _, ok := registered[messageType]; ok {
			return nil, fmt.Errorf("outbox 消息类型 %d 重复注册", messageType)
		}
		registered[messageType] = handler
	}
	return &Relay{outbox: outbox, handlers: registered, opts: opts, now: now}, nil
}

// Start 启动周期扫描，随服务生命周期关闭
func (r *Relay) Start() {
	r.startOnce.Do(func() {
		ctx, cancel := context.WithCancel(context.Background())
		r.cancel = cancel
		r.wg.Add(1)
		go func() {
			defer r.wg.Done()
			ticker := time.NewTicker(r.opts.Interval)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					runCtx, runCancel := context.WithTimeout(ctx, outboxTaskTimeout)
					if _, err := r.RunOnce(runCtx); err != nil {
						logx.WithContext(runCtx).Errorf("[order] outbox 中继执行失败: %v", err)
					}
					runCancel()
				}
			}
		}()
		logx.Infof("[order] outbox 中继已启动: interval=%s batch=%d lease=%s maxRetry=%d",
			r.opts.Interval, r.opts.BatchSize, r.opts.Lease, r.opts.MaxRetry)
	})
}

// Stop 取消周期扫描并等待退出，可重复调用
func (r *Relay) Stop() {
	r.stopOnce.Do(func() {
		if r.cancel != nil {
			r.cancel()
		}
		r.wg.Wait()
		logx.Infof("[order] outbox 中继已停止")
	})
}

// RunOnce 执行一轮：先回收超租约的滞留消息，再扫描到期消息并逐条抢占投递
func (r *Relay) RunOnce(ctx context.Context) (*RunResult, error) {
	result := &RunResult{}
	now := r.now()
	reclaimed, err := r.outbox.UpdateMessageReclaimed(ctx, now.Add(-r.opts.Lease), now)
	if err != nil {
		logx.WithContext(ctx).Errorf("[order] outbox 回收滞留消息失败: %v", err)
	} else {
		result.Reclaimed = reclaimed
	}

	messages, err := r.outbox.ListDueMessages(ctx, now, r.opts.MaxRetry, r.opts.BatchSize)
	if err != nil {
		return result, err
	}
	result.Scanned = len(messages)
	for _, message := range messages {
		if ctx.Err() != nil {
			break
		}
		if err = r.DispatchOne(ctx, message); err != nil {
			result.Failed++
			logx.WithContext(ctx).Errorf("[order] outbox 消息 %s 投递失败: %v", message.MessageId, err)
			continue
		}
		result.Dispatched++
	}
	return result, nil
}

// DispatchOne 抢占并派发单条消息：条件更新未命中说明已被其他实例抢占，直接跳过
func (r *Relay) DispatchOne(ctx context.Context, message *entity.OutboxMessage) error {
	claimed, err := r.outbox.UpdateMessageClaim(ctx, message.MessageId)
	if err != nil {
		return fmt.Errorf("抢占消息 %s: %w", message.MessageId, err)
	}
	if claimed == 0 {
		return nil
	}
	handler, ok := r.handlers[message.MessageType]
	if !ok {
		err = fmt.Errorf("%w: 未知消息类型 %d", ErrUnrecoverable, message.MessageType)
	} else {
		err = handler.Handle(ctx, message)
	}
	if err != nil {
		r.handleFailure(ctx, message, err)
		return err
	}
	if err = r.outbox.UpdateMessageConsumed(ctx, message.MessageId); err != nil {
		return fmt.Errorf("标记消息 %s 已消费: %w", message.MessageId, err)
	}
	return nil
}

// handleFailure 记录失败态与退避时间；不可重试错误或达到上限时停止自动重试并告警
func (r *Relay) handleFailure(ctx context.Context, message *entity.OutboxMessage, cause error) {
	now := r.now()
	retry := message.RetryCount + 1
	if errors.Is(cause, ErrUnrecoverable) || retry >= r.opts.MaxRetry {
		retry = r.opts.MaxRetry
		if err := r.outbox.UpdateMessageFailed(ctx, message.MessageId, retry, now); err != nil {
			logx.WithContext(ctx).Errorf("[order] 标记消息 %s 失败态出错: %v", message.MessageId, err)
		}
		logx.WithContext(ctx).Errorf("[order] outbox 消息 %s 停止自动重试（retry=%d）: %v",
			message.MessageId, retry, cause)
		return
	}
	next := now.Add(r.backoff(retry))
	if err := r.outbox.UpdateMessageFailed(ctx, message.MessageId, retry, next); err != nil {
		logx.WithContext(ctx).Errorf("[order] 标记消息 %s 失败态出错: %v", message.MessageId, err)
	}
}

// backoff 指数退避：base * 2^(retry-1)，封顶 BackoffMax
func (r *Relay) backoff(retry int8) time.Duration {
	delay := r.opts.BackoffBase
	for i := int8(1); i < retry; i++ {
		if delay >= r.opts.BackoffMax {
			break
		}
		delay *= 2
	}
	return min(delay, r.opts.BackoffMax)
}
