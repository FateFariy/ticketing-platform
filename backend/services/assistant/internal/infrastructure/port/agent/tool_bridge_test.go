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

	"github.com/cloudwego/eino/compose"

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

// Emit 首次转发 TOOL_CALL_RESULT 时关闭信号 channel，再委托下游
func (p *bridgeProbeEmitter) Emit(ctx context.Context, e vo.Event) error {
	if _, ok := e.(*vo.ToolCallResult); ok {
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

// bridgeSuccessOutput 构造检索工具成功结果，节目卡归一为空数组
func bridgeSuccessOutput(toolName string) *tools.ToolOutput {
	return &tools.ToolOutput{
		ModelView: `{"programCards":[]}`,
		Result: &vo.SearchProgramsResult{
			ToolPayload:  vo.ToolPayload{Tool: toolName},
			ProgramCards: []*vo.ProgramCard{},
		},
	}
}

// bridgeFailureContent 失败载荷固定结构：只允许 tool 与 error 两个字段
type bridgeFailureContent struct {
	Tool  string `json:"tool"`
	Error string `json:"error"`
}

// bridgeDecodeFailure 严格反序列化失败载荷并断言只含 tool 与 error
func bridgeDecodeFailure(t *testing.T, content string) bridgeFailureContent {
	t.Helper()
	decoder := json.NewDecoder(strings.NewReader(content))
	decoder.DisallowUnknownFields()
	var failure bridgeFailureContent
	if err := decoder.Decode(&failure); err != nil {
		t.Fatalf("失败载荷只允许 tool 与 error: %v, content=%q", err, content)
	}
	if failure.Tool == "" || failure.Error == "" {
		t.Fatalf("失败载荷缺少 tool 或 error: %q", content)
	}
	return failure
}

// bridgeAssertResultFrame 断言工具结果帧类型、事件名与 toolCallId 取值
func bridgeAssertResultFrame(t *testing.T, frame vo.Event, ctx context.Context) *vo.ToolCallResult {
	t.Helper()
	result, ok := frame.(*vo.ToolCallResult)
	if !ok {
		t.Fatalf("帧类型不符: got %T, want *vo.ToolCallResult", frame)
	}
	if frame.Name() != vo.EventToolCallResult {
		t.Fatalf("事件名不符: got %q, want %q", frame.Name(), vo.EventToolCallResult)
	}
	if result.Type != vo.EventToolCallResult {
		t.Fatalf("type 判别字段不符: %q", result.Type)
	}
	if result.ToolCallId != compose.GetToolCallID(ctx) {
		t.Fatalf("toolCallId 必须取自 eino 工具上下文: got %q, want %q", result.ToolCallId, compose.GetToolCallID(ctx))
	}
	return result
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
			name:          "成功返回模型可见文本",
			out:           bridgeSuccessOutput("search_program"),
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
			result := bridgeAssertResultFrame(t, frames[0], ctx)
			if !json.Valid([]byte(result.Content)) {
				t.Fatalf("TOOL_CALL_RESULT.content 应为合法 JSON 字符串: %q", result.Content)
			}

			if c.invokeErr != nil {
				if !strings.HasPrefix(text, "[error] ") || !strings.Contains(text, c.wantErrorContain) {
					t.Fatalf("错误降级文本不符: got %q", text)
				}
				failure := bridgeDecodeFailure(t, result.Content)
				if failure.Tool != "search_program" || !strings.Contains(failure.Error, c.wantErrorContain) {
					t.Fatalf("失败载荷字段不符: %+v", failure)
				}
				return
			}
			if text != c.wantModelView {
				t.Fatalf("模型可见文本不符: got %q, want %q", text, c.wantModelView)
			}
			var success vo.SearchProgramsResult
			if err := json.Unmarshal([]byte(result.Content), &success); err != nil {
				t.Fatalf("成功载荷反序列化失败: %v, content=%q", err, result.Content)
			}
			if success.ToolName() != "search_program" {
				t.Fatalf("成功载荷 tool 字段不符: %q", success.ToolName())
			}
			if success.ProgramCards == nil {
				t.Fatal("成功帧必须下发 programCards 而非 null")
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

// TestBridgeMemoryToolWholeCallFailure 断言记忆工具整调用失败经桥接层降级为 [error] 文本与失败载荷帧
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
	result := bridgeAssertResultFrame(t, frames[0], ctx)
	failure := bridgeDecodeFailure(t, result.Content)
	wantTool := tool.Name()
	if failure.Tool != wantTool || !strings.Contains(failure.Error, wantErr.Error()) {
		t.Fatalf("失败载荷字段不符: got %+v, want tool=%s", failure, wantTool)
	}
}

// TestBridgeToolWithoutEmitter 验证 ctx 未携带发射口时跳过 TOOL_CALL_RESULT 且不影响工具结果
func TestBridgeToolWithoutEmitter(t *testing.T) {
	fake := &bridgeFakeTool{
		name: "search_program",
		out:  bridgeSuccessOutput("search_program"),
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

// TestBridgeToolCancelledNoFrame 验证取消时不上抛工具错误降级文本、不发 TOOL_CALL_RESULT 帧
func TestBridgeToolCancelledNoFrame(t *testing.T) {
	cases := []struct {
		name           string
		cancelBefore   bool
		cancelInInvoke bool
		invokeErr      error
	}{
		{name: "调用前已取消且工具成功", cancelBefore: true},
		{name: "调用中取消且工具成功", cancelInInvoke: true},
		{name: "调用中取消且工具返回错误", cancelInInvoke: true, invokeErr: errors.New("检索节目失败")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if c.cancelBefore {
				cancel()
			}

			emit := &bridgeFakeEmitter{}
			fake := &bridgeFakeTool{
				name:      "search_program",
				out:       bridgeSuccessOutput("search_program"),
				invokeErr: c.invokeErr,
			}
			if c.cancelInInvoke {
				fake.onStart = cancel
			}
			bridged, err := NewBridgeTool[bridgeFakeInput, bridgeFakeOutput](fake)
			if err != nil {
				t.Fatalf("构造桥接工具失败: %v", err)
			}

			ctx = adapter.WithEmitter(ctx, emit)
			text, err := bridged.InvokableRun(ctx, `{"q":"abc"}`)
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("取消错误不符: got %v, want %v", err, context.Canceled)
			}
			if text != "" {
				t.Fatalf("取消不应返回模型可见文本: %q", text)
			}
			if got := len(emit.snapshot()); got != 0 {
				t.Fatalf("取消不应下发 TOOL_CALL_RESULT: got %d, frames=%v", got, emit.names())
			}
		})
	}
}

// TestBridgeFrameGateOrder 覆盖 TOOL_CALL_RESULT 必须晚于 TOOL_CALL_END
func TestBridgeFrameGateOrder(t *testing.T) {
	recorder := &bridgeFakeEmitter{}
	gate := newToolFrameGate(recorder)
	started := make(chan struct{})
	probe := &bridgeProbeEmitter{next: gate, attempted: make(chan struct{})}
	fake := &bridgeFakeTool{
		name:    "search_program",
		out:     bridgeSuccessOutput("search_program"),
		onStart: func() { close(started) },
	}
	bridged, err := NewBridgeTool[bridgeFakeInput, bridgeFakeOutput](fake)
	if err != nil {
		t.Fatalf("构造桥接工具失败: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), bridgeWaitTimeout)
	defer cancel()
	ctx = adapter.WithEmitter(ctx, probe)

	if err := gate.Emit(ctx, vo.NewToolCallStart("call-1", "search_program")); err != nil {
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

	if err := gate.Emit(ctx, vo.NewToolCallEnd("call-1")); err != nil {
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

	want := []string{"TOOL_CALL_START", "TOOL_CALL_END", "TOOL_CALL_RESULT"}
	if got := recorder.names(); !slices.Equal(got, want) {
		t.Fatalf("帧顺序不符: got %v, want %v", got, want)
	}
	result := bridgeAssertResultFrame(t, recorder.snapshot()[2], ctx)
	var success vo.SearchProgramsResult
	if err := json.Unmarshal([]byte(result.Content), &success); err != nil {
		t.Fatalf("工具结果帧载荷反序列化失败: %v, content=%q", err, result.Content)
	}
	if success.ToolName() != "search_program" {
		t.Fatalf("工具结果帧内容不符: %+v", success)
	}
}

// TestBridgeFrameGateConcurrentCalls 验证多工具并发时所有结果帧都在全部 TOOL_CALL_END 之后且互不交错
func TestBridgeFrameGateConcurrentCalls(t *testing.T) {
	recorder := &bridgeFakeEmitter{}
	gate := newToolFrameGate(recorder)
	ctx, cancel := context.WithTimeout(context.Background(), bridgeWaitTimeout)
	defer cancel()

	if err := gate.Emit(ctx, vo.NewToolCallStart("call-a", "tool_a")); err != nil {
		t.Fatalf("发送 TOOL_CALL_START 失败: %v", err)
	}
	if err := gate.Emit(ctx, vo.NewToolCallStart("call-b", "tool_b")); err != nil {
		t.Fatalf("发送 TOOL_CALL_START 失败: %v", err)
	}

	probes := []*bridgeProbeEmitter{
		{next: gate, attempted: make(chan struct{})},
		{next: gate, attempted: make(chan struct{})},
	}
	names := []string{"tool_a", "tool_b"}
	done := make([]chan error, 0, len(names))
	for i, toolName := range names {
		fake := &bridgeFakeTool{name: toolName, out: bridgeSuccessOutput(toolName)}
		bridged, err := NewBridgeTool[bridgeFakeInput, bridgeFakeOutput](fake)
		if err != nil {
			t.Fatalf("构造桥接工具 %s 失败: %v", toolName, err)
		}
		toolCtx := adapter.WithEmitter(ctx, probes[i])
		ch := make(chan error, 1)
		done = append(done, ch)
		go func() {
			_, runErr := bridged.InvokableRun(toolCtx, `{"q":"abc"}`)
			ch <- runErr
		}()
	}
	for i, probe := range probes {
		select {
		case <-probe.attempted:
		case <-time.After(bridgeWaitTimeout):
			t.Fatalf("第 %d 个工具结果帧未在期限内尝试下发", i)
		}
	}
	if got := recorder.names(); !slices.Equal(got, []string{"TOOL_CALL_START", "TOOL_CALL_START"}) {
		t.Fatalf("存在未结束调用时不应下发结果帧: %v", got)
	}

	if err := gate.Emit(ctx, vo.NewToolCallEnd("call-a")); err != nil {
		t.Fatalf("发送 TOOL_CALL_END 失败: %v", err)
	}
	if got := recorder.names(); !slices.Equal(got, []string{"TOOL_CALL_START", "TOOL_CALL_START", "TOOL_CALL_END"}) {
		t.Fatalf("仍有未结束调用时不应下发结果帧: %v", got)
	}
	if err := gate.Emit(ctx, vo.NewToolCallEnd("call-b")); err != nil {
		t.Fatalf("发送 TOOL_CALL_END 失败: %v", err)
	}
	for i, ch := range done {
		select {
		case err := <-ch:
			if err != nil {
				t.Fatalf("第 %d 个工具调用失败: %v", i, err)
			}
		case <-time.After(bridgeWaitTimeout):
			t.Fatalf("第 %d 个工具未在期限内完成", i)
		}
	}

	got := recorder.names()
	wantPrefix := []string{"TOOL_CALL_START", "TOOL_CALL_START", "TOOL_CALL_END", "TOOL_CALL_END"}
	if len(got) != len(wantPrefix)+len(names) || !slices.Equal(got[:len(wantPrefix)], wantPrefix) {
		t.Fatalf("帧顺序不符: got %v, want 前 %v 后接 %d 个结果帧", got, wantPrefix, len(names))
	}
	toolsSeen := make(map[string]struct{}, len(names))
	for i := len(wantPrefix); i < len(got); i++ {
		if got[i] != "TOOL_CALL_RESULT" {
			t.Fatalf("结果帧之后只允许其余结果帧，实际帧序: %v", got)
		}
		result, ok := recorder.snapshot()[i].(*vo.ToolCallResult)
		if !ok {
			t.Fatalf("帧类型不符: got %T, want *vo.ToolCallResult", recorder.snapshot()[i])
		}
		var success vo.SearchProgramsResult
		if err := json.Unmarshal([]byte(result.Content), &success); err != nil {
			t.Fatalf("工具结果载荷反序列化失败: %v, content=%q", err, result.Content)
		}
		toolsSeen[success.ToolName()] = struct{}{}
	}
	for _, toolName := range names {
		if _, ok := toolsSeen[toolName]; !ok {
			t.Fatalf("缺少工具 %s 的结果帧，实际: %v", toolName, toolsSeen)
		}
	}
}

// TestBridgeFrameGateCancel 覆盖存在未结束调用时结果帧等待响应取消
func TestBridgeFrameGateCancel(t *testing.T) {
	recorder := &bridgeFakeEmitter{}
	gate := newToolFrameGate(recorder)
	if err := gate.Emit(context.Background(), vo.NewToolCallStart("call-1", "search_program")); err != nil {
		t.Fatalf("发送 TOOL_CALL_START 失败: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := gate.Emit(ctx, vo.NewToolCallResult("call-1", `{"tool":"search_program"}`))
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
		name:    "search_program",
		out:     bridgeSuccessOutput("search_program"),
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
