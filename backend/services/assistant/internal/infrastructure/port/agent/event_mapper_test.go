package agent

import (
	"context"
	"encoding/json"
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

// mapperAssertJSONKeys 断言事件序列化后的字段集合与协议约定完全一致
func mapperAssertJSONKeys(t *testing.T, event vo.Event, want ...string) {
	t.Helper()
	encoded, err := json.Marshal(event)
	if err != nil {
		t.Fatalf("序列化事件 %s 失败: %v", event.Name(), err)
	}
	fields := make(map[string]json.RawMessage)
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatalf("反序列化事件 %s 失败: %v", event.Name(), err)
	}
	if len(fields) != len(want) {
		t.Fatalf("事件 %s 字段集合不符，期望 %v，实际 JSON %s", event.Name(), want, encoded)
	}
	for _, key := range want {
		if _, ok := fields[key]; !ok {
			t.Fatalf("事件 %s 缺少字段 %s，实际 JSON %s", event.Name(), key, encoded)
		}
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
			if !ok || start.Type != vo.EventTextMessageStart || start.MessageId != messageId {
				t.Fatalf("START 帧字段不符，实际 %#v", starts[0])
			}
			mapperAssertJSONKeys(t, start, "type", "messageId")
			end, ok := ends[0].(*vo.TextMessageEnd)
			if !ok || end.Type != vo.EventTextMessageEnd || end.MessageId != messageId {
				t.Fatalf("END 帧字段不符，实际 %#v", ends[0])
			}
			mapperAssertJSONKeys(t, end, "type", "messageId")
			for _, frame := range frames {
				if id := mapperTextMessageId(frame); id != messageId {
					t.Fatalf("消息标识应固定为 %s，实际 %q", messageId, id)
				}
			}
			for _, frame := range emit.mapperFrames("TEXT_MESSAGE_CONTENT") {
				content, isContent := frame.(*vo.TextMessageContent)
				if !isContent || content.Type != vo.EventTextMessageContent || content.MessageId != messageId {
					t.Fatalf("CONTENT 帧字段不符，实际 %#v", frame)
				}
				mapperAssertJSONKeys(t, content, "type", "messageId", "delta")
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
	if !ok || start.Type != vo.EventToolCallStart || start.ToolCallId != toolCallId || start.ToolCallName != toolName {
		t.Fatalf("TOOL_CALL_START 字段不符，实际 %#v", emit.mapperFrames("TOOL_CALL_START")[0])
	}
	mapperAssertJSONKeys(t, start, "type", "toolCallId", "toolCallName")

	var args strings.Builder
	for _, frame := range emit.mapperFrames("TOOL_CALL_ARGS") {
		arg, isArgs := frame.(*vo.ToolCallArgs)
		if !isArgs || arg.Type != vo.EventToolCallArgs || arg.ToolCallId != toolCallId {
			t.Fatalf("TOOL_CALL_ARGS 字段不符，实际 %#v", frame)
		}
		mapperAssertJSONKeys(t, arg, "type", "toolCallId", "delta")
		args.WriteString(arg.Delta)
	}
	if args.String() != `{"city":"上海"}` {
		t.Fatalf("参数拼接不符，实际 %q", args.String())
	}

	end, ok := emit.mapperFrames("TOOL_CALL_END")[0].(*vo.ToolCallEnd)
	if !ok || end.Type != vo.EventToolCallEnd || end.ToolCallId != toolCallId {
		t.Fatalf("TOOL_CALL_END 字段不符，实际 %#v", emit.mapperFrames("TOOL_CALL_END")[0])
	}
	mapperAssertJSONKeys(t, end, "type", "toolCallId")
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

// TestMapperProgramCardMarker 覆盖节目卡标记跨增量状态机：普通文本、单标记、跨 chunk、前缀缓冲、非法/未闭合丢弃、超长冲刷与 19 位 ID
func TestMapperProgramCardMarker(t *testing.T) {
	const messageId = "msg-1"
	overlong := "[[card:" + strings.Repeat("1", 25)
	longProgramId := strings.Repeat("9", 19)
	cases := []struct {
		name       string
		deltas     []string
		wantText   string
		wantCards  []string
		wantNames  []string
		wantDeltas []string
	}{
		{
			name:       "普通文本无标记原样输出",
			deltas:     []string{"你好，我来帮你找演出。"},
			wantText:   "你好，我来帮你找演出。",
			wantNames:  []string{"TEXT_MESSAGE_START", "TEXT_MESSAGE_CONTENT", "TEXT_MESSAGE_END"},
			wantDeltas: []string{"你好，我来帮你找演出。"},
		},
		{
			name:       "单标记改写并剔除正文",
			deltas:     []string{"你好[[card:101]]世界"},
			wantText:   "你好世界",
			wantCards:  []string{"101"},
			wantNames:  []string{"TEXT_MESSAGE_START", "TEXT_MESSAGE_CONTENT", "CUSTOM", "TEXT_MESSAGE_CONTENT", "TEXT_MESSAGE_END"},
			wantDeltas: []string{"你好", "世界"},
		},
		{
			name:       "跨 chunk 拆分的前缀与标记",
			deltas:     []string{"你好[[ca", "rd:101]]世界"},
			wantText:   "你好世界",
			wantCards:  []string{"101"},
			wantNames:  []string{"TEXT_MESSAGE_START", "TEXT_MESSAGE_CONTENT", "CUSTOM", "TEXT_MESSAGE_CONTENT", "TEXT_MESSAGE_END"},
			wantDeltas: []string{"你好", "世界"},
		},
		{
			name:       "前缀中括号跨 chunk 缓冲",
			deltas:     []string{"a[", "[card:101]]b"},
			wantText:   "ab",
			wantCards:  []string{"101"},
			wantNames:  []string{"TEXT_MESSAGE_START", "TEXT_MESSAGE_CONTENT", "CUSTOM", "TEXT_MESSAGE_CONTENT", "TEXT_MESSAGE_END"},
			wantDeltas: []string{"a", "b"},
		},
		{
			name:       "多个标记保持顺序",
			deltas:     []string{"A[[card:1]]B[[card:22]]C"},
			wantText:   "ABC",
			wantCards:  []string{"1", "22"},
			wantNames:  []string{"TEXT_MESSAGE_START", "TEXT_MESSAGE_CONTENT", "CUSTOM", "TEXT_MESSAGE_CONTENT", "CUSTOM", "TEXT_MESSAGE_CONTENT", "TEXT_MESSAGE_END"},
			wantDeltas: []string{"A", "B", "C"},
		},
		{
			name:       "仅标记无正文不产生文本消息帧",
			deltas:     []string{"[[card:101]]"},
			wantText:   "",
			wantCards:  []string{"101"},
			wantNames:  []string{"CUSTOM"},
			wantDeltas: nil,
		},
		{
			name:       "非数字节目 ID 标记被丢弃",
			deltas:     []string{"前[[card:abc]]后"},
			wantText:   "前后",
			wantNames:  []string{"TEXT_MESSAGE_START", "TEXT_MESSAGE_CONTENT", "TEXT_MESSAGE_CONTENT", "TEXT_MESSAGE_END"},
			wantDeltas: []string{"前", "后"},
		},
		{
			name:       "超过 19 位节目 ID 标记被丢弃",
			deltas:     []string{"前[[card:12345678901234567890]]后"},
			wantText:   "前后",
			wantNames:  []string{"TEXT_MESSAGE_START", "TEXT_MESSAGE_CONTENT", "TEXT_MESSAGE_CONTENT", "TEXT_MESSAGE_END"},
			wantDeltas: []string{"前", "后"},
		},
		{
			name:       "未闭合标记收口丢弃",
			deltas:     []string{"前[[card:10"},
			wantText:   "前",
			wantNames:  []string{"TEXT_MESSAGE_START", "TEXT_MESSAGE_CONTENT", "TEXT_MESSAGE_END"},
			wantDeltas: []string{"前"},
		},
		{
			name:       "尾部前缀残片收口丢弃",
			deltas:     []string{"你好[[car"},
			wantText:   "你好",
			wantNames:  []string{"TEXT_MESSAGE_START", "TEXT_MESSAGE_CONTENT", "TEXT_MESSAGE_END"},
			wantDeltas: []string{"你好"},
		},
		{
			name:       "超过最大标记长度按普通文本冲刷",
			deltas:     []string{overlong},
			wantText:   overlong,
			wantNames:  []string{"TEXT_MESSAGE_START", "TEXT_MESSAGE_CONTENT", "TEXT_MESSAGE_END"},
			wantDeltas: []string{overlong},
		},
		{
			name:       "19 位节目 ID 合法",
			deltas:     []string{"[[card:" + longProgramId + "]]"},
			wantText:   "",
			wantCards:  []string{longProgramId},
			wantNames:  []string{"CUSTOM"},
			wantDeltas: nil,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			emit := &mapperFakeEmitter{}
			m := newEventMapper(emit, messageId)
			for _, delta := range c.deltas {
				mapperMustNoError(t, m.TextDelta(ctx, delta))
			}
			mapperMustNoError(t, m.Close(ctx))

			frames := emit.mapperAll()
			mapperAssertNames(t, frames, c.wantNames...)

			var cards []string
			var deltas []string
			for _, frame := range frames {
				switch ev := frame.(type) {
				case *vo.CustomProgramCard:
					if ev.Type != vo.EventCustom || ev.EventName != vo.ProgramCardEventName || ev.Value == nil {
						t.Fatalf("CUSTOM 帧字段不符: %#v", ev)
					}
					mapperAssertJSONKeys(t, ev, "type", "name", "value")
					cards = append(cards, ev.Value.ProgramId)
				case *vo.TextMessageContent:
					if ev.Type != vo.EventTextMessageContent || ev.MessageId != messageId {
						t.Fatalf("文本帧字段不符: %#v", ev)
					}
					deltas = append(deltas, ev.Delta)
				case *vo.TextMessageStart:
					if ev.Type != vo.EventTextMessageStart || ev.MessageId != messageId {
						t.Fatalf("START 帧字段不符: %#v", ev)
					}
					mapperAssertJSONKeys(t, ev, "type", "messageId")
				case *vo.TextMessageEnd:
					if ev.Type != vo.EventTextMessageEnd || ev.MessageId != messageId {
						t.Fatalf("END 帧字段不符: %#v", ev)
					}
					mapperAssertJSONKeys(t, ev, "type", "messageId")
				}
			}
			if !slices.Equal(cards, c.wantCards) {
				t.Fatalf("节目卡序列不符: got %v, want %v", cards, c.wantCards)
			}
			if !slices.Equal(deltas, c.wantDeltas) {
				t.Fatalf("文本增量序列不符: got %v, want %v", deltas, c.wantDeltas)
			}

			wantTextMsg := 0
			if slices.Contains(c.wantNames, vo.EventTextMessageStart) {
				wantTextMsg = 1
			}
			starts := emit.mapperFrames("TEXT_MESSAGE_START")
			ends := emit.mapperFrames("TEXT_MESSAGE_END")
			if len(starts) != wantTextMsg || len(ends) != wantTextMsg {
				t.Fatalf("一轮文本消息 START/END 应各 %d 次，实际 %d/%d", wantTextMsg, len(starts), len(ends))
			}
			for _, frame := range frames {
				if id := mapperTextMessageId(frame); id != "" && id != messageId {
					t.Fatalf("文本帧 messageId 应为本轮固定值 %s，实际 %q", messageId, id)
				}
			}
			if m.Text() != c.wantText {
				t.Fatalf("Text() = %q, 期望 %q（必须不含标记）", m.Text(), c.wantText)
			}
			if c.wantText != overlong && strings.Contains(m.Text(), "[[card:") {
				t.Fatalf("Text() 不应包含标记残片: %q", m.Text())
			}
		})
	}
}
