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
	ctx       context.Context
	cancel    context.CancelFunc
	startOnce sync.Once
	stopOnce  sync.Once
	wg        sync.WaitGroup
}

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

// TickerRunner 以 time.Ticker 周期执行回调的生命周期组件，Start 与 Stop 均幂等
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

// Start 启动调度 goroutine，重复调用只生效一次
func (t *TickerRunner) Start() {
	t.startOnce.Do(func() {
		t.wg.Add(1)
		go t.loop()
		logx.Infof("[infra] TickerRunner 已启动: interval=%s timeout=%s", t.interval, t.timeout)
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
			runCtx, cancel := context.WithTimeout(t.ctx, t.timeout)
			if err := t.run(runCtx); err != nil {
				logx.WithContext(runCtx).Errorf("[infra] TickerRunner 单轮执行失败: %v", err)
			}
			cancel()
		}
	}
}

var _ LifecycleComponent = (*TickerRunner)(nil)
