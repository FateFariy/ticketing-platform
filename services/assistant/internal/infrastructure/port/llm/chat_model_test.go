package llm

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/config"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// llmFakeResult 单次模型调用的预置结果
type llmFakeResult struct {
	msg *schema.Message
	err error
}

// llmFakeModel 可编排每次调用结果的模型桩，并记录调用次数、开始时间与并发峰值
type llmFakeModel struct {
	results []llmFakeResult
	delay   time.Duration

	mu     sync.Mutex
	calls  int
	starts []time.Time

	active atomic.Int32
	peak   atomic.Int32
}

var _ model.BaseModel[*schema.Message] = (*llmFakeModel)(nil)

// Generate 记录调用并返回本次预置结果
func (f *llmFakeModel) Generate(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	current := f.active.Add(1)
	defer f.active.Add(-1)
	for {
		peak := f.peak.Load()
		if current <= peak || f.peak.CompareAndSwap(peak, current) {
			break
		}
	}

	result := f.beginCall()
	if result.err != nil {
		return nil, result.err
	}
	return result.msg, nil
}

// Stream 记录调用并把本次预置结果包成单元素流
func (f *llmFakeModel) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	result := f.beginCall()
	if result.err != nil {
		return nil, result.err
	}
	return schema.StreamReaderFromArray([]*schema.Message{result.msg}), nil
}

// beginCall 累加调用次数、记录开始时间并按序取本次结果
func (f *llmFakeModel) beginCall() llmFakeResult {
	f.mu.Lock()
	f.calls++
	index := f.calls - 1
	f.starts = append(f.starts, time.Now())
	result := f.resultAtLocked(index)
	f.mu.Unlock()

	if f.delay > 0 {
		time.Sleep(f.delay)
	}
	return result
}

// resultAtLocked 取第 index 次调用的结果，耗尽后重复最后一条
func (f *llmFakeModel) resultAtLocked(index int) llmFakeResult {
	if index < len(f.results) {
		return f.results[index]
	}
	if len(f.results) > 0 {
		return f.results[len(f.results)-1]
	}
	return llmFakeResult{msg: schema.AssistantMessage("ok", nil)}
}

// callCount 返回累计调用次数
func (f *llmFakeModel) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// startTimes 返回各次调用的开始时间副本
func (f *llmFakeModel) startTimes() []time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]time.Time(nil), f.starts...)
}

// peakConcurrency 返回观测到的并发峰值
func (f *llmFakeModel) peakConcurrency() int32 {
	return f.peak.Load()
}

// llmFakeEmitter 记录全部投递事件的事件发射口桩
type llmFakeEmitter struct {
	err    error
	mu     sync.Mutex
	events []vo.Event
}

var _ adapter.Emitter = (*llmFakeEmitter)(nil)

// Emit 记录事件并返回预置错误
func (e *llmFakeEmitter) Emit(ctx context.Context, event vo.Event) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.events = append(e.events, event)
	return e.err
}

// eventCount 返回已投递事件数
func (e *llmFakeEmitter) eventCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.events)
}

func TestCircuitBreakerModelIsolation(t *testing.T) {
	t.Run("连续失败后按模型名打开熔断", func(t *testing.T) {
		errUpstream := errors.New("upstream 500")
		baseA := &llmFakeModel{results: []llmFakeResult{{err: errUpstream}}}
		breakerA := newCircuitBreakerModel(baseA, "model-a")
		ctx := context.Background()

		for i := 0; i < breakerFailureThreshold; i++ {
			if _, err := breakerA.Generate(ctx, nil); !errors.Is(err, errUpstream) {
				t.Fatalf("第 %d 次失败期望原错误，实际 %v", i+1, err)
			}
		}
		callsBeforeOpen := baseA.callCount()

		if _, err := breakerA.Generate(ctx, nil); !errors.Is(err, errBreakerOpen) {
			t.Fatalf("熔断打开后期望返回熔断错误，实际 %v", err)
		}
		if got := baseA.callCount(); got != callsBeforeOpen {
			t.Fatalf("熔断打开后下游调用次数不应增长，期望 %d，实际 %d", callsBeforeOpen, got)
		}

		baseB := &llmFakeModel{}
		breakerB := newCircuitBreakerModel(baseB, "model-b")
		if _, err := breakerB.Generate(ctx, nil); err != nil {
			t.Fatalf("模型 B 不应受模型 A 熔断影响: %v", err)
		}
		if got := baseB.callCount(); got != 1 {
			t.Fatalf("模型 B 下游调用次数期望 1，实际 %d", got)
		}
	})

	t.Run("用户取消不计入连续失败", func(t *testing.T) {
		errUpstream := errors.New("upstream 500")
		base := &llmFakeModel{results: []llmFakeResult{
			{err: errUpstream},
			{err: errUpstream},
			{err: errUpstream},
			{err: errUpstream},
			{err: context.Canceled},
			{msg: schema.AssistantMessage("ok", nil)},
		}}
		breaker := newCircuitBreakerModel(base, "cancel-model")
		ctx := context.Background()

		for i := 0; i < 4; i++ {
			if _, err := breaker.Generate(ctx, nil); err == nil {
				t.Fatalf("第 %d 次调用期望失败", i+1)
			}
		}
		if _, err := breaker.Generate(ctx, nil); !errors.Is(err, context.Canceled) {
			t.Fatalf("期望取消失败原样返回，实际 %v", err)
		}
		if _, err := breaker.Generate(ctx, nil); err != nil {
			t.Fatalf("取消后成功调用应放行，实际 %v", err)
		}
	})
}

func TestFallbackModel(t *testing.T) {
	t.Run("主模型非取消错误降级", func(t *testing.T) {
		errUpstream := errors.New("upstream 500")
		primary := &llmFakeModel{results: []llmFakeResult{{err: errUpstream}}}
		backup := &llmFakeModel{results: []llmFakeResult{{msg: schema.AssistantMessage("备模型", nil)}}}
		fellBack := newFallbackModel(primary, backup)

		msg, err := fellBack.Generate(context.Background(), nil)
		if err != nil {
			t.Fatalf("备模型应成功，实际 %v", err)
		}
		if msg.Content != "备模型" {
			t.Fatalf("返回内容期望 %q，实际 %q", "备模型", msg.Content)
		}
		if got := backup.callCount(); got != 1 {
			t.Fatalf("备模型调用次数期望 1，实际 %d", got)
		}
	})

	t.Run("主模型取消不降级", func(t *testing.T) {
		primary := &llmFakeModel{results: []llmFakeResult{{err: context.Canceled}}}
		backup := &llmFakeModel{}
		fellBack := newFallbackModel(primary, backup)

		if _, err := fellBack.Generate(context.Background(), nil); !errors.Is(err, context.Canceled) {
			t.Fatalf("期望取消错误原样返回，实际 %v", err)
		}
		if got := backup.callCount(); got != 0 {
			t.Fatalf("取消时备模型不应被调用，实际调用 %d 次", got)
		}
	})

	t.Run("无备模型时原样返回主模型错误", func(t *testing.T) {
		errUpstream := errors.New("upstream 500")
		primary := &llmFakeModel{results: []llmFakeResult{{err: errUpstream}}}
		fellBack := newFallbackModel(primary, nil)

		if _, err := fellBack.Generate(context.Background(), nil); !errors.Is(err, errUpstream) {
			t.Fatalf("期望主模型错误原样返回，实际 %v", err)
		}
	})
}

func TestChatModelUserCancelNotCounted(t *testing.T) {
	errUpstream := errors.New("upstream 500")
	primary := &llmFakeModel{results: []llmFakeResult{
		{err: errUpstream},
		{err: errUpstream},
		{err: errUpstream},
		{err: errUpstream},
		{err: context.Canceled},
		{msg: schema.AssistantMessage("ok", nil)},
	}}
	backup := &llmFakeModel{results: []llmFakeResult{{err: errUpstream}}}
	emitter := &llmFakeEmitter{}
	chain := newFallbackModel(
		newCircuitBreakerModel(primary, "cancel-model"),
		backup,
	)
	ctx := adapter.WithEmitter(context.Background(), emitter)

	for i := 0; i < 4; i++ {
		if _, err := chain.Generate(ctx, nil); err == nil {
			t.Fatalf("第 %d 次调用期望失败", i+1)
		}
	}
	backupCalls := backup.callCount()
	if _, err := chain.Generate(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("期望取消错误原样返回，实际 %v", err)
	}
	if got := backup.callCount(); got != backupCalls {
		t.Fatalf("取消时备模型不应被调用，期望 %d 次，实际 %d 次", backupCalls, got)
	}
	if got := emitter.eventCount(); got != 0 {
		t.Fatalf("取消时不应产生事件，实际 %d 个", got)
	}
	if _, err := chain.Generate(ctx, nil); err != nil {
		t.Fatalf("取消不计入熔断，后续成功调用应放行，实际 %v", err)
	}
}

func TestChatModelCanceledContextSkipsDownstream(t *testing.T) {
	primary := &llmFakeModel{}
	backup := &llmFakeModel{}
	emitter := &llmFakeEmitter{}
	chain := newFallbackModel(
		newCircuitBreakerModel(primary, "canceled-context"),
		backup,
	)

	ctx, cancel := context.WithCancel(adapter.WithEmitter(context.Background(), emitter))
	cancel()
	if _, err := chain.Generate(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("期望 ctx 取消错误，实际 %v", err)
	}
	if got := primary.callCount(); got != 0 {
		t.Fatalf("ctx 取消后不应触达主模型，实际调用 %d 次", got)
	}
	if got := backup.callCount(); got != 0 {
		t.Fatalf("ctx 取消后不应触达备模型，实际调用 %d 次", got)
	}
	if got := emitter.eventCount(); got != 0 {
		t.Fatalf("ctx 取消后不应产生事件，实际 %d 个", got)
	}

	if _, err := chain.Generate(context.Background(), nil); err != nil {
		t.Fatalf("取消后熔断状态应保持关闭，实际 %v", err)
	}
}

func TestChatModelNewChatModelValidation(t *testing.T) {
	valid := config.LLMConf{
		Provider:      "openai",
		Model:         "gpt-4o-mini",
		BaseURL:       "http://127.0.0.1:1/v1",
		APIKey:        "test-key",
		FallbackModel: "gpt-4o-mini-fallback",
		Timeout:       time.Second,
	}

	tooHot := float32(2.5)
	tooDiverse := float32(1.5)
	cases := []struct {
		name    string
		conf    config.LLMConf
		wantErr bool
	}{
		{name: "空配置", conf: config.LLMConf{}, wantErr: true},
		{name: "供应商不支持", conf: config.LLMConf{Provider: "anthropic", Model: "m", BaseURL: "http://127.0.0.1:1/v1", APIKey: "k"}, wantErr: true},
		{name: "缺少模型名", conf: config.LLMConf{Provider: "openai", BaseURL: "http://127.0.0.1:1/v1", APIKey: "k"}, wantErr: true},
		{name: "缺少地址", conf: config.LLMConf{Provider: "openai", Model: "m", APIKey: "k"}, wantErr: true},
		{name: "缺少密钥", conf: config.LLMConf{Provider: "openai", Model: "m", BaseURL: "http://127.0.0.1:1/v1"}, wantErr: true},
		{name: "温度越界", conf: config.LLMConf{Provider: "openai", Model: "m", BaseURL: "http://127.0.0.1:1/v1", APIKey: "k", Temperature: &tooHot}, wantErr: true},
		{name: "topP越界", conf: config.LLMConf{Provider: "openai", Model: "m", BaseURL: "http://127.0.0.1:1/v1", APIKey: "k", TopP: &tooDiverse}, wantErr: true},
		{name: "输出上限越界", conf: config.LLMConf{Provider: "openai", Model: "m", BaseURL: "http://127.0.0.1:1/v1", APIKey: "k", MaxTokens: 65537}, wantErr: true},
		{name: "方舟缺少密钥", conf: config.LLMConf{Provider: "ark", Model: "ep-2024"}, wantErr: true},
		{name: "合法配置", conf: valid},
		{name: "方舟合法配置", conf: config.LLMConf{Provider: "ark", Model: "ep-2024", APIKey: "ark-key"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			built, err := NewChatModel(context.Background(), tc.conf)
			if tc.wantErr {
				if err == nil {
					t.Fatal("期望返回错误，实际为 nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("构造模型失败: %v", err)
			}
			if built == nil {
				t.Fatal("构造结果不应为 nil")
			}
		})
	}
}
