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
		newHandler func(adapter.SeatInventoryClient, adapter.LimitCounter) *SeatTaskHandler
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
			name: "确认座位",
			newHandler: func(inventory adapter.SeatInventoryClient, _ adapter.LimitCounter) *SeatTaskHandler {
				return NewSeatConfirmTaskHandler(inventory)
			},
			wantType:  enum.MsgTypeSeatConfirm,
			wantCalls: func(f *fakeInventory) int { return f.confirmCalls },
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
			handler := tt.newHandler(inventory, newFakeLimitCounter())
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
	handler := NewSeatReleaseTaskHandler(inventory, newFakeLimitCounter())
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

// TestSeatTaskHandlerLimitRelease 释放与回补触发扣减、确认不扣减、失败供中继重试
func TestSeatTaskHandlerLimitRelease(t *testing.T) {
	message := newSeatMessage(t, "2001:2", enum.MsgTypeSeatRelease)

	t.Run("释放触发扣减", func(t *testing.T) {
		limit := newFakeLimitCounter()
		handler := NewSeatReleaseTaskHandler(&fakeInventory{}, limit)
		if err := handler.Handle(context.Background(), message); err != nil {
			t.Fatalf("处理释放任务失败: %v", err)
		}
		if limit.releaseCalls != 1 {
			t.Errorf("扣减调用 = %d，期望 1", limit.releaseCalls)
		}
	})

	t.Run("回补触发扣减", func(t *testing.T) {
		limit := newFakeLimitCounter()
		handler := NewSeatReclaimTaskHandler(&fakeInventory{}, limit)
		if err := handler.Handle(context.Background(), message); err != nil {
			t.Fatalf("处理回补任务失败: %v", err)
		}
		if limit.releaseCalls != 1 {
			t.Errorf("扣减调用 = %d，期望 1", limit.releaseCalls)
		}
	})

	t.Run("确认不扣减", func(t *testing.T) {
		limit := newFakeLimitCounter()
		handler := NewSeatConfirmTaskHandler(&fakeInventory{})
		confirmMessage := newSeatMessage(t, "2001:3", enum.MsgTypeSeatConfirm)
		if err := handler.Handle(context.Background(), confirmMessage); err != nil {
			t.Fatalf("处理确认任务失败: %v", err)
		}
		if limit.releaseCalls != 0 {
			t.Errorf("确认不应扣减，实际 %d", limit.releaseCalls)
		}
	})

	t.Run("扣减失败返回错误供重试", func(t *testing.T) {
		limit := newFakeLimitCounter()
		limit.releaseErr = errors.New("redis 不可用")
		handler := NewSeatReleaseTaskHandler(&fakeInventory{}, limit)
		if err := handler.Handle(context.Background(), message); err == nil {
			t.Fatal("扣减失败应返回错误")
		}
	})
}
