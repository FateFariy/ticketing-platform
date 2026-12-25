package run

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// traceJSONKeys 返回轨迹条目序列化后的字段集合
func traceJSONKeys(t *testing.T, item *vo.ExecutionTraceItem) []string {
	t.Helper()
	encoded, err := json.Marshal(item)
	if err != nil {
		t.Fatalf("序列化轨迹条目失败: %v", err)
	}
	fields := make(map[string]json.RawMessage)
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatalf("反序列化轨迹条目失败: %v", err)
	}
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

// TestTextCollectorTrace 覆盖连续思考合并、参数 delta 累加、多工具并发结果按 toolCallId 关联与回答文本隔离
func TestTextCollectorTrace(t *testing.T) {
	const resultA = `{"tool":"search_programs","programCards":[{"programId":"101","title":"甲"}]}`
	const resultB = `{"tool":"get_program_detail","detail":"详情原文"}`
	events := []vo.Event{
		vo.NewReasoningContent("先理解"),
		vo.NewReasoningContent("用户意图"),
		vo.NewToolCallStart("call-a", "search_programs"),
		vo.NewToolCallArgs("call-a", `{"city":"`),
		vo.NewToolCallArgs("call-a", `上海"}`),
		vo.NewToolCallEnd("call-a"),
		vo.NewToolCallStart("call-b", "get_program_detail"),
		vo.NewToolCallArgs("call-b", `{"programId":1}`),
		vo.NewToolCallEnd("call-b"),
		vo.NewReasoningContent("再看详情"),
		vo.NewTextMessageContent("m1", "最终回答"),
		// 结果帧晚于全部 TOOL_CALL_END 且乱序到达，必须按 toolCallId 关联
		vo.NewToolCallResult("call-b", resultB),
		vo.NewToolCallResult("call-a", resultA),
		vo.NewReasoningContent("并继续思考"),
	}

	collector := &textCollector{sink: &frameRecorder{}}
	for _, ev := range events {
		if err := collector.Emit(context.Background(), ev); err != nil {
			t.Fatalf("采集事件 %s 失败: %v", ev.Name(), err)
		}
	}

	want := []*vo.ExecutionTraceItem{
		{Kind: vo.TraceKindReasoning, Text: "先理解用户意图"},
		{Kind: vo.TraceKindTool, ToolCallId: "call-a", ToolName: "search_programs", Args: `{"city":"上海"}`, Result: resultA, Status: vo.TraceStatusDone},
		{Kind: vo.TraceKindTool, ToolCallId: "call-b", ToolName: "get_program_detail", Args: `{"programId":1}`, Result: resultB, Status: vo.TraceStatusDone},
		{Kind: vo.TraceKindReasoning, Text: "再看详情并继续思考"},
	}
	got := collector.Trace()
	if len(got) != len(want) {
		t.Fatalf("轨迹条目数不符: got %d, want %d, trace=%+v", len(got), len(want), got)
	}
	for i, expected := range want {
		if *got[i] != *expected {
			t.Fatalf("第 %d 条轨迹不符: got %+v, want %+v", i, *got[i], *expected)
		}
	}
	if keys := traceJSONKeys(t, got[0]); !slices.Equal(keys, []string{"kind", "text"}) {
		t.Fatalf("思考条目键集合不符: %v", keys)
	}
	if keys := traceJSONKeys(t, got[1]); !slices.Equal(keys, []string{"args", "kind", "result", "status", "toolCallId", "toolName"}) {
		t.Fatalf("工具条目键集合不符: %v", keys)
	}
	if text := collector.Text(); text != "最终回答" {
		t.Fatalf("回答文本不应包含思考内容: got %q, want %q", text, "最终回答")
	}
	if cards := collector.Cards(); len(cards) != 1 || cards[0].ProgramId != 101 {
		t.Fatalf("节目卡旁路采集不应受轨迹影响: %+v", cards)
	}
}

// TestTextCollectorTraceEmpty 无轨迹事件时返回非 nil 空切片，序列化为 []
func TestTextCollectorTraceEmpty(t *testing.T) {
	collector := &textCollector{sink: &frameRecorder{}}
	trace := collector.Trace()
	if trace == nil || len(trace) != 0 {
		t.Fatalf("空轨迹应返回非 nil 空切片，实际 %+v", trace)
	}
	encoded, err := json.Marshal(trace)
	if err != nil {
		t.Fatalf("序列化空轨迹失败: %v", err)
	}
	if string(encoded) != "[]" {
		t.Fatalf("空轨迹应序列化为 []，实际 %s", encoded)
	}
}
