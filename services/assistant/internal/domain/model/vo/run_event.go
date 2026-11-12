// Package vo 定义 assistant 领域值对象：按轮事件、模型入参与工具结果视图
package vo

import (
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
)

// Event 按轮事件：实现者以 Name 暴露 SSE 事件名
type Event interface {
	// Name 返回 SSE 帧的事件名
	Name() string
}

// RunStarted 轮次开始，携带本次运行与会话标识
type RunStarted struct {
	RunId          string `json:"runId"`
	ConversationId string `json:"conversationId"`
}

// Name 返回事件名 RUN_STARTED
func (*RunStarted) Name() string { return "RUN_STARTED" }

// StateSnapshot 全量状态快照，前端据此覆盖本地视图
type StateSnapshot struct {
	Status       enum.RunStatus `json:"status"`
	ProgramCards []*ProgramCard `json:"programCards"`
	MissingSlots []enum.Slot    `json:"missingSlots"`
}

// Name 返回事件名 STATE_SNAPSHOT
func (*StateSnapshot) Name() string { return "STATE_SNAPSHOT" }

// TextMessageStart 文本消息开始
type TextMessageStart struct {
	MessageId string `json:"messageId"`
	Role      string `json:"role"`
}

// Name 返回事件名 TEXT_MESSAGE_START
func (*TextMessageStart) Name() string { return "TEXT_MESSAGE_START" }

// TextMessageContent 文本增量片段
type TextMessageContent struct {
	MessageId string `json:"messageId"`
	Delta     string `json:"delta"`
}

// Name 返回事件名 TEXT_MESSAGE_CONTENT
func (*TextMessageContent) Name() string { return "TEXT_MESSAGE_CONTENT" }

// TextMessageEnd 文本消息结束
type TextMessageEnd struct {
	MessageId string `json:"messageId"`
}

// Name 返回事件名 TEXT_MESSAGE_END
func (*TextMessageEnd) Name() string { return "TEXT_MESSAGE_END" }

// ToolCallStart 工具调用开始；ToolName 因与 Event.Name 方法同名而改字段名，JSON key 仍为 name
type ToolCallStart struct {
	ToolCallId string `json:"toolCallId"`
	ToolName   string `json:"name"`
}

// Name 返回事件名 TOOL_CALL_START
func (*ToolCallStart) Name() string { return "TOOL_CALL_START" }

// ToolCallArgs 工具入参增量片段
type ToolCallArgs struct {
	ToolCallId string `json:"toolCallId"`
	Delta      string `json:"delta"`
}

// Name 返回事件名 TOOL_CALL_ARGS
func (*ToolCallArgs) Name() string { return "TOOL_CALL_ARGS" }

// ToolCallEnd 工具调用结束
type ToolCallEnd struct {
	ToolCallId string `json:"toolCallId"`
}

// Name 返回事件名 TOOL_CALL_END
func (*ToolCallEnd) Name() string { return "TOOL_CALL_END" }

// ToolResult 工具结果事件，固定以 CUSTOM 帧下发；
// EventName 取值固定 "tool.result"（因与 Event.Name 方法同名而改字段名，JSON key 仍为 name），
// 具体工具名在 Value.Tool
type ToolResult struct {
	EventName string             `json:"name"`
	Value     *ToolResultMessage `json:"value"`
}

// Name 返回事件名 CUSTOM
func (*ToolResult) Name() string { return "CUSTOM" }

// ModelRetry 模型调用重试，Attempt 为第几次尝试
type ModelRetry struct {
	Attempt int32 `json:"attempt"`
}

// Name 返回事件名 MODEL_RETRY
func (*ModelRetry) Name() string { return "MODEL_RETRY" }

// RunError 轮次异常结束，Code 为业务错误码
type RunError struct {
	Code int32  `json:"code"`
	Msg  string `json:"msg"`
}

// Name 返回事件名 RUN_ERROR
func (*RunError) Name() string { return "RUN_ERROR" }

// RunFinished 轮次正常结束，Status 为终态
type RunFinished struct {
	RunId          string         `json:"runId"`
	ConversationId string         `json:"conversationId"`
	Status         enum.RunStatus `json:"status"`
}

// Name 返回事件名 RUN_FINISHED
func (*RunFinished) Name() string { return "RUN_FINISHED" }

var (
	_ Event = (*RunStarted)(nil)
	_ Event = (*StateSnapshot)(nil)
	_ Event = (*TextMessageStart)(nil)
	_ Event = (*TextMessageContent)(nil)
	_ Event = (*TextMessageEnd)(nil)
	_ Event = (*ToolCallStart)(nil)
	_ Event = (*ToolCallArgs)(nil)
	_ Event = (*ToolCallEnd)(nil)
	_ Event = (*ToolResult)(nil)
	_ Event = (*ModelRetry)(nil)
	_ Event = (*RunError)(nil)
	_ Event = (*RunFinished)(nil)
)
