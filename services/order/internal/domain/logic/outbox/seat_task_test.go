package outbox

import (
	"context"
	"errors"
	"testing"

	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
)

// TestSeatTaskHandlerConstructors 表驱动覆盖三个显式构造函数绑定的消息类型与库存方法
func TestSeatTaskHandlerConstructors(t *testing.T) {
	cases := []struct {
		name       string
		newHandler func(adapter.SeatInventoryClient) *SeatTaskHandler
		wantType   enum.MsgType
		wantCalls  func(*fakeInventory) int
	}{
		{
			name:       "释放座位",
			newHandler: NewSeatReleaseTaskHandler,
			wantType:   enum.MsgTypeSeatRelease,
			wantCalls:  func(f *fakeInventory) int { return f.releaseCalls },
		},
		{
			name:       "确认座位",
			newHandler: NewSeatConfirmTaskHandler,
			wantType:   enum.MsgTypeSeatConfirm,
			wantCalls:  func(f *fakeInventory) int { return f.confirmCalls },
		},
		{
			name:       "回补座位",
			newHandler: NewSeatReclaimTaskHandler,
			wantType:   enum.MsgTypeSeatReclaim,
			wantCalls:  func(f *fakeInventory) int { return f.reclaimCalls },
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			inventory := &fakeInventory{}
			handler := tt.newHandler(inventory)
			if handler.MessageType() != tt.wantType {
				t.Errorf("消息类型 = %d，期望 %d", handler.MessageType(), tt.wantType)
			}
			message := newSeatMessage(t, "1001:2", tt.wantType)
			if err := handler.Handle(context.Background(), message); err != nil {
				t.Fatalf("投递座位任务失败: %v", err)
			}
			if got := tt.wantCalls(inventory); got != 1 {
				t.Errorf("应调用库存方法一次，实际 %d", got)
			}
		})
	}
}

// TestSeatTaskHandlerUnrecoverablePayload 座位任务 payload 解析失败包装不可重试错误
func TestSeatTaskHandlerUnrecoverablePayload(t *testing.T) {
	inventory := &fakeInventory{}
	handler := NewSeatReleaseTaskHandler(inventory)
	err := handler.Handle(context.Background(), &entity.OutboxMessage{
		MessageId: "1001:2", Payload: []byte("not-json"),
	})
	if !errors.Is(err, ErrUnrecoverable) {
		t.Fatalf("payload 解析失败应包装 ErrUnrecoverable，实际 %v", err)
	}
	if inventory.releaseCalls != 0 {
		t.Errorf("payload 非法不应调用库存接口，实际 %d 次", inventory.releaseCalls)
	}
}
