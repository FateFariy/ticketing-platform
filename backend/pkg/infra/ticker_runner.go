package infra

import (
	"context"
	"sync"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/logx"
)

const (
	defaultTickerInterval = time.Second      // 默认调度周期
	defaultTickerTimeout  = 30 * time.Second // 默认单轮执行超时
)

// tickerRunner 保存周期调度配置与运行状态
type tickerRunner struct {
	run       func(context.Context) error
	interval  time.Duration
	timeout   time.Duration
	immediate bool
	ctx       context.Context
	cancel    context.CancelFunc
	startOnce sync.Once
	stopOnce  sync.Once
	wg        sync.WaitGroup
}

var _ LifecycleComponent = (*TickerRunner)(nil)

// Option 配置 TickerRunner 的函数选项
type Option func(*tickerRunner)

// WithInterval 设置调度周期，非正值时保持默认
func WithInterval(d time.Duration) Option {
	return func(r *tickerRunner) {
		if d > 0 {
			r.interval = d
		}
	}
}

// WithTimeout 设置单轮执行超时，非正值时保持默认
func WithTimeout(d time.Duration) Option {
	return func(r *tickerRunner) {
		if d > 0 {
			r.timeout = d
		}
	}
}

// WithRunImmediately 设置 Start 时先同步执行一次回调，随后再按周期派发
func WithRunImmediately() Option {
	return func(r *tickerRunner) {
		r.immediate = true
	}
}

// WithoutTimeout 关闭单轮超时，回调仅受调度器生命周期上下文约束
func WithoutTimeout() Option {
	return func(r *tickerRunner) {
		r.timeout = 0
	}
}

// TickerRunner 以 time.Ticker 周期执行回调的生命周期组件，Start 与 Stop 均幂等；
// 启用 WithRunImmediately 时 Start 会同步执行首轮
type TickerRunner struct {
	*tickerRunner
}

// NewTickerRunner 构造周期调度组件，未传选项时使用默认周期与单轮超时
func NewTickerRunner(run func(context.Context) error, opts ...Option) *TickerRunner {
	if run == nil {
		panic("[infra] TickerRunner 执行回调不能为空")
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &tickerRunner{
		run:      run,
		interval: defaultTickerInterval,
		timeout:  defaultTickerTimeout,
		ctx:      ctx,
		cancel:   cancel,
	}
	for _, opt := range opts {
		opt(r)
	}
	return &TickerRunner{tickerRunner: r}
}

// Start 启动调度 goroutine，重复调用只生效一次；启用 WithRunImmediately 时先同步执行首轮
func (t *TickerRunner) Start() {
	t.startOnce.Do(func() {
		if t.ctx.Err() != nil {
			return
		}
		if t.immediate {
			t.runOnce()
		}
		t.wg.Add(1)
		go t.loop()
		logx.Infof("[infra] TickerRunner 已启动: interval=%s timeout=%s immediate=%v", t.interval, t.timeout, t.immediate)
	})
}

// Stop 取消上下文并等待调度 goroutine 退出，重复调用只生效一次
func (t *TickerRunner) Stop() {
	t.stopOnce.Do(func() {
		t.cancel()
		t.wg.Wait()
		logx.Infof("[infra] TickerRunner 已停止")
	})
}

// loop 按周期派发单轮执行，上下文取消后不再派发新任务
func (t *TickerRunner) loop() {
	defer t.wg.Done()
	ticker := time.NewTicker(t.interval)
	defer ticker.Stop()
	for {
		select {
		case <-t.ctx.Done():
			return
		case <-ticker.C:
			t.runOnce()
		}
	}
}

// runOnce 执行单轮回调，配置超时时附加超时上下文；失败只记录日志
func (t *TickerRunner) runOnce() {
	if t.timeout <= 0 {
		if err := t.run(t.ctx); err != nil {
			logx.WithContext(t.ctx).Errorf("[infra] TickerRunner 单轮执行失败: %v", err)
		}
		return
	}
	runCtx, cancel := context.WithTimeout(t.ctx, t.timeout)
	defer cancel()
	if err := t.run(runCtx); err != nil {
		logx.WithContext(runCtx).Errorf("[infra] TickerRunner 单轮执行失败: %v", err)
	}
}
