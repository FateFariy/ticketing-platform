package vo

import "encoding/json"

// 执行轨迹条目 kind 与工具状态判别值
const (
	TraceKindReasoning = "reasoning" // 思考文本条目
	TraceKindTool      = "tool"      // 工具调用条目
	TraceStatusRunning = "running"   // 工具调用进行中
	TraceStatusDone    = "done"      // 工具调用已结束，不代表结果已到达
)

// ExecutionTraceItem 执行轨迹条目，按 kind 判别思考文本与工具调用，字段保留原文不截断、不摘要
type ExecutionTraceItem struct {
	Kind       string `json:"kind"`                 // reasoning 或 tool
	Text       string `json:"text,omitempty"`       // kind=reasoning 时的思考文本原文
	ToolCallId string `json:"toolCallId,omitempty"` // kind=tool 时的工具调用标识
	ToolName   string `json:"toolName,omitempty"`   // kind=tool 时的工具名
	Args       string `json:"args,omitempty"`       // kind=tool 时的入参原文
	Result     string `json:"result,omitempty"`     // kind=tool 时的结果原文
	Status     string `json:"status,omitempty"`     // kind=tool 时的状态：running 或 done
}

// MarshalJSON 按 kind 输出固定键集合，保证工具条目空字段也输出、思考条目不携带工具字段
func (i *ExecutionTraceItem) MarshalJSON() ([]byte, error) {
	if i.Kind == TraceKindTool {
		return json.Marshal(struct {
			Kind       string `json:"kind"`
			ToolCallId string `json:"toolCallId"`
			ToolName   string `json:"toolName"`
			Args       string `json:"args"`
			Result     string `json:"result"`
			Status     string `json:"status"`
		}{
			Kind:       i.Kind,
			ToolCallId: i.ToolCallId,
			ToolName:   i.ToolName,
			Args:       i.Args,
			Result:     i.Result,
			Status:     i.Status,
		})
	}
	return json.Marshal(struct {
		Kind string `json:"kind"`
		Text string `json:"text"`
	}{Kind: i.Kind, Text: i.Text})
}
