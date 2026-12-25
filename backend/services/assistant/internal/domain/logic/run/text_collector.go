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

// textCollector 包装事件发射口：累积文本增量、节目卡快照与卡片段位置，并转发帧，转发失败不中断生成
type textCollector struct {
	mu      sync.Mutex
	sink    adapter.Emitter
	text    strings.Builder
	cards   []*vo.ProgramCard
	markers []*vo.CardMarker
}

var _ adapter.Emitter = (*textCollector)(nil)

// Emit 累积文本、节目卡与卡片段位置后转发，任何失败只记日志并返回 nil
func (c *textCollector) Emit(ctx context.Context, e vo.Event) error {
	switch ev := e.(type) {
	case *vo.TextMessageContent:
		c.mu.Lock()
		c.text.WriteString(ev.Delta)
		c.mu.Unlock()
	case *vo.ToolCallResult:
		var payload struct {
			ProgramCards []*vo.ProgramCard `json:"programCards"`
		}
		if err := json.Unmarshal([]byte(ev.Content), &payload); err == nil && payload.ProgramCards != nil {
			c.mu.Lock()
			c.cards = payload.ProgramCards
			c.mu.Unlock()
		}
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
