package agent

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/cloudwego/eino/schema"

	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// assistantMessageRole 助手消息固定角色
const assistantMessageRole = "assistant"

// eventMapper 把模型流增量映射为 AG-UI 帧；一轮只产生一条文本消息，messageId 在 run 内固定
type eventMapper struct {
	emit        adapter.Emitter // 帧发射口
	messageId   string          // 本轮固定消息标识
	text        strings.Builder // 全轮文本增量拼接
	textStarted bool            // 文本消息开始帧是否已发
	textEnded   bool            // 文本消息结束帧是否已发
	stepCalls   map[int]string  // 本步工具调用索引 → toolCallId
}

// newEventMapper 构造映射器；messageId 为本轮固定消息标识，为空时由 mapper 生成
func newEventMapper(emit adapter.Emitter, messageId string) *eventMapper {
	if messageId == "" {
		messageId = fmt.Sprintf("msg_%d", utils.GetSnowflakeNextID())
	}
	return &eventMapper{
		emit:      emit,
		messageId: messageId,
		stepCalls: make(map[int]string),
	}
}

// Text 返回全部文本增量的拼接结果
func (m *eventMapper) Text() string {
	return m.text.String()
}

// TextDelta 写入文本增量：首个非空增量前发 TEXT_MESSAGE_START，随后发 TEXT_MESSAGE_CONTENT
func (m *eventMapper) TextDelta(ctx context.Context, delta string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if delta == "" {
		return nil
	}
	if !m.textStarted {
		if err := m.emit.Emit(ctx, &vo.TextMessageStart{MessageId: m.messageId, Role: assistantMessageRole}); err != nil {
			return err
		}
		m.textStarted = true
	}
	if err := m.emit.Emit(ctx, &vo.TextMessageContent{MessageId: m.messageId, Delta: delta}); err != nil {
		return err
	}
	m.text.WriteString(delta)
	return nil
}

// ToolCallDelta 写入一个工具调用增量：首次见到该索引发 TOOL_CALL_START，参数非空发 TOOL_CALL_ARGS
func (m *eventMapper) ToolCallDelta(ctx context.Context, tc *schema.ToolCall) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	index := 0
	if tc.Index != nil {
		index = *tc.Index
	}
	toolCallId, started := m.stepCalls[index]
	if !started {
		toolCallId = tc.ID
		if toolCallId == "" {
			toolCallId = fmt.Sprintf("call_%d", index)
		}
		if err := m.emit.Emit(ctx, &vo.ToolCallStart{ToolCallId: toolCallId, ToolName: tc.Function.Name}); err != nil {
			return err
		}
		m.stepCalls[index] = toolCallId
	}
	if tc.Function.Arguments == "" {
		return nil
	}
	return m.emit.Emit(ctx, &vo.ToolCallArgs{ToolCallId: toolCallId, Delta: tc.Function.Arguments})
}

// FinishStep 结束当前模型步：为本步已开始但未结束的工具调用补发 TOOL_CALL_END，并清空本步状态
func (m *eventMapper) FinishStep(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	indexes := make([]int, 0, len(m.stepCalls))
	for index := range m.stepCalls {
		indexes = append(indexes, index)
	}
	slices.Sort(indexes)
	for _, index := range indexes {
		if err := m.emit.Emit(ctx, &vo.ToolCallEnd{ToolCallId: m.stepCalls[index]}); err != nil {
			return err
		}
	}
	m.stepCalls = make(map[int]string)
	return nil
}

// Close 收尾：若已发过 TEXT_MESSAGE_START，则发且仅发一次 TEXT_MESSAGE_END
func (m *eventMapper) Close(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !m.textStarted || m.textEnded {
		return nil
	}
	m.textEnded = true
	return m.emit.Emit(ctx, &vo.TextMessageEnd{MessageId: m.messageId})
}
