package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cloudwego/eino/adk"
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

// runnerInput 构造只含一条当前用户提问的模型入参
func runnerInput(question string) *vo.RunInput {
	return &vo.RunInput{Message: question}
}

// runnerFixedNow 固定时间源：UTC 02:30 对应 UTC+8 10:30
var runnerFixedNow = time.Date(2026, 12, 26, 2, 30, 0, 0, time.UTC)

const runnerTimeBlock = "当前时间：2026-12-26 10:30:00（UTC+8）"

func runnerFixedClock() func() time.Time {
	return func() time.Time { return runnerFixedNow }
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

// runnerErrorModel 流式阶段返回模型错误的假模型
type runnerErrorModel struct {
	err error
}

var _ model.BaseModel[*schema.Message] = (*runnerErrorModel)(nil)

func (m *runnerErrorModel) Generate(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	return nil, errors.New("runner: 仅使用流式")
}

func (m *runnerErrorModel) Stream(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	stream, writer := schema.Pipe[*schema.Message](1)
	go func() {
		writer.Send(nil, m.err)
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

	result, err := runner.AgentRun(context.Background(), runnerInput("你好"), emitter)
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
	var toolStart *vo.ToolCallStart
	var toolResult *vo.ToolCallResult
	for _, event := range emitter.events() {
		switch ev := event.(type) {
		case *vo.TextMessageContent:
			if ev.MessageId != "msg_fixed" {
				t.Fatalf("文本帧 messageId 不符: %q", ev.MessageId)
			}
			streamed += ev.Delta
		case *vo.ToolCallStart:
			toolStart = ev
		case *vo.ToolCallResult:
			toolResult = ev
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
	if emitter.countOf("TOOL_CALL_RESULT") != 1 {
		t.Fatalf("期望 1 个 TOOL_CALL_RESULT 帧，实际帧序: %v", emitter.names())
	}
	if emitter.indexOf("TOOL_CALL_END") > emitter.indexOf("TOOL_CALL_RESULT") {
		t.Fatalf("TOOL_CALL_RESULT 必须晚于 TOOL_CALL_END，实际帧序: %v", emitter.names())
	}
	if emitter.indexOf("TEXT_MESSAGE_END") != len(emitter.names())-1 {
		t.Fatalf("TEXT_MESSAGE_END 必须最后发出，实际帧序: %v", emitter.names())
	}
	if toolStart == nil || toolStart.Type != vo.EventToolCallStart || toolStart.ToolCallName != "runner_stub" || toolStart.ToolCallId != "call_1" {
		t.Fatalf("TOOL_CALL_START 字段不符: %+v", toolStart)
	}
	if toolResult == nil || toolResult.Type != vo.EventToolCallResult || toolResult.ToolCallId != toolStart.ToolCallId {
		t.Fatalf("TOOL_CALL_RESULT 字段不符: %+v", toolResult)
	}
	if toolResult.Content == "" || !strings.Contains(toolResult.Content, `"tool":"runner_stub"`) {
		t.Fatalf("TOOL_CALL_RESULT.content 应为结果 JSON 字符串: %q", toolResult.Content)
	}
	var searchResult vo.SearchProgramsResult
	if err := json.Unmarshal([]byte(toolResult.Content), &searchResult); err != nil {
		t.Fatalf("TOOL_CALL_RESULT.content 反序列化失败: %v, content=%q", err, toolResult.Content)
	}
	if searchResult.ToolName() != "runner_stub" {
		t.Fatalf("工具结果 tool 字段不符: %q", searchResult.ToolName())
	}
	if searchResult.ProgramCards == nil {
		t.Fatal("工具结果必须下发 programCards 而非 null")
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

	result, err := runner.AgentRun(context.Background(), runnerInput("你好"), emitter)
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
		_, err := runner.AgentRun(ctx, runnerInput("你好"), &runnerFakeEmitter{})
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
		_, err := runner.AgentRun(ctx, runnerInput("你好"), &runnerFakeEmitter{})
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("期望原样上抛 context.DeadlineExceeded，实际 %v", err)
		}
		if errors.Is(err, context.Canceled) {
			t.Fatalf("超时不应归为取消")
		}
	})
}

// TestRunnerModelError 验证模型流错误原样上抛且不返回运行结果
func TestRunnerModelError(t *testing.T) {
	wantErr := errors.New("模型调用失败")
	runner := newTestRunner(t, &EinoRunnerConfig{
		Model:       &runnerErrorModel{err: wantErr},
		Instruction: "系统提示",
		MaxStep:     4,
		NewId:       func() string { return "msg_fixed" },
	})
	result, err := runner.AgentRun(context.Background(), runnerInput("你好"), &runnerFakeEmitter{})
	if !errors.Is(err, wantErr) {
		t.Fatalf("期望原样上抛模型错误 %v，实际 %v", wantErr, err)
	}
	if result != nil {
		t.Fatalf("出错时不应返回运行结果: %+v", result)
	}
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

	result, err := runner.AgentRun(context.Background(), runnerInput("你好"), emitter)
	if err != nil {
		t.Fatalf("零工具场景运行失败: %v", err)
	}
	if result.Steps != 1 {
		t.Fatalf("零工具场景期望 1 步，实际 %d", result.Steps)
	}
	if result.FinalText != "你好，我可以帮你找演出。" {
		t.Fatalf("零工具场景终答不一致: %q", result.FinalText)
	}
	if emitter.countOf("TOOL_CALL_START") != 0 || emitter.countOf("TOOL_CALL_RESULT") != 0 {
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

// TestRunnerMemoryInstruction 验证当前时间块按轮注入基础指令，记忆块继续追加在尾部
func TestRunnerMemoryInstruction(t *testing.T) {
	cases := []struct {
		name     string
		block    string
		wantText string
	}{
		{name: "无记忆块仅注入当前时间", wantText: "基础指令\n\n" + runnerTimeBlock},
		{name: "记忆块追加到指令尾部", block: "记忆块", wantText: "基础指令\n\n" + runnerTimeBlock + "\n\n记忆块"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fakeModel := &runnerCaptureModel{}
			runner := newTestRunner(t, &EinoRunnerConfig{
				Model:       fakeModel,
				Instruction: "基础指令",
				MaxStep:     4,
				NewId:       func() string { return "msg_fixed" },
				Now:         runnerFixedClock(),
			})

			input := runnerInput("你好")
			input.MemoryBlock = c.block
			if _, err := runner.AgentRun(context.Background(), input, &runnerFakeEmitter{}); err != nil {
				t.Fatalf("运行失败: %v", err)
			}
			if got := fakeModel.systemMessage(t); got != c.wantText {
				t.Fatalf("系统指令不符: got %q, want %q", got, c.wantText)
			}
		})
	}
}

// TestRunnerWorkingMemoryAndMemoryInstruction 验证当前时间块、工作记忆块与长期记忆块按固定顺序注入系统指令
func TestRunnerWorkingMemoryAndMemoryInstruction(t *testing.T) {
	fakeModel := &runnerCaptureModel{}
	runner := newTestRunner(t, &EinoRunnerConfig{
		Model:       fakeModel,
		Instruction: "基础指令",
		MaxStep:     4,
		NewId:       func() string { return "msg_fixed" },
		Now:         runnerFixedClock(),
	})
	const workingMemoryBlock = "【会话工作记忆】上一轮生效条件仅供参考"
	input := &vo.RunInput{Message: "你好", WorkingMemoryBlock: workingMemoryBlock, MemoryBlock: "长期偏好块"}
	if _, err := runner.AgentRun(context.Background(), input, &runnerFakeEmitter{}); err != nil {
		t.Fatalf("运行失败: %v", err)
	}
	want := "基础指令\n\n" + runnerTimeBlock + "\n\n" + workingMemoryBlock + "\n\n长期偏好块"
	if got := fakeModel.systemMessage(t); got != want {
		t.Fatalf("系统指令顺序不符: got %q, want %q", got, want)
	}
}

// runnerSystemRecorder 逐次记录模型入参中系统消息内容的假模型
type runnerSystemRecorder struct {
	mu       sync.Mutex
	commands []string
}

var _ model.BaseModel[*schema.Message] = (*runnerSystemRecorder)(nil)

func (m *runnerSystemRecorder) Generate(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	return nil, errors.New("runner: 仅使用流式")
}

func (m *runnerSystemRecorder) Stream(_ context.Context, msgs []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	m.mu.Lock()
	if len(msgs) > 0 && msgs[0].Role == schema.System {
		m.commands = append(m.commands, msgs[0].Content)
	}
	m.mu.Unlock()
	return schema.StreamReaderFromArray([]*schema.Message{schema.AssistantMessage("ok", nil)}), nil
}

// TestRunnerCurrentTimePerRound 验证当前时间按轮从注入时钟读取，格式与 UTC+8 转换正确
func TestRunnerCurrentTimePerRound(t *testing.T) {
	clock := runnerFixedNow
	fakeModel := &runnerSystemRecorder{}
	runner := newTestRunner(t, &EinoRunnerConfig{
		Model:       fakeModel,
		Instruction: "基础指令",
		MaxStep:     4,
		NewId:       func() string { return "msg_fixed" },
		Now:         func() time.Time { return clock },
	})
	if _, err := runner.AgentRun(context.Background(), runnerInput("第一轮"), &runnerFakeEmitter{}); err != nil {
		t.Fatalf("第一轮运行失败: %v", err)
	}

	clock = runnerFixedNow.Add(2 * time.Hour)
	if _, err := runner.AgentRun(context.Background(), runnerInput("第二轮"), &runnerFakeEmitter{}); err != nil {
		t.Fatalf("第二轮运行失败: %v", err)
	}

	fakeModel.mu.Lock()
	defer fakeModel.mu.Unlock()
	want := []string{
		"基础指令\n\n" + runnerTimeBlock,
		"基础指令\n\n当前时间：2026-12-26 12:30:00（UTC+8）",
	}
	if !slices.Equal(fakeModel.commands, want) {
		t.Fatalf("逐轮系统指令不符: got %q, want %q", fakeModel.commands, want)
	}
}

// TestRunnerConcurrentIsolation 验证同一运行器并发两轮时事件与消息标识互不串流
func TestRunnerConcurrentIsolation(t *testing.T) {
	var seq atomic.Int32
	runner := newTestRunner(t, &EinoRunnerConfig{
		Model:       &runnerTextModel{},
		Instruction: "系统提示",
		MaxStep:     4,
		NewId:       func() string { return fmt.Sprintf("msg_%d", seq.Add(1)) },
	})
	emitters := []*runnerFakeEmitter{{}, {}}

	var wg sync.WaitGroup
	for _, emitter := range emitters {
		wg.Add(1)
		go func(e *runnerFakeEmitter) {
			defer wg.Done()
			if _, err := runner.AgentRun(context.Background(), runnerInput("你好"), e); err != nil {
				t.Errorf("并发运行失败: %v", err)
			}
		}(emitter)
	}
	wg.Wait()

	seenIds := make(map[string]struct{}, len(emitters))
	for i, emitter := range emitters {
		if emitter.countOf("TEXT_MESSAGE_START") != 1 || emitter.countOf("TEXT_MESSAGE_END") != 1 {
			t.Fatalf("第 %d 轮帧序不完整: %v", i, emitter.names())
		}
		ids := make(map[string]struct{})
		for _, event := range emitter.events() {
			switch ev := event.(type) {
			case *vo.TextMessageStart:
				ids[ev.MessageId] = struct{}{}
			case *vo.TextMessageContent:
				ids[ev.MessageId] = struct{}{}
			case *vo.TextMessageEnd:
				ids[ev.MessageId] = struct{}{}
			}
		}
		if len(ids) != 1 {
			t.Fatalf("第 %d 轮应只有一个 messageId，实际 %v", i, ids)
		}
		for id := range ids {
			seenIds[id] = struct{}{}
		}
	}
	if len(seenIds) != len(emitters) {
		t.Fatalf("并发轮次 messageId 应互不相同，实际 %v", seenIds)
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

	result, err := runner.AgentRun(context.Background(), runnerInput("你好"), emitter)
	if err != nil {
		t.Fatalf("运行失败: %v", err)
	}
	if result.FinalText != "我先查。终答" {
		t.Fatalf("终答与增量不一致: %q", result.FinalText)
	}
	if atomic.LoadInt32(&stub.calls) != 1 {
		t.Fatalf("期望工具执行 1 次，实际 %d", stub.calls)
	}
	if emitter.countOf("TOOL_CALL_RESULT") != 1 {
		t.Fatalf("期望 1 个 TOOL_CALL_RESULT 帧，实际帧序: %v", emitter.names())
	}
	if emitter.indexOf("TOOL_CALL_END") > emitter.indexOf("TOOL_CALL_RESULT") {
		t.Fatalf("TOOL_CALL_RESULT 必须晚于 TOOL_CALL_END，实际帧序: %v", emitter.names())
	}
}

// runnerCardModel 产出含节目卡标记文本的假模型
type runnerCardModel struct{}

var _ model.BaseModel[*schema.Message] = (*runnerCardModel)(nil)

func (m *runnerCardModel) Generate(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	return nil, errors.New("runner: 仅使用流式")
}

func (m *runnerCardModel) Stream(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return schema.StreamReaderFromArray([]*schema.Message{schema.AssistantMessage("看看[[card:101]]这个", nil)}), nil
}

// TestRunnerCardMarkerRewrite 验证节目卡标记改写为 CUSTOM 且文本消息与终答不含标记
func TestRunnerCardMarkerRewrite(t *testing.T) {
	runner := newTestRunner(t, &EinoRunnerConfig{
		Model:       &runnerCardModel{},
		Instruction: "系统提示",
		MaxStep:     4,
		NewId:       func() string { return "msg_fixed" },
	})
	emitter := &runnerFakeEmitter{}

	result, err := runner.AgentRun(context.Background(), runnerInput("你好"), emitter)
	if err != nil {
		t.Fatalf("运行失败: %v", err)
	}
	if result.FinalText != "看看这个" {
		t.Fatalf("终答应剔除标记: %q", result.FinalText)
	}
	if strings.Contains(result.FinalText, "[[card:") {
		t.Fatalf("终答不应包含标记: %q", result.FinalText)
	}
	if emitter.countOf("CUSTOM") != 1 || emitter.countOf("TEXT_MESSAGE_START") != 1 || emitter.countOf("TEXT_MESSAGE_END") != 1 {
		t.Fatalf("帧序不符: %v", emitter.names())
	}
	for _, event := range emitter.events() {
		if content, ok := event.(*vo.TextMessageContent); ok && strings.Contains(content.Delta, "[[card:") {
			t.Fatalf("文本帧不应包含标记: %q", content.Delta)
		}
	}
	var custom *vo.CustomProgramCard
	for _, event := range emitter.events() {
		if ev, ok := event.(*vo.CustomProgramCard); ok {
			custom = ev
		}
	}
	if custom == nil || custom.Type != vo.EventCustom || custom.EventName != vo.ProgramCardEventName || custom.Value == nil || custom.Value.ProgramId != "101" {
		t.Fatalf("CUSTOM program.card 帧不符: %+v", custom)
	}
}

// TestMessagesOf 验证历史问答成对注入、带创建时间时加时间前缀、无时间时不加前缀、节目卡片引用附于 assistant 消息后，且最后附本轮 Message
func TestMessagesOf(t *testing.T) {
	cases := []struct {
		name         string
		input        *vo.RunInput
		wantRoles    []schema.RoleType
		wantContents []string
	}{
		{
			name:         "无历史仅本轮提问",
			input:        &vo.RunInput{Message: "本轮提问"},
			wantRoles:    []schema.RoleType{schema.User},
			wantContents: []string{"本轮提问"},
		},
		{
			name: "历史带创建时间加前缀且成对保序",
			input: &vo.RunInput{
				History: []*vo.MessagePair{
					{User: "第一问", Assistant: "第一答", CreatedAt: "2026-03-01 10:00:00"},
					{User: "第二问", Assistant: "第二答", CreatedAt: "2026-03-01 10:05:00"},
				},
				Message: "本轮提问",
			},
			wantRoles: []schema.RoleType{schema.User, schema.Assistant, schema.User, schema.Assistant, schema.User},
			wantContents: []string{
				"[2026-03-01 10:00:00] 第一问", "第一答",
				"[2026-03-01 10:05:00] 第二问", "第二答",
				"本轮提问",
			},
		},
		{
			name: "历史无创建时间不加前缀",
			input: &vo.RunInput{
				History: []*vo.MessagePair{
					{User: "上一问", Assistant: "上一答"},
				},
				Message: "本轮提问",
			},
			wantRoles:    []schema.RoleType{schema.User, schema.Assistant, schema.User},
			wantContents: []string{"上一问", "上一答", "本轮提问"},
		},
		{
			name: "历史展示的节目引用紧凑行附于 assistant 消息后",
			input: &vo.RunInput{
				History: []*vo.MessagePair{
					{
						User: "推荐演出", Assistant: "介绍两场",
						CreatedAt: "2026-03-01 10:00:00",
						ProgramRefs: []*vo.ProgramRef{
							{ProgramId: "101", Title: "剧名A"},
							{ProgramId: "102", Title: "剧名B"},
						},
					},
					{User: "无卡提问", Assistant: "纯文本回答", ProgramRefs: []*vo.ProgramRef{}},
				},
				Message: "刚才那个多少钱",
			},
			wantRoles: []schema.RoleType{schema.User, schema.Assistant, schema.User, schema.Assistant, schema.User},
			wantContents: []string{
				"[2026-03-01 10:00:00] 推荐演出",
				"介绍两场\n本轮展示的节目卡片：[101] 剧名A、[102] 剧名B",
				"无卡提问", "纯文本回答",
				"刚才那个多少钱",
			},
		},
		{
			name: "节目引用跳过空项且全无效时不追加",
			input: &vo.RunInput{
				History: []*vo.MessagePair{
					{User: "上一问", Assistant: "上一答", ProgramRefs: []*vo.ProgramRef{nil, {ProgramId: "", Title: "无ID"}}},
				},
				Message: "本轮提问",
			},
			wantRoles:    []schema.RoleType{schema.User, schema.Assistant, schema.User},
			wantContents: []string{"上一问", "上一答", "本轮提问"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			messages := messagesOf(c.input)
			if len(messages) != len(c.wantRoles) {
				t.Fatalf("消息条数 = %d, 期望 %d", len(messages), len(c.wantRoles))
			}
			for i, message := range messages {
				if message.Role != c.wantRoles[i] || message.Content != c.wantContents[i] {
					t.Fatalf("第 %d 条消息不符: got role=%q content=%q, want role=%q content=%q",
						i, message.Role, message.Content, c.wantRoles[i], c.wantContents[i])
				}
			}
		})
	}
}

// TestRunnerConsumeModelOutputReasoning 覆盖流式与非流式分支下有/无思考增量的映射，验证思考不混入回答文本
func TestRunnerConsumeModelOutputReasoning(t *testing.T) {
	cases := []struct {
		name           string
		streaming      bool
		reasonings     []string
		contents       []string
		wantReasonings []string
		wantTextDeltas []string
		wantText       string
	}{
		{
			name:           "流式有思考增量与文本增量",
			streaming:      true,
			reasonings:     []string{"先分析", "再检索"},
			contents:       []string{"回答", "正文"},
			wantReasonings: []string{"先分析", "再检索"},
			wantTextDeltas: []string{"回答", "正文"},
			wantText:       "回答正文",
		},
		{
			name:           "流式无思考增量不发思考帧",
			streaming:      true,
			reasonings:     []string{"", ""},
			contents:       []string{"回答"},
			wantTextDeltas: []string{"回答"},
			wantText:       "回答",
		},
		{
			name:           "非流式有思考内容与回答内容",
			streaming:      false,
			reasonings:     []string{"思考全文"},
			contents:       []string{"最终回答"},
			wantReasonings: []string{"思考全文"},
			wantTextDeltas: []string{"最终回答"},
			wantText:       "最终回答",
		},
		{
			name:           "非流式无思考内容不发思考帧",
			streaming:      false,
			reasonings:     []string{""},
			contents:       []string{"最终回答"},
			wantTextDeltas: []string{"最终回答"},
			wantText:       "最终回答",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			emit := &runnerFakeEmitter{}
			mapper := newEventMapper(emit, "msg_fixed")
			var output *adk.MessageVariant
			if c.streaming {
				count := max(len(c.reasonings), len(c.contents))
				chunks := make([]*schema.Message, 0, count)
				for i := 0; i < count; i++ {
					chunk := &schema.Message{Role: schema.Assistant}
					if i < len(c.reasonings) {
						chunk.ReasoningContent = c.reasonings[i]
					}
					if i < len(c.contents) {
						chunk.Content = c.contents[i]
					}
					chunks = append(chunks, chunk)
				}
				output = &adk.MessageVariant{IsStreaming: true, MessageStream: schema.StreamReaderFromArray(chunks)}
			} else {
				output = &adk.MessageVariant{
					Message: &schema.Message{
						Role:             schema.Assistant,
						ReasoningContent: c.reasonings[0],
						Content:          c.contents[0],
					},
				}
			}

			runner := &EinoRunner{}
			if err := runner.consumeModelOutput(ctx, output, mapper); err != nil {
				t.Fatalf("消费模型输出失败: %v", err)
			}
			if err := mapper.Close(ctx); err != nil {
				t.Fatalf("收尾映射器失败: %v", err)
			}

			var reasoningDeltas, textDeltas []string
			for _, event := range emit.events() {
				switch ev := event.(type) {
				case *vo.ReasoningContent:
					if ev.Type != vo.EventReasoningContent {
						t.Fatalf("思考帧 type 不符: %q", ev.Type)
					}
					mapperAssertJSONKeys(t, ev, "type", "delta")
					reasoningDeltas = append(reasoningDeltas, ev.Delta)
				case *vo.TextMessageContent:
					textDeltas = append(textDeltas, ev.Delta)
				}
			}
			if !slices.Equal(reasoningDeltas, c.wantReasonings) {
				t.Fatalf("思考增量帧不符: got %v, want %v", reasoningDeltas, c.wantReasonings)
			}
			if !slices.Equal(textDeltas, c.wantTextDeltas) {
				t.Fatalf("文本增量帧不符: got %v, want %v", textDeltas, c.wantTextDeltas)
			}
			if mapper.Text() != c.wantText {
				t.Fatalf("mapper.Text() 不应包含思考内容: got %q, want %q", mapper.Text(), c.wantText)
			}
		})
	}
}
