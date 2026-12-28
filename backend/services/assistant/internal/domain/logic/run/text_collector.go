package run

import (
	"context"
	"encoding/json"
	"strings"
	"sync"

	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// textCollector 包装事件发射口：累积回答文本、节目卡快照、卡片段位置与执行轨迹，并转发帧，转发失败不中断生成
type textCollector struct {
	mu         sync.Mutex
	sink       adapter.Emitter
	text       strings.Builder
	cards      []*vo.ProgramCard
	markers    []*vo.CardMarker
	trace      []*vo.ExecutionTraceItem
	traceTools map[string]*vo.ExecutionTraceItem // toolCallId → 轨迹中的工具条目
}

var _ adapter.Emitter = (*textCollector)(nil)

// Emit 累积文本、节目卡、卡片段位置与执行轨迹后转发，任何失败只记日志并返回 nil
func (c *textCollector) Emit(ctx context.Context, e vo.Event) error {
	switch ev := e.(type) {
	case *vo.TextMessageContent:
		c.mu.Lock()
		c.text.WriteString(ev.Delta)
		c.mu.Unlock()
	case *vo.ReasoningContent:
		c.mu.Lock()
		c.appendReasoning(ev.Delta)
		c.mu.Unlock()
	case *vo.ToolCallStart:
		c.mu.Lock()
		c.appendTool(ev.ToolCallId, ev.ToolCallName)
		c.mu.Unlock()
	case *vo.ToolCallArgs:
		c.mu.Lock()
		if item := c.toolOf(ev.ToolCallId); item != nil {
			item.Args += ev.Delta
		}
		c.mu.Unlock()
	case *vo.ToolCallEnd:
		c.mu.Lock()
		if item := c.toolOf(ev.ToolCallId); item != nil {
			item.Status = vo.TraceStatusDone
		}
		c.mu.Unlock()
	case *vo.ToolCallResult:
		c.mu.Lock()
		if item := c.toolOf(ev.ToolCallId); item != nil {
			item.Result = ev.Content
		}
		var payload struct {
			ProgramCards []*vo.ProgramCard `json:"programCards"`
		}
		if err := json.Unmarshal([]byte(ev.Content), &payload); err == nil && payload.ProgramCards != nil {
			c.cards = payload.ProgramCards
		}
		c.mu.Unlock()
	case *vo.CustomProgramCard:
		if ev.Value != nil && ev.Value.ProgramId != "" {
			c.mu.Lock()
			c.markers = append(c.markers, &vo.CardMarker{
				ProgramId: ev.Value.ProgramId,
				Offset:    utils.Len(c.text.String()),
			})
			c.mu.Unlock()
		}
	}
	if err := c.sink.Emit(ctx, e); err != nil {
		logx.Errorf("转发事件 %s 失败: %v", e.Name(), err)
	}
	return nil
}

// appendReasoning 合并连续思考增量到末尾 reasoning 条目，否则新起一条；调用方须持有 c.mu
func (c *textCollector) appendReasoning(delta string) {
	if delta == "" {
		return
	}
	if n := len(c.trace); n > 0 && c.trace[n-1].Kind == vo.TraceKindReasoning {
		c.trace[n-1].Text += delta
		return
	}
	c.trace = append(c.trace, &vo.ExecutionTraceItem{Kind: vo.TraceKindReasoning, Text: delta})
}

// appendTool 按工具调用开始帧追加 tool 条目并登记索引；调用方须持有 c.mu
func (c *textCollector) appendTool(toolCallId, toolName string) {
	item := &vo.ExecutionTraceItem{
		Kind:       vo.TraceKindTool,
		ToolCallId: toolCallId,
		ToolName:   toolName,
		Status:     vo.TraceStatusRunning,
	}
	c.trace = append(c.trace, item)
	if c.traceTools == nil {
		c.traceTools = make(map[string]*vo.ExecutionTraceItem)
	}
	c.traceTools[toolCallId] = item
}

// toolOf 按 toolCallId 查找轨迹中的工具条目；调用方须持有 c.mu
func (c *textCollector) toolOf(toolCallId string) *vo.ExecutionTraceItem {
	return c.traceTools[toolCallId]
}

// Text 返回已累积的回答文本
func (c *textCollector) Text() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.text.String()
}

// Cards 返回当轮最近一次检索的节目卡快照
func (c *textCollector) Cards() []*vo.ProgramCard {
	c.mu.Lock()
	defer c.mu.Unlock()
	return utils.NonNil(c.cards)
}

// Markers 返回当轮卡片段插入位置
func (c *textCollector) Markers() []*vo.CardMarker {
	c.mu.Lock()
	defer c.mu.Unlock()
	return utils.NonNil(c.markers)
}

// Trace 返回按发生顺序排列的完整执行轨迹
func (c *textCollector) Trace() []*vo.ExecutionTraceItem {
	c.mu.Lock()
	defer c.mu.Unlock()
	return utils.NonNil(c.trace)
}
