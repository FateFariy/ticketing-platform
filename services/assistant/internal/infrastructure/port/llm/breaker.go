package llm

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

const (
	breakerFailureThreshold = 5                // 连续失败达到该次数后打开熔断
	breakerOpenDuration     = 30 * time.Second // 熔断打开后的冷却时长
)

// errBreakerOpen 熔断打开期间拒绝调用下游
var errBreakerOpen = errors.New("模型熔断中")

// breakerState 单个模型的熔断状态
type breakerState struct {
	failures  int
	openUntil time.Time
}

// circuitBreakerModel 按模型名隔离的连续失败熔断
type circuitBreakerModel struct {
	next      model.BaseModel[*schema.Message]
	modelName string
	now       func() time.Time

	mu     sync.Mutex
	states map[string]*breakerState
}

// newCircuitBreakerModel 构造按模型名隔离的熔断装饰器
func newCircuitBreakerModel(next model.BaseModel[*schema.Message], modelName string) *circuitBreakerModel {
	return &circuitBreakerModel{
		next:      next,
		modelName: modelName,
		now:       time.Now,
		states:    make(map[string]*breakerState),
	}
}

// Generate 熔断打开或 ctx 已取消时直接失败，否则调用下游并按结果更新状态
func (m *circuitBreakerModel) Generate(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := m.beforeCall(); err != nil {
		return nil, err
	}
	msg, err := m.next.Generate(ctx, input, opts...)
	m.afterCall(err)
	return msg, err
}

// Stream 熔断打开或 ctx 已取消时直接失败，仅在建立流阶段记录结果
func (m *circuitBreakerModel) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := m.beforeCall(); err != nil {
		return nil, err
	}
	stream, err := m.next.Stream(ctx, input, opts...)
	m.afterCall(err)
	return stream, err
}

// beforeCall 检查熔断是否处于打开期
func (m *circuitBreakerModel) beforeCall() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.now().Before(m.stateLocked().openUntil) {
		return fmt.Errorf("模型 %s 熔断中: %w", m.modelName, errBreakerOpen)
	}
	return nil
}

// afterCall 成功清零连续失败，用户取消不计入失败，达到阈值后打开熔断
func (m *circuitBreakerModel) afterCall(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	state := m.stateLocked()
	if err == nil {
		state.failures = 0
		state.openUntil = time.Time{}
		return
	}
	if errors.Is(err, context.Canceled) {
		return
	}
	state.failures++
	if state.failures >= breakerFailureThreshold {
		state.failures = 0
		state.openUntil = m.now().Add(breakerOpenDuration)
	}
}

// stateLocked 取当前模型的熔断状态，调用方需持有锁
func (m *circuitBreakerModel) stateLocked() *breakerState {
	state, ok := m.states[m.modelName]
	if !ok {
		state = &breakerState{}
		m.states[m.modelName] = state
	}
	return state
}

var _ model.BaseModel[*schema.Message] = (*circuitBreakerModel)(nil)
