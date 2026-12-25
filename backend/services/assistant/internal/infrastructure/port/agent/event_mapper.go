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

const (
	cardMarkerPrefix    = "[[card:" // 节目卡标记前缀
	cardMarkerSuffix    = "]]"      // 节目卡标记后缀
	cardMarkerMaxIdLen  = 19        // 节目 ID 最大位数（int64 十进制）
	cardMarkerMaxLength = 31        // 标记最大长度：10 字符前缀 + 最多 19 位 ID + 2 字符后缀
)

// eventMapper 把模型流增量映射为 AG-UI 帧；一轮只产生一条文本消息，messageId 在 run 内固定
type eventMapper struct {
	emit        adapter.Emitter // 帧发射口
	messageId   string          // 本轮固定消息标识
	text        strings.Builder // 全轮干净文本增量拼接（不含节目卡标记）
	textStarted bool            // 文本消息开始帧是否已发
	textEnded   bool            // 文本消息结束帧是否已发
	pending     string          // 跨增量待判定的文本缓冲（尾部可能是节目标记前缀）
	stepCalls   map[int]string  // 本步工具调用索引 → toolCallId
}

// newEventMapper 构造映射器；messageId 为本轮固定消息标识，为空时由 mapper 生成
func newEventMapper(emit adapter.Emitter, messageId string) *eventMapper {
	return &eventMapper{
		emit:      emit,
		messageId: utils.BlankToDefault(messageId, fmt.Sprintf("msg_%d", utils.GetSnowflakeNextID())),
		stepCalls: make(map[int]string),
	}
}

// Text 返回全部干净文本增量的拼接结果（不含节目卡标记）
func (m *eventMapper) Text() string {
	return m.text.String()
}

// TextDelta 写入文本增量：经跨增量标记状态机拆分为文本与节目卡事件，首个非空文本前发 TEXT_MESSAGE_START
func (m *eventMapper) TextDelta(ctx context.Context, delta string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if delta == "" {
		return nil
	}
	m.pending += delta
	return m.flushPending(ctx, false)
}

// ReasoningDelta 下发思考内容增量帧：不进入文本消息状态机，也不计入 Text()
func (m *eventMapper) ReasoningDelta(ctx context.Context, delta string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if delta == "" {
		return nil
	}
	return m.emit.Emit(ctx, vo.NewReasoningContent(delta))
}

// emitText 写普通文本增量：首个非空增量前发 TEXT_MESSAGE_START，随后发 TEXT_MESSAGE_CONTENT 并累积干净文本
func (m *eventMapper) emitText(ctx context.Context, text string) error {
	if text == "" {
		return nil
	}
	if !m.textStarted {
		if err := m.emit.Emit(ctx, vo.NewTextMessageStart(m.messageId)); err != nil {
			return err
		}
		m.textStarted = true
	}
	if err := m.emit.Emit(ctx, vo.NewTextMessageContent(m.messageId, text)); err != nil {
		return err
	}
	m.text.WriteString(text)
	return nil
}

// flushPending 从待判定缓冲中按序发出文本与节目标记事件；final 为真时丢弃未闭合标记与尾部残片
func (m *eventMapper) flushPending(ctx context.Context, final bool) error {
	for m.pending != "" {
		idx := strings.Index(m.pending, cardMarkerPrefix)
		if idx < 0 {
			suffix := markerPrefixSuffixLen(m.pending)
			text := m.pending[:len(m.pending)-suffix]
			if final {
				m.pending = ""
			} else {
				m.pending = m.pending[len(m.pending)-suffix:]
			}
			return m.emitText(ctx, text)
		}
		if idx > 0 {
			text := m.pending[:idx]
			m.pending = m.pending[idx:]
			if err := m.emitText(ctx, text); err != nil {
				return err
			}
			continue
		}
		rest := m.pending[len(cardMarkerPrefix):]
		end := strings.Index(rest, cardMarkerSuffix)
		if end < 0 {
			if final {
				// 收口时仍未闭合的标记按丢弃处理，不进入文本内容
				m.pending = ""
				return nil
			}
			if len(m.pending) > cardMarkerMaxLength {
				// 超过标记最大长度仍无闭合后缀，按普通文本冲刷，避免异常输出长期滞留
				text := m.pending
				m.pending = ""
				return m.emitText(ctx, text)
			}
			return nil
		}
		programId := rest[:end]
		markerLen := len(cardMarkerPrefix) + end + len(cardMarkerSuffix)
		m.pending = m.pending[markerLen:]
		if !isValidProgramId(programId) {
			// 语法非法的标记直接丢弃
			continue
		}
		if err := m.emit.Emit(ctx, vo.NewCustomProgramCard(programId)); err != nil {
			return err
		}
	}
	return nil
}

// markerPrefixSuffixLen 返回字符串尾部可能构成标记前缀的最长后缀长度，用于跨增量缓冲
func markerPrefixSuffixLen(text string) int {
	maxLen := len(text)
	if maxLen > len(cardMarkerPrefix)-1 {
		maxLen = len(cardMarkerPrefix) - 1
	}
	for length := maxLen; length > 0; length-- {
		if strings.HasPrefix(cardMarkerPrefix, text[len(text)-length:]) {
			return length
		}
	}
	return 0
}

// isValidProgramId 校验节目 ID 语法：仅十进制数字且长度不超过 19 位
func isValidProgramId(programId string) bool {
	if len(programId) == 0 || len(programId) > cardMarkerMaxIdLen {
		return false
	}
	for i := 0; i < len(programId); i++ {
		if programId[i] < '0' || programId[i] > '9' {
			return false
		}
	}
	return true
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
		if err := m.emit.Emit(ctx, vo.NewToolCallStart(toolCallId, tc.Function.Name)); err != nil {
			return err
		}
		m.stepCalls[index] = toolCallId
	}
	if tc.Function.Arguments == "" {
		return nil
	}
	return m.emit.Emit(ctx, vo.NewToolCallArgs(toolCallId, tc.Function.Arguments))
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
		if err := m.emit.Emit(ctx, vo.NewToolCallEnd(m.stepCalls[index])); err != nil {
			return err
		}
	}
	m.stepCalls = make(map[int]string)
	return nil
}

// Close 收尾：冲刷待判定缓冲（丢弃未闭合标记与残片），若已发过 TEXT_MESSAGE_START，则发且仅发一次 TEXT_MESSAGE_END
func (m *eventMapper) Close(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := m.flushPending(ctx, true); err != nil {
		return err
	}
	if !m.textStarted || m.textEnded {
		return nil
	}
	m.textEnded = true
	return m.emit.Emit(ctx, vo.NewTextMessageEnd(m.messageId))
}
