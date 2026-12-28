package vo

// 事件类型常量，与官方 AG-UI 事件 type 判别字段对齐
const (
	EventRunStarted         = "RUN_STARTED"          // 轮次开始
	EventRunFinished        = "RUN_FINISHED"         // 轮次正常结束
	EventRunError           = "RUN_ERROR"            // 轮次异常结束
	EventTextMessageStart   = "TEXT_MESSAGE_START"   // 文本消息开始
	EventTextMessageContent = "TEXT_MESSAGE_CONTENT" // 文本消息增量
	EventTextMessageEnd     = "TEXT_MESSAGE_END"     // 文本消息结束
	EventToolCallStart      = "TOOL_CALL_START"      // 工具调用开始
	EventToolCallArgs       = "TOOL_CALL_ARGS"       // 工具入参增量
	EventToolCallEnd        = "TOOL_CALL_END"        // 工具调用结束
	EventToolCallResult     = "TOOL_CALL_RESULT"     // 工具调用结果
	EventReasoningContent   = "REASONING_CONTENT"    // 模型思考内容增量
	EventCustom             = "CUSTOM"               // 自定义事件帧
)

// ProgramCardEventName program.card 自定义事件的事件名
const ProgramCardEventName = "program.card"

// Event 事件统一接口，Name 返回事件类型判别值
type Event interface {
	Name() string
}

// eventBase 事件公共判别字段
type eventBase struct {
	Type string `json:"type"` // 事件类型，由构造函数写入对应常量
}

// Name 返回事件类型
func (b eventBase) Name() string { return b.Type }

// RunStarted 轮次开始事件，携带服务端下发的会话标识与运行标识
type RunStarted struct {
	eventBase
	ConversationId string `json:"conversationId"` // 会话标识
	RunId          string `json:"runId"`          // 轮次运行标识
}

// NewRunStarted 构造轮次开始事件
func NewRunStarted(conversationId, runId string) *RunStarted {
	return &RunStarted{eventBase: eventBase{Type: EventRunStarted}, ConversationId: conversationId, RunId: runId}
}

// RunFinished 轮次正常收口事件（含取消），仅含 type 字段
type RunFinished struct {
	eventBase
}

// NewRunFinished 构造轮次正常收口事件
func NewRunFinished() *RunFinished {
	return &RunFinished{eventBase: eventBase{Type: EventRunFinished}}
}

// RunError 轮次异常收口事件
type RunError struct {
	eventBase
	Message string `json:"message"` // 服务端错误提示
}

// NewRunError 构造轮次异常收口事件
func NewRunError(message string) *RunError {
	return &RunError{eventBase: eventBase{Type: EventRunError}, Message: message}
}

// TextMessageStart 文本消息开始事件
type TextMessageStart struct {
	eventBase
	MessageId string `json:"messageId"` // 本轮固定消息标识
}

// NewTextMessageStart 构造文本消息开始事件
func NewTextMessageStart(messageId string) *TextMessageStart {
	return &TextMessageStart{eventBase: eventBase{Type: EventTextMessageStart}, MessageId: messageId}
}

// TextMessageContent 文本增量事件
type TextMessageContent struct {
	eventBase
	MessageId string `json:"messageId"` // 本轮固定消息标识
	Delta     string `json:"delta"`     // 文本增量
}

// NewTextMessageContent 构造文本增量事件
func NewTextMessageContent(messageId, delta string) *TextMessageContent {
	return &TextMessageContent{eventBase: eventBase{Type: EventTextMessageContent}, MessageId: messageId, Delta: delta}
}

// TextMessageEnd 文本消息结束事件
type TextMessageEnd struct {
	eventBase
	MessageId string `json:"messageId"` // 本轮固定消息标识
}

// NewTextMessageEnd 构造文本消息结束事件
func NewTextMessageEnd(messageId string) *TextMessageEnd {
	return &TextMessageEnd{eventBase: eventBase{Type: EventTextMessageEnd}, MessageId: messageId}
}

// ToolCallStart 工具调用开始事件
type ToolCallStart struct {
	eventBase
	ToolCallId   string `json:"toolCallId"`   // 工具调用标识
	ToolCallName string `json:"toolCallName"` // 工具名
}

// NewToolCallStart 构造工具调用开始事件
func NewToolCallStart(toolCallId, toolCallName string) *ToolCallStart {
	return &ToolCallStart{eventBase: eventBase{Type: EventToolCallStart}, ToolCallId: toolCallId, ToolCallName: toolCallName}
}

// ToolCallArgs 工具入参增量事件
type ToolCallArgs struct {
	eventBase
	ToolCallId string `json:"toolCallId"` // 工具调用标识
	Delta      string `json:"delta"`      // 入参增量
}

// NewToolCallArgs 构造工具入参增量事件
func NewToolCallArgs(toolCallId, delta string) *ToolCallArgs {
	return &ToolCallArgs{eventBase: eventBase{Type: EventToolCallArgs}, ToolCallId: toolCallId, Delta: delta}
}

// ToolCallEnd 工具调用结束事件
type ToolCallEnd struct {
	eventBase
	ToolCallId string `json:"toolCallId"` // 工具调用标识
}

// NewToolCallEnd 构造工具调用结束事件
func NewToolCallEnd(toolCallId string) *ToolCallEnd {
	return &ToolCallEnd{eventBase: eventBase{Type: EventToolCallEnd}, ToolCallId: toolCallId}
}

// ToolCallResult 工具结果事件，content 为结构化结果的 JSON 字符串
type ToolCallResult struct {
	eventBase
	ToolCallId string `json:"toolCallId"` // 工具调用标识
	Content    string `json:"content"`    // 结构化结果的 JSON 字符串
}

// NewToolCallResult 构造工具结果事件
func NewToolCallResult(toolCallId, content string) *ToolCallResult {
	return &ToolCallResult{eventBase: eventBase{Type: EventToolCallResult}, ToolCallId: toolCallId, Content: content}
}

// ReasoningContent 思考内容增量事件，仅含 type 与 delta 两个字段
type ReasoningContent struct {
	eventBase
	Delta string `json:"delta"` // 模型思考内容原始增量
}

// NewReasoningContent 构造思考内容增量事件
func NewReasoningContent(delta string) *ReasoningContent {
	return &ReasoningContent{eventBase: eventBase{Type: EventReasoningContent}, Delta: delta}
}

// ProgramCardMarkValue program.card 自定义事件载荷：programId 为十进制字符串
type ProgramCardMarkValue struct {
	ProgramId string `json:"programId"` // 节目 ID 十进制字符串
}

// CustomProgramCard 自定义事件，name 固定 program.card
type CustomProgramCard struct {
	eventBase
	EventName string                `json:"name"`  // 事件名，固定 program.card
	Value     *ProgramCardMarkValue `json:"value"` // 载荷值
}

// NewCustomProgramCard 构造 program.card 自定义事件
func NewCustomProgramCard(programId string) *CustomProgramCard {
	return &CustomProgramCard{
		eventBase: eventBase{Type: EventCustom},
		EventName: ProgramCardEventName,
		Value:     &ProgramCardMarkValue{ProgramId: programId},
	}
}
