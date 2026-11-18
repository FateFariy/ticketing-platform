package outbox

import (
	"context"
	"errors"
	"testing"

	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
)

// TestNewSeatTaskHandler 表驱动覆盖三种座位操作的方法绑定与非法操作的装配错误
func TestNewSeatTaskHandler(t *testing.T) {
	cases := []struct {
		name      string
		operate   enum.SeatOperateType
		wantType  enum.MsgType
		wantError bool
	}{
		{name: "释放座位", operate: enum.SeatOperateRelease, wantType: enum.MsgTypeSeatRelease},
		{name: "确认座位", operate: enum.SeatOperateConfirm, wantType: enum.MsgTypeSeatConfirm},
		{name: "回补座位", operate: enum.SeatOperateRefund, wantType: enum.MsgTypeSeatReclaim},
		{name: "非法操作", operate: 9, wantError: true},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			inventory := &fakeInventory{}
			handler, err := NewSeatTaskHandler(inventory, tt.operate)
			if tt.wantError {
				if err == nil {
					t.Fatal("非法座位操作应在装配期返回错误")
				}
				return
			}
			if err != nil {
				t.Fatalf("构造座位处理器失败: %v", err)
			}
			if handler.MessageType() != tt.wantType {
				t.Errorf("消息类型 = %d，期望 %d", handler.MessageType(), tt.wantType)
			}
			message := newSeatMessage(t, "1001:2", tt.wantType)
			if err := handler.Handle(context.Background(), message); err != nil {
				t.Fatalf("投递座位任务失败: %v", err)
			}
			switch tt.wantType {
			case enum.MsgTypeSeatRelease:
				if inventory.releaseCalls != 1 {
					t.Errorf("应调用释放座位一次，实际 %d", inventory.releaseCalls)
				}
			case enum.MsgTypeSeatConfirm:
				if inventory.confirmCalls != 1 {
					t.Errorf("应调用确认座位一次，实际 %d", inventory.confirmCalls)
				}
			case enum.MsgTypeSeatReclaim:
				if inventory.reclaimCalls != 1 {
					t.Errorf("应调用回补座位一次，实际 %d", inventory.reclaimCalls)
				}
			}
		})
	}
}

// TestSeatTaskHandlerUnrecoverablePayload 座位任务 payload 解析失败包装不可重试错误
func TestSeatTaskHandlerUnrecoverablePayload(t *testing.T) {
	inventory := &fakeInventory{}
	handler, err := NewSeatTaskHandler(inventory, enum.SeatOperateRelease)
	if err != nil {
		t.Fatalf("构造座位处理器失败: %v", err)
	}
	err = handler.Handle(context.Background(), &entity.OutboxMessage{
		MessageId: "1001:2", Payload: []byte("not-json"),
	})
	if !errors.Is(err, ErrUnrecoverable) {
		t.Fatalf("payload 解析失败应包装 ErrUnrecoverable，实际 %v", err)
	}
	if inventory.releaseCalls != 0 {
		t.Errorf("payload 非法不应调用库存接口，实际 %d 次", inventory.releaseCalls)
	}
}
