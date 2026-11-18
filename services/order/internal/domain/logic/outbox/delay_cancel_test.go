package outbox

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
)

// TestDelayCancelHandlerUnrecoverablePayload 延迟取消 payload 解析失败包装不可重试错误
func TestDelayCancelHandlerUnrecoverablePayload(t *testing.T) {
	handler := NewDelayCancelHandler(&fakeDelay{}, func() time.Time { return time.Now() })
	if handler.MessageType() != enum.MsgTypeDelayCancel {
		t.Errorf("消息类型 = %d，期望 %d", handler.MessageType(), enum.MsgTypeDelayCancel)
	}
	err := handler.Handle(context.Background(), &entity.OutboxMessage{
		MessageId: "1001", Payload: []byte("not-json"),
	})
	if !errors.Is(err, ErrUnrecoverable) {
		t.Fatalf("payload 解析失败应包装 ErrUnrecoverable，实际 %v", err)
	}
}
