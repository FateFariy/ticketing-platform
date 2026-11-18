package outbox

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/vo"
)

// DelayCancelHandler 延迟取消消息处理器，写入延迟队列即完成投递
type DelayCancelHandler struct {
	delay adapter.DelayQueue
	now   func() time.Time
}

var _ Handler = (*DelayCancelHandler)(nil)

// NewDelayCancelHandler 构造延迟取消处理器
func NewDelayCancelHandler(delay adapter.DelayQueue, now func() time.Time) *DelayCancelHandler {
	return &DelayCancelHandler{delay: delay, now: now}
}

// MessageType 返回延迟取消消息类型
func (h *DelayCancelHandler) MessageType() enum.MsgType {
	return enum.MsgTypeDelayCancel
}

// Handle 按 payload 中的业务截止时间写入延迟队列
func (h *DelayCancelHandler) Handle(ctx context.Context, message *entity.OutboxMessage) error {
	var payload vo.DelayCancelPayload
	if err := json.Unmarshal(message.Payload, &payload); err != nil {
		return fmt.Errorf("%w: 延迟取消消息 %s payload 解析失败: %v", ErrUnrecoverable, message.MessageId, err)
	}
	// 到期时刻属于消息内容，重试只改 next_retry_at，不改变 ZSet 的绝对到期时刻
	delay := payload.RemainingDelay(h.now())
	if err := h.delay.Push(ctx, enum.MsgTypeDelayCancel, message.MessageId, payload, delay); err != nil {
		return fmt.Errorf("投递延迟取消消息 %s: %w", message.MessageId, err)
	}
	return nil
}
