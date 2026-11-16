package agent

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// runnerFakeEmitter 记录帧序的假发射口
type runnerFakeEmitter struct {
	mu   sync.Mutex
	list []vo.Event
}

var _ adapter.Emitter = (*runnerFakeEmitter)(nil)

func (e *runnerFakeEmitter) Emit(_ context.Context, event vo.Event) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.list = append(e.list, event)
	return nil
}

// names 返回按序记录的帧名
func (e *runnerFakeEmitter) names() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	names := make([]string, 0, len(e.list))
	for _, event := range e.list {
		names = append(names, event.Name())
	}
	return names
}

// events 返回按序记录的帧副本
func (e *runnerFakeEmitter) events() []vo.Event {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]vo.Event(nil), e.list...)
}

// indexOf 返回首个命中事件名的下标，未命中返回 -1
func (e *runnerFakeEmitter) indexOf(name string) int {
	for i, event := range e.events() {
		if event.Name() == name {
			return i
		}
	}
	return -1
}

// countOf 返回事件出现次数
func (e *runnerFakeEmitter) countOf(name string) int {
	count := 0
	for _, n := range e.names() {
		if n == name {
			count++
		}
	}
	return count
}

type runnerStubIn struct {
	Q string `json:"q"`
}

type runnerStubOut struct {
	Echo string `json:"echo"`
}

// runnerStubTool 领域桩工具：把入参回显为节目卡
type runnerStubTool struct {
	calls int32
}

var _ tools.Tool[runnerStubIn, runnerStubOut] = (*runnerStubTool)(nil)

func (t *runnerStubTool) Name() string { return "runner_stub" }

func (t *runnerStubTool) Description() string { return "回显入参" }

func (t *runnerStubTool) Invoke(_ context.Context, in *runnerStubIn) (*tools.ToolOutput, error) {
	atomic.AddInt32(&t.calls, 1)
	return tools.NewToolOutput(&vo.SearchProgramsResult{
		ToolPayload:  vo.ToolPayload{Tool: t.Name()},
		ProgramCards: []*vo.ProgramCard{{ProgramCardBase: &vo.ProgramCardBase{ProgramId: 1, Title: in.Q}}},
	})
}

// newRunnerStubTools 把桩工具包装成构造期工具集合
func newRunnerStubTools(t *testing.T, stub *runnerStubTool) []tool.BaseTool {
	t.Helper()
	bridged, err := NewBridgeTool[runnerStubIn, runnerStubOut](stub)
	if err != nil {
		t.Fatalf("构造桥接工具失败: %v", err)
	}
	return []tool.BaseTool{bridged}
}

// newTestRunner 构造运行器并断言装配成功
func newTestRunner(t *testing.T, cfg *EinoRunnerConfig, opts ...common.Option) *EinoRunner {
	t.Helper()
	runner, err := NewEinoRunner(cfg, opts...)
	if err != nil {
		t.Fatalf("构造运行器失败: %v", err)
	}
	return runner
}

// runnerFakeModel 按步推进的假模型：第一步文本 + 工具调用，第二步终答
type runnerFakeModel struct {
	mu       sync.Mutex
	step     int
	loopTool bool
}

var _ model.BaseModel[*schema.Message] = (*runnerFakeModel)(nil)

func (m *runnerFakeModel) Generate(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	return nil, errors.New("runner: 仅使用流式")
}

func (m *runnerFakeModel) Stream(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	m.mu.Lock()
	m.step++
	step := m.step
	loopTool := m.loopTool
	m.mu.Unlock()

	stream, writer := schema.Pipe[*schema.Message](8)
	go func() {
		defer writer.Close()
		index := 0
		if loopTool {
			writer.Send(&schema.Message{
				Role:    schema.Assistant,
				Content: "思考",
				ToolCalls: []schema.ToolCall{{
					Index:    &index,
					ID:       fmt.Sprintf("call_%d", step),
					Type:     "function",
					Function: schema.FunctionCall{Name: "runner_stub", Arguments: `{"q":"x"}`},
				}},
			}, nil)
			return
		}
		if step > 1 {
			writer.Send(schema.AssistantMessage("终答", nil), nil)
			return
		}
		writer.Send(schema.AssistantMessage("我先查。", nil), nil)
		writer.Send(&schema.Message{
			Role: schema.Assistant,
			ToolCalls: []schema.ToolCall{{
				Index:    &index,
				ID:       "call_1",
				Type:     "function",
				Function: schema.FunctionCall{Name: "runner_stub", Arguments: `{"q":"a`},
			}},
		}, nil)
		writer.Send(&schema.Message{
			Role: schema.Assistant,
			ToolCalls: []schema.ToolCall{{
				Index:    &index,
				Function: schema.FunctionCall{Arguments: `bc"}`},
			}},
		}, nil)
	}()
	return stream, nil
}

// runnerBlockingModel 流式阶段阻塞到 ctx 结束的假模型
type runnerBlockingModel struct{}

var _ model.BaseModel[*schema.Message] = (*runnerBlockingModel)(nil)

func (m *runnerBlockingModel) Generate(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	return nil, errors.New("runner: 仅使用流式")
}

func (m *runnerBlockingModel) Stream(ctx context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	stream, writer := schema.Pipe[*schema.Message](1)
	go func() {
		<-ctx.Done()
		writer.Send(nil, ctx.Err())
		writer.Close()
	}()
	return stream, nil
}

// TestRunnerToolThenAnswer 验证「推理 → 工具 → 再推理」闭环与 RunResult 回填
func TestRunnerToolThenAnswer(t *testing.T) {
	stub := &runnerStubTool{}
	runner := newTestRunner(t, &EinoRunnerConfig{
		Model:       &runnerFakeModel{},
		Instruction: "系统提示",
		MaxStep:     6,
		Tools:       newRunnerStubTools(t, stub),
		NewId:       func() string { return "msg_fixed" },
	})
	emitter := &runnerFakeEmitter{}

	result, err := runner.AgentRun(context.Background(), &vo.RunInput{Message: "你好"}, emitter)
	if err != nil {
		t.Fatalf("运行失败: %v", err)
	}
	if result.Steps != 2 {
		t.Fatalf("期望步数为 2，实际 %d", result.Steps)
	}
	if result.FinalText != "我先查。终答" {
		t.Fatalf("终答与增量不一致: %q", result.FinalText)
	}
	var streamed string
	for _, event := range emitter.events() {
		if content, ok := event.(*vo.TextMessageContent); ok {
			streamed += content.Delta
		}
	}
	if streamed != result.FinalText {
		t.Fatalf("RunResult.FinalText 必须等于帧内容拼接: 帧=%q 结果=%q", streamed, result.FinalText)
	}
	if atomic.LoadInt32(&stub.calls) != 1 {
		t.Fatalf("期望工具执行 1 次，实际 %d", stub.calls)
	}
	if emitter.countOf("TEXT_MESSAGE_START") != 1 || emitter.countOf("TEXT_MESSAGE_END") != 1 {
		t.Fatalf("文本消息必须一轮一条，实际帧序: %v", emitter.names())
	}
	if emitter.countOf("TOOL_CALL_START") != 1 || emitter.countOf("TOOL_CALL_END") != 1 {
		t.Fatalf("工具调用帧不成对，实际帧序: %v", emitter.names())
	}
	if emitter.countOf("CUSTOM") != 1 {
		t.Fatalf("期望 1 个 tool.result 帧，实际帧序: %v", emitter.names())
	}
	if emitter.indexOf("TOOL_CALL_END") > emitter.indexOf("CUSTOM") {
		t.Fatalf("tool.result 必须晚于 TOOL_CALL_END，实际帧序: %v", emitter.names())
	}
	if emitter.indexOf("TEXT_MESSAGE_END") != len(emitter.names())-1 {
		t.Fatalf("TEXT_MESSAGE_END 必须最后发出，实际帧序: %v", emitter.names())
	}
}

// TestRunnerMaxStep 验证步数触顶按正常结束收口并保留已生成文本
func TestRunnerMaxStep(t *testing.T) {
	stub := &runnerStubTool{}
	runner := newTestRunner(t, &EinoRunnerConfig{
		Model:       &runnerFakeModel{loopTool: true},
		Instruction: "系统提示",
		MaxStep:     2,
		Tools:       newRunnerStubTools(t, stub),
		NewId:       func() string { return "msg_fixed" },
	})
	emitter := &runnerFakeEmitter{}

	result, err := runner.AgentRun(context.Background(), &vo.RunInput{Message: "你好"}, emitter)
	if err != nil {
		t.Fatalf("步数触顶不应返回错误: %v", err)
	}
	if result.Steps != 2 {
		t.Fatalf("期望步数为 2，实际 %d", result.Steps)
	}
	if result.FinalText != "思考思考" {
		t.Fatalf("已生成文本必须完整保留: %q", result.FinalText)
	}
	if emitter.countOf("TEXT_MESSAGE_END") != 1 {
		t.Fatalf("触顶仍须收尾文本消息，实际帧序: %v", emitter.names())
	}
}

// TestRunnerCancel 验证取消与超时分别原样上抛
func TestRunnerCancel(t *testing.T) {
	runner := newTestRunner(t, &EinoRunnerConfig{Model: &runnerBlockingModel{}, Instruction: "系统提示", MaxStep: 4})

	t.Run("用户取消", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go func() {
			time.Sleep(20 * time.Millisecond)
			cancel()
		}()
		_, err := runner.AgentRun(ctx, &vo.RunInput{Message: "你好"}, &runnerFakeEmitter{})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("期望原样上抛 context.Canceled，实际 %v", err)
		}
		if errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("取消不应归为超时")
		}
	})

	t.Run("调用超时", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		defer cancel()
		_, err := runner.AgentRun(ctx, &vo.RunInput{Message: "你好"}, &runnerFakeEmitter{})
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("期望原样上抛 context.DeadlineExceeded，实际 %v", err)
		}
		if errors.Is(err, context.Canceled) {
			t.Fatalf("超时不应归为取消")
		}
	})
}

// runnerTextModel 只产出文本、不发起工具调用的假模型
type runnerTextModel struct{}

var _ model.BaseModel[*schema.Message] = (*runnerTextModel)(nil)

func (m *runnerTextModel) Generate(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	return nil, errors.New("runner: 仅使用流式")
}

func (m *runnerTextModel) Stream(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return schema.StreamReaderFromArray([]*schema.Message{schema.AssistantMessage("你好，我可以帮你找演出。", nil)}), nil
}

// TestRunnerZeroTools 验证零工具场景单轮仍可对话
func TestRunnerZeroTools(t *testing.T) {
	runner := newTestRunner(t, &EinoRunnerConfig{
		Model:       &runnerTextModel{},
		Instruction: "系统提示",
		MaxStep:     4,
		NewId:       func() string { return "msg_fixed" },
	})
	emitter := &runnerFakeEmitter{}

	result, err := runner.AgentRun(context.Background(), &vo.RunInput{Message: "你好"}, emitter)
	if err != nil {
		t.Fatalf("零工具场景运行失败: %v", err)
	}
	if result.Steps != 1 {
		t.Fatalf("零工具场景期望 1 步，实际 %d", result.Steps)
	}
	if result.FinalText != "你好，我可以帮你找演出。" {
		t.Fatalf("零工具场景终答不一致: %q", result.FinalText)
	}
	if emitter.countOf("TOOL_CALL_START") != 0 || emitter.countOf("CUSTOM") != 0 {
		t.Fatalf("零工具场景不应出现工具帧，实际帧序: %v", emitter.names())
	}
	if emitter.countOf("TEXT_MESSAGE_START") != 1 || emitter.countOf("TEXT_MESSAGE_END") != 1 {
		t.Fatalf("零工具场景文本消息帧不完整，实际帧序: %v", emitter.names())
	}
}

// runnerCaptureModel 记录模型入参并产出固定文本的假模型
type runnerCaptureModel struct {
	mu    sync.Mutex
	first []*schema.Message
}

var _ model.BaseModel[*schema.Message] = (*runnerCaptureModel)(nil)

func (m *runnerCaptureModel) Generate(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	return nil, errors.New("runner: 仅使用流式")
}

func (m *runnerCaptureModel) Stream(_ context.Context, msgs []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	m.mu.Lock()
	if m.first == nil {
		m.first = append([]*schema.Message(nil), msgs...)
	}
	m.mu.Unlock()
	return schema.StreamReaderFromArray([]*schema.Message{schema.AssistantMessage("ok", nil)}), nil
}

// systemMessage 返回首次模型调用时的系统消息内容
func (m *runnerCaptureModel) systemMessage(t *testing.T) string {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.first) == 0 || m.first[0].Role != schema.System {
		t.Fatalf("模型入参首条必须为系统消息，实际 %+v", m.first)
	}
	return m.first[0].Content
}

// TestRunnerMemoryInstruction 验证基础指令来自构造期配置，记忆块按轮追加
func TestRunnerMemoryInstruction(t *testing.T) {
	cases := []struct {
		name     string
		block    string
		wantText string
	}{
		{name: "无记忆块保持基础指令", wantText: "基础指令"},
		{name: "记忆块追加到指令尾部", block: "记忆块", wantText: "基础指令\n\n记忆块"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fakeModel := &runnerCaptureModel{}
			runner := newTestRunner(t, &EinoRunnerConfig{
				Model:       fakeModel,
				Instruction: "基础指令",
				MaxStep:     4,
				NewId:       func() string { return "msg_fixed" },
			})

			if _, err := runner.AgentRun(context.Background(), &vo.RunInput{Message: "你好", MemoryBlock: c.block}, &runnerFakeEmitter{}); err != nil {
				t.Fatalf("运行失败: %v", err)
			}
			if got := fakeModel.systemMessage(t); got != c.wantText {
				t.Fatalf("系统指令不符: got %q, want %q", got, c.wantText)
			}
		})
	}
}

// TestRunnerConcurrentIsolation 验证同一运行器并发两轮时事件互不串流
func TestRunnerConcurrentIsolation(t *testing.T) {
	runner := newTestRunner(t, &EinoRunnerConfig{
		Model:       &runnerTextModel{},
		Instruction: "系统提示",
		MaxStep:     4,
		NewId:       func() string { return "msg_fixed" },
	})
	emitters := []*runnerFakeEmitter{{}, {}}

	var wg sync.WaitGroup
	for _, emitter := range emitters {
		wg.Add(1)
		go func(e *runnerFakeEmitter) {
			defer wg.Done()
			if _, err := runner.AgentRun(context.Background(), &vo.RunInput{Message: "你好"}, e); err != nil {
				t.Errorf("并发运行失败: %v", err)
			}
		}(emitter)
	}
	wg.Wait()

	for i, emitter := range emitters {
		if emitter.countOf("TEXT_MESSAGE_START") != 1 || emitter.countOf("TEXT_MESSAGE_END") != 1 {
			t.Fatalf("第 %d 轮帧序不完整: %v", i, emitter.names())
		}
	}
}

// TestNewEinoRunnerRequiresModel 验证缺模型时构造期返回错误
func TestNewEinoRunnerRequiresModel(t *testing.T) {
	if _, err := NewEinoRunner(&EinoRunnerConfig{}); err == nil {
		t.Fatal("缺模型必须返回错误")
	}
}

// TestRunnerWithToolsOption 验证 WithTools 把领域工具转换为 eino 工具并接入运行器
func TestRunnerWithToolsOption(t *testing.T) {
	stub := &runnerStubTool{}
	runner := newTestRunner(t, &EinoRunnerConfig{
		Model:       &runnerFakeModel{},
		Instruction: "系统提示",
		MaxStep:     6,
		NewId:       func() string { return "msg_fixed" },
	}, WithTools[runnerStubIn, runnerStubOut](stub))
	emitter := &runnerFakeEmitter{}

	result, err := runner.AgentRun(context.Background(), &vo.RunInput{Message: "你好"}, emitter)
	if err != nil {
		t.Fatalf("运行失败: %v", err)
	}
	if result.FinalText != "我先查。终答" {
		t.Fatalf("终答与增量不一致: %q", result.FinalText)
	}
	if atomic.LoadInt32(&stub.calls) != 1 {
		t.Fatalf("期望工具执行 1 次，实际 %d", stub.calls)
	}
	if emitter.countOf("CUSTOM") != 1 {
		t.Fatalf("期望 1 个 tool.result 帧，实际帧序: %v", emitter.names())
	}
	if emitter.indexOf("TOOL_CALL_END") > emitter.indexOf("CUSTOM") {
		t.Fatalf("tool.result 必须晚于 TOOL_CALL_END，实际帧序: %v", emitter.names())
	}
}
