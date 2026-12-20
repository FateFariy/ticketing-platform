package agent

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools/memory"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// bridgeWaitTimeout 等待协程推进的期限，避免依赖固定 sleep 断言
const bridgeWaitTimeout = 5 * time.Second

// bridgeFakeEmitter 记录收到的帧，供按序断言
type bridgeFakeEmitter struct {
	mu     sync.Mutex
	frames []vo.Event
}

var _ adapter.Emitter = (*bridgeFakeEmitter)(nil)

// Emit 记录帧
func (f *bridgeFakeEmitter) Emit(_ context.Context, e vo.Event) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.frames = append(f.frames, e)
	return nil
}

// names 按接收顺序返回帧事件名快照
func (f *bridgeFakeEmitter) names() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	names := make([]string, 0, len(f.frames))
	for _, frame := range f.frames {
		names = append(names, frame.Name())
	}
	return names
}

// snapshot 返回帧切片副本
func (f *bridgeFakeEmitter) snapshot() []vo.Event {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.frames)
}

// bridgeProbeEmitter 在转发工具结果帧前发出尝试信号，用于确定性地观察帧序门的阻塞
type bridgeProbeEmitter struct {
	next      adapter.Emitter
	attempted chan struct{}
	once      sync.Once
}

var _ adapter.Emitter = (*bridgeProbeEmitter)(nil)

// Emit 首次转发 tool.result 时关闭信号 channel，再委托下游
func (p *bridgeProbeEmitter) Emit(ctx context.Context, e vo.Event) error {
	if _, ok := e.(*vo.ToolResult); ok {
		p.once.Do(func() { close(p.attempted) })
	}
	return p.next.Emit(ctx, e)
}

// bridgeFakeInput 桥接工具入参，验证模型 JSON 能被反序列化
type bridgeFakeInput struct {
	Q string `json:"q"`
}

// bridgeFakeOutput 桥接工具结果载荷类型占位
type bridgeFakeOutput struct {
	Text string `json:"text"`
}

// bridgeFakeTool 可配置成功/失败的领域工具
type bridgeFakeTool struct {
	name      string
	out       *tools.ToolOutput
	invokeErr error
	onStart   func()
	lastInput bridgeFakeInput
}

var _ tools.Tool[bridgeFakeInput, bridgeFakeOutput] = (*bridgeFakeTool)(nil)

// Name 返回工具名
func (t *bridgeFakeTool) Name() string { return t.name }

// Description 返回工具说明
func (t *bridgeFakeTool) Description() string { return "bridge 测试工具" }

// Invoke 记录入参后返回预置结果
func (t *bridgeFakeTool) Invoke(_ context.Context, in *bridgeFakeInput) (*tools.ToolOutput, error) {
	t.lastInput = *in
	if t.onStart != nil {
		t.onStart()
	}
	if t.invokeErr != nil {
		return nil, t.invokeErr
	}
	return t.out, nil
}

// TestBridgeToolInvoke 覆盖成功与工具失败两条降级路径
func TestBridgeToolInvoke(t *testing.T) {
	invokeErr := errors.New("检索节目失败")
	cases := []struct {
		name             string
		out              *tools.ToolOutput
		invokeErr        error
		wantModelView    string
		wantErrorContain string
	}{
		{
			name: "成功返回模型可见文本",
			out: &tools.ToolOutput{
				ModelView: `{"programCards":[]}`,
				Result:    &vo.SearchProgramsResult{ToolPayload: vo.ToolPayload{Tool: "search_program"}, ProgramCards: []*vo.ProgramCard{}},
			},
			wantModelView: `{"programCards":[]}`,
		},
		{
			name:             "工具错误降级为文本",
			invokeErr:        invokeErr,
			wantErrorContain: "检索节目失败",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			emit := &bridgeFakeEmitter{}
			fake := &bridgeFakeTool{name: "search_program", out: c.out, invokeErr: c.invokeErr}
			bridged, err := NewBridgeTool[bridgeFakeInput, bridgeFakeOutput](fake)
			if err != nil {
				t.Fatalf("构造桥接工具失败: %v", err)
			}

			ctx := adapter.WithEmitter(context.Background(), emit)
			text, err := bridged.InvokableRun(ctx, `{"q":"abc"}`)
			if err != nil {
				t.Fatalf("调用桥接工具失败: %v", err)
			}
			if fake.lastInput.Q != "abc" {
				t.Fatalf("入参反序列化不符: got %q, want %q", fake.lastInput.Q, "abc")
			}

			frames := emit.snapshot()
			if len(frames) != 1 {
				t.Fatalf("帧数量不符: got %d, want 1", len(frames))
			}
			result, ok := frames[0].(*vo.ToolResult)
			if !ok {
				t.Fatalf("帧类型不符: got %T, want *vo.ToolResult", frames[0])
			}
			if frames[0].Name() != "CUSTOM" {
				t.Fatalf("事件名不符: got %q, want %q", frames[0].Name(), "CUSTOM")
			}
			if result.EventName != toolResultEventName {
				t.Fatalf("tool.result 事件名不符: got %q, want %q", result.EventName, toolResultEventName)
			}
			if result.Value == nil || result.Value.ToolName() != "search_program" {
				t.Fatalf("帧内工具名不符: %+v", result.Value)
			}

			if c.invokeErr != nil {
				if !strings.HasPrefix(text, "[error] ") || !strings.Contains(text, c.wantErrorContain) {
					t.Fatalf("错误降级文本不符: got %q", text)
				}
				failure, ok := result.Value.(*vo.ToolFailure)
				if !ok {
					t.Fatalf("失败帧载荷类型不符: %T", result.Value)
				}
				if !strings.Contains(failure.Error, c.wantErrorContain) {
					t.Fatalf("帧内错误信息不符: got %q", failure.Error)
				}
				assertToolFailureShape(t, result.Value)
				return
			}
			success, ok := result.Value.(*vo.SearchProgramsResult)
			if !ok {
				t.Fatalf("成功帧载荷类型不符: %T", result.Value)
			}
			if success.ProgramCards == nil {
				t.Fatal("成功帧必须下发 programCards 而非 null")
			}
			if text != c.wantModelView {
				t.Fatalf("模型可见文本不符: got %q, want %q", text, c.wantModelView)
			}
		})
	}
}

// bridgeMemoryWriter 记忆工具替身：整调用失败用于验证桥接层错误降级
type bridgeMemoryWriter struct {
	err error
}

var _ memory.PreferenceWriter = (*bridgeMemoryWriter)(nil)

// Write 返回预置的整调用错误
func (w *bridgeMemoryWriter) Write(_ context.Context, _ int64, _ []*memory.PreferenceDraft) ([]*memory.PreferenceWriteResult, error) {
	return nil, w.err
}

// Forget 返回预置的整调用错误
func (w *bridgeMemoryWriter) Forget(_ context.Context, _ int64, _ []*memory.PreferenceDraft) ([]*memory.PreferenceForgetResult, error) {
	return nil, w.err
}

// TestBridgeMemoryToolWholeCallFailure 断言记忆工具整调用失败经桥接层降级为 [error] 文本与 ToolFailure 帧
func TestBridgeMemoryToolWholeCallFailure(t *testing.T) {
	wantErr := errors.New("读取用户偏好失败")
	tool := tools.NewRememberPreferenceTool(&bridgeMemoryWriter{err: wantErr})
	bridged, err := NewBridgeTool[tools.RememberPreferenceInput, tools.RememberPreferenceOutput](tool)
	if err != nil {
		t.Fatalf("构造桥接工具失败: %v", err)
	}

	emit := &bridgeFakeEmitter{}
	ctx := adapter.WithEmitter(context.Background(), emit)
	text, err := bridged.InvokableRun(ctx, `{"items":[{"slot":"genre_prefer","value":"悬疑"}]}`)
	if err != nil {
		t.Fatalf("调用桥接工具失败: %v", err)
	}
	if !strings.HasPrefix(text, "[error] ") || !strings.Contains(text, wantErr.Error()) {
		t.Fatalf("错误降级文本不符: got %q", text)
	}
	frames := emit.snapshot()
	if len(frames) != 1 {
		t.Fatalf("帧数量不符: got %d, want 1", len(frames))
	}
	result, ok := frames[0].(*vo.ToolResult)
	if !ok {
		t.Fatalf("帧类型不符: got %T, want *vo.ToolResult", frames[0])
	}
	failure, ok := result.Value.(*vo.ToolFailure)
	if !ok || !strings.Contains(failure.Error, wantErr.Error()) {
		t.Fatalf("失败帧载荷不符: %+v", result.Value)
	}
	assertToolFailureShape(t, result.Value)
}

// TestBridgeToolWithoutEmitter 验证 ctx 未携带发射口时跳过 tool.result 且不影响工具结果
func TestBridgeToolWithoutEmitter(t *testing.T) {
	fake := &bridgeFakeTool{
		name: "search_program",
		out: &tools.ToolOutput{
			ModelView: `{"programCards":[]}`,
			Result:    &vo.SearchProgramsResult{ToolPayload: vo.ToolPayload{Tool: "search_program"}},
		},
	}
	bridged, err := NewBridgeTool[bridgeFakeInput, bridgeFakeOutput](fake)
	if err != nil {
		t.Fatalf("构造桥接工具失败: %v", err)
	}

	text, err := bridged.InvokableRun(context.Background(), `{"q":"abc"}`)
	if err != nil {
		t.Fatalf("无发射口时调用桥接工具失败: %v", err)
	}
	if text != `{"programCards":[]}` {
		t.Fatalf("模型可见文本不符: got %q", text)
	}
}

// TestBridgeFrameGateOrder 覆盖 tool.result 必须晚于 TOOL_CALL_END
func TestBridgeFrameGateOrder(t *testing.T) {
	recorder := &bridgeFakeEmitter{}
	gate := newToolFrameGate(recorder)
	started := make(chan struct{})
	probe := &bridgeProbeEmitter{next: gate, attempted: make(chan struct{})}
	fake := &bridgeFakeTool{
		name: "search_program",
		out: &tools.ToolOutput{
			ModelView: `{"programCards":[]}`,
			Result:    &vo.SearchProgramsResult{ToolPayload: vo.ToolPayload{Tool: "search_program"}},
		},
		onStart: func() { close(started) },
	}
	bridged, err := NewBridgeTool[bridgeFakeInput, bridgeFakeOutput](fake)
	if err != nil {
		t.Fatalf("构造桥接工具失败: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), bridgeWaitTimeout)
	defer cancel()
	ctx = adapter.WithEmitter(ctx, probe)

	if err := gate.Emit(ctx, &vo.ToolCallStart{ToolCallId: "call-1", ToolName: "search_program"}); err != nil {
		t.Fatalf("发送 TOOL_CALL_START 失败: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		_, runErr := bridged.InvokableRun(ctx, `{"q":"abc"}`)
		done <- runErr
	}()

	select {
	case <-started:
	case <-time.After(bridgeWaitTimeout):
		t.Fatal("工具未在期限内开始执行")
	}
	select {
	case <-probe.attempted:
	case <-time.After(bridgeWaitTimeout):
		t.Fatal("工具结果帧未在期限内尝试下发")
	}
	if got := recorder.names(); !slices.Equal(got, []string{"TOOL_CALL_START"}) {
		t.Fatalf("工具结果早于 TOOL_CALL_END 下发: %v", got)
	}

	if err := gate.Emit(ctx, &vo.ToolCallEnd{ToolCallId: "call-1"}); err != nil {
		t.Fatalf("发送 TOOL_CALL_END 失败: %v", err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("调用桥接工具失败: %v", err)
		}
	case <-time.After(bridgeWaitTimeout):
		t.Fatal("工具未在期限内完成")
	}

	want := []string{"TOOL_CALL_START", "TOOL_CALL_END", "CUSTOM"}
	if got := recorder.names(); !slices.Equal(got, want) {
		t.Fatalf("帧顺序不符: got %v, want %v", got, want)
	}
	result, ok := recorder.snapshot()[2].(*vo.ToolResult)
	if !ok || result.Value == nil || result.Value.ToolName() != "search_program" {
		t.Fatalf("工具结果帧内容不符: %+v", recorder.snapshot()[2])
	}
}

// assertToolFailureShape 断言失败帧载荷只含 tool 与 error
func assertToolFailureShape(t *testing.T, value vo.ToolResultPayload) {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("序列化失败载荷失败: %v", err)
	}
	fields := make(map[string]json.RawMessage, 2)
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatalf("反序列化失败载荷失败: %v", err)
	}
	if len(fields) != 2 {
		t.Fatalf("失败载荷只允许携带 tool 与 error: %s", encoded)
	}
	if _, ok := fields["tool"]; !ok {
		t.Fatalf("失败载荷缺少 tool: %s", encoded)
	}
	if _, ok := fields["error"]; !ok {
		t.Fatalf("失败载荷缺少 error: %s", encoded)
	}
}

// TestBridgeFrameGateCancel 覆盖存在未结束调用时结果帧等待响应取消
func TestBridgeFrameGateCancel(t *testing.T) {
	recorder := &bridgeFakeEmitter{}
	gate := newToolFrameGate(recorder)
	if err := gate.Emit(context.Background(), &vo.ToolCallStart{ToolCallId: "call-1", ToolName: "search_program"}); err != nil {
		t.Fatalf("发送 TOOL_CALL_START 失败: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := gate.Emit(ctx, &vo.ToolResult{
		EventName: toolResultEventName,
		Value:     &vo.SearchProgramsResult{ToolPayload: vo.ToolPayload{Tool: "search_program"}},
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("错误不符: got %v, want %v", err, context.Canceled)
	}
	if got := recorder.names(); !slices.Equal(got, []string{"TOOL_CALL_START"}) {
		t.Fatalf("取消后不应转发结果帧: %v", got)
	}
}

// TestBridgeToolInfo 覆盖构造期生成并缓存的 eino 工具元信息
func TestBridgeToolInfo(t *testing.T) {
	fake := &bridgeFakeTool{name: "search_program"}
	bridged, err := NewBridgeTool[bridgeFakeInput, bridgeFakeOutput](fake)
	if err != nil {
		t.Fatalf("构造桥接工具失败: %v", err)
	}

	first, err := bridged.Info(context.Background())
	if err != nil {
		t.Fatalf("读取工具元信息失败: %v", err)
	}
	if first == nil {
		t.Fatal("工具元信息不能为空")
	}
	if first.Name != "search_program" || first.Desc != "bridge 测试工具" {
		t.Fatalf("工具元信息不符: %+v", first)
	}
	if first.ParamsOneOf == nil {
		t.Fatal("工具入参 schema 不能为空")
	}
	sc, err := first.ParamsOneOf.ToJSONSchema()
	if err != nil {
		t.Fatalf("转换工具入参 schema 失败: %v", err)
	}
	if sc == nil || sc.Properties == nil {
		t.Fatal("工具入参 schema 缺少属性表")
	}
	if _, ok := sc.Properties.Get("q"); !ok {
		t.Fatal("工具入参 schema 缺少 q 字段")
	}

	second, err := bridged.Info(context.Background())
	if err != nil {
		t.Fatalf("再次读取工具元信息失败: %v", err)
	}
	if second != first {
		t.Fatal("Info 应返回构造期缓存的同一份元信息")
	}
}

// assertBridgeArgsRejected 断言参数解析失败上抛错误，且不调用工具、不下发帧
func assertBridgeArgsRejected(t *testing.T, args string) {
	t.Helper()

	emit := &bridgeFakeEmitter{}
	invoked := false
	fake := &bridgeFakeTool{
		name: "search_program",
		out: &tools.ToolOutput{
			ModelView: `{"programCards":[]}`,
			Result:    &vo.SearchProgramsResult{ToolPayload: vo.ToolPayload{Tool: "search_program"}},
		},
		onStart: func() { invoked = true },
	}
	bridged, err := NewBridgeTool[bridgeFakeInput, bridgeFakeOutput](fake)
	if err != nil {
		t.Fatalf("构造桥接工具失败: %v", err)
	}

	ctx := adapter.WithEmitter(context.Background(), emit)
	if _, err := bridged.InvokableRun(ctx, args); err == nil {
		t.Fatal("参数解析失败应上抛错误")
	} else if !strings.Contains(err.Error(), "search_program") {
		t.Fatalf("错误信息应带工具名: %v", err)
	}
	if invoked {
		t.Fatal("参数解析失败不应调用领域工具")
	}
	if got := len(emit.snapshot()); got != 0 {
		t.Fatalf("参数解析失败不应下发帧: got %d", got)
	}
}

// TestBridgeToolInvalidJSON 覆盖非法 JSON 入参
func TestBridgeToolInvalidJSON(t *testing.T) {
	assertBridgeArgsRejected(t, `{"q":`)
}

// TestBridgeToolEmptyArgs 覆盖空参数串仍按解析失败处理
func TestBridgeToolEmptyArgs(t *testing.T) {
	assertBridgeArgsRejected(t, "")
}
