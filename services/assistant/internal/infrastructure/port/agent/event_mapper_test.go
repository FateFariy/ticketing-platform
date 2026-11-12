package agent

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/cloudwego/eino/schema"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// mapperFakeEmitter 线程安全地按序记录发出的帧
type mapperFakeEmitter struct {
	mu     sync.Mutex
	events []vo.Event
}

var _ adapter.Emitter = (*mapperFakeEmitter)(nil)

// Emit 记录一帧
func (f *mapperFakeEmitter) Emit(_ context.Context, e vo.Event) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, e)
	return nil
}

// mapperAll 返回已记录帧的副本，保持发送顺序
func (f *mapperFakeEmitter) mapperAll() []vo.Event {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.events)
}

// mapperFrames 按事件名返回帧序列的副本，保持发送顺序
func (f *mapperFakeEmitter) mapperFrames(name string) []vo.Event {
	f.mu.Lock()
	defer f.mu.Unlock()
	frames := make([]vo.Event, 0, len(f.events))
	for _, e := range f.events {
		if e.Name() == name {
			frames = append(frames, e)
		}
	}
	return frames
}

// mapperAssertNames 断言帧事件名序列与期望完全一致
func mapperAssertNames(t *testing.T, frames []vo.Event, want ...string) {
	t.Helper()
	got := make([]string, 0, len(frames))
	for _, frame := range frames {
		got = append(got, frame.Name())
	}
	if !slices.Equal(got, want) {
		t.Fatalf("帧序列不符，期望 %v，实际 %v", want, got)
	}
}

// mapperMustNoError 断言调用无错误
func mapperMustNoError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("期望无错误，实际 %v", err)
	}
}

// mapperTextMessageId 取文本类帧的消息标识，非文本帧返回空串
func mapperTextMessageId(e vo.Event) string {
	switch frame := e.(type) {
	case *vo.TextMessageStart:
		return frame.MessageId
	case *vo.TextMessageContent:
		return frame.MessageId
	case *vo.TextMessageEnd:
		return frame.MessageId
	}
	return ""
}

// TestMapperTextLifecycle 覆盖一轮文本消息的 START/CONTENT/END 帧序、messageId 固定与增量拼接
func TestMapperTextLifecycle(t *testing.T) {
	const messageId = "msg-1"

	cases := []struct {
		name   string
		deltas []string
		want   string
	}{
		{name: "多段文本增量", deltas: []string{"你好", "，", "请帮我查票"}, want: "你好，请帮我查票"},
		{name: "空增量被忽略", deltas: []string{"", "前后", ""}, want: "前后"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			emit := &mapperFakeEmitter{}
			m := newEventMapper(emit, messageId)

			wantNames := []string{"TEXT_MESSAGE_START"}
			for _, delta := range c.deltas {
				if delta == "" {
					continue
				}
				wantNames = append(wantNames, "TEXT_MESSAGE_CONTENT")
			}
			wantNames = append(wantNames, "TEXT_MESSAGE_END")

			for _, delta := range c.deltas {
				mapperMustNoError(t, m.TextDelta(ctx, delta))
			}
			mapperMustNoError(t, m.Close(ctx))

			frames := emit.mapperAll()
			mapperAssertNames(t, frames, wantNames...)

			starts := emit.mapperFrames("TEXT_MESSAGE_START")
			ends := emit.mapperFrames("TEXT_MESSAGE_END")
			if len(starts) != 1 || len(ends) != 1 {
				t.Fatalf("START/END 应各只一次，实际 %d/%d", len(starts), len(ends))
			}
			start, ok := starts[0].(*vo.TextMessageStart)
			if !ok || start.Role != assistantMessageRole {
				t.Fatalf("START 帧角色不符，实际 %#v", starts[0])
			}
			for _, frame := range frames {
				if id := mapperTextMessageId(frame); id != messageId {
					t.Fatalf("消息标识应固定为 %s，实际 %q", messageId, id)
				}
			}
			if m.Text() != c.want {
				t.Fatalf("文本拼接不符，期望 %q，实际 %q", c.want, m.Text())
			}
		})
	}
}

// TestMapperToolCallStream 覆盖同一索引的工具调用增量帧序与字段完整性
func TestMapperToolCallStream(t *testing.T) {
	const (
		messageId  = "msg-1"
		toolCallId = "call_abc"
		toolName   = "search_programs"
	)
	ctx := context.Background()
	emit := &mapperFakeEmitter{}
	m := newEventMapper(emit, messageId)
	index := 0

	chunks := []*schema.ToolCall{
		{
			Index:    &index,
			ID:       toolCallId,
			Type:     "function",
			Function: schema.FunctionCall{Name: toolName, Arguments: `{"city":`},
		},
		{
			Index:    &index,
			Function: schema.FunctionCall{Arguments: `"上海"}`},
		},
	}
	for _, chunk := range chunks {
		mapperMustNoError(t, m.ToolCallDelta(ctx, chunk))
	}
	mapperMustNoError(t, m.FinishStep(ctx))

	mapperAssertNames(t, emit.mapperAll(), "TOOL_CALL_START", "TOOL_CALL_ARGS", "TOOL_CALL_ARGS", "TOOL_CALL_END")

	start, ok := emit.mapperFrames("TOOL_CALL_START")[0].(*vo.ToolCallStart)
	if !ok || start.ToolCallId != toolCallId || start.ToolName != toolName {
		t.Fatalf("TOOL_CALL_START 字段不符，实际 %#v", emit.mapperFrames("TOOL_CALL_START")[0])
	}

	var args strings.Builder
	for _, frame := range emit.mapperFrames("TOOL_CALL_ARGS") {
		arg, ok := frame.(*vo.ToolCallArgs)
		if !ok || arg.ToolCallId != toolCallId {
			t.Fatalf("TOOL_CALL_ARGS 字段不符，实际 %#v", frame)
		}
		args.WriteString(arg.Delta)
	}
	if args.String() != `{"city":"上海"}` {
		t.Fatalf("参数拼接不符，实际 %q", args.String())
	}

	end, ok := emit.mapperFrames("TOOL_CALL_END")[0].(*vo.ToolCallEnd)
	if !ok || end.ToolCallId != toolCallId {
		t.Fatalf("TOOL_CALL_END 字段不符，实际 %#v", emit.mapperFrames("TOOL_CALL_END")[0])
	}
}

// TestMapperTextAcrossSteps 覆盖跨步文本汇入同一条消息、工具帧夹在两段文本之间
func TestMapperTextAcrossSteps(t *testing.T) {
	const (
		messageId  = "msg-1"
		toolCallId = "call_1"
	)
	ctx := context.Background()
	emit := &mapperFakeEmitter{}
	m := newEventMapper(emit, messageId)
	index := 0

	mapperMustNoError(t, m.TextDelta(ctx, "前"))
	mapperMustNoError(t, m.ToolCallDelta(ctx, &schema.ToolCall{
		Index:    &index,
		ID:       toolCallId,
		Type:     "function",
		Function: schema.FunctionCall{Name: "query_remain", Arguments: `{"programId":1}`},
	}))
	mapperMustNoError(t, m.FinishStep(ctx))
	mapperMustNoError(t, m.TextDelta(ctx, "后"))
	mapperMustNoError(t, m.Close(ctx))

	mapperAssertNames(t, emit.mapperAll(),
		"TEXT_MESSAGE_START",
		"TEXT_MESSAGE_CONTENT",
		"TOOL_CALL_START",
		"TOOL_CALL_ARGS",
		"TOOL_CALL_END",
		"TEXT_MESSAGE_CONTENT",
		"TEXT_MESSAGE_END",
	)

	starts := emit.mapperFrames("TEXT_MESSAGE_START")
	ends := emit.mapperFrames("TEXT_MESSAGE_END")
	if len(starts) != 1 || len(ends) != 1 {
		t.Fatalf("一轮只应有一条文本消息，START/END 实际 %d/%d", len(starts), len(ends))
	}

	var text strings.Builder
	for _, frame := range emit.mapperFrames("TEXT_MESSAGE_CONTENT") {
		content, ok := frame.(*vo.TextMessageContent)
		if !ok || content.MessageId != messageId {
			t.Fatalf("文本增量帧字段不符，实际 %#v", frame)
		}
		text.WriteString(content.Delta)
	}
	if text.String() != "前后" {
		t.Fatalf("文本拼接不符，实际 %q", text.String())
	}
	if m.Text() != "前后" {
		t.Fatalf("Text() 不符，实际 %q", m.Text())
	}
}
