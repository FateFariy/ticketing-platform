package outbox

import (
	"context"
	"errors"
	"testing"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
)

// TestPayTaskHandlerConstructors 表驱动覆盖两个显式构造函数绑定的消息类型与支付方法
func TestPayTaskHandlerConstructors(t *testing.T) {
	cases := []struct {
		name       string
		newHandler func(adapter.PayClient) *PayTaskHandler
		wantType   enum.MsgType
		message    func() *entity.OutboxMessage
		wantCalls  func(*fakePay) int
	}{
		{
			name:       "取消支付",
			newHandler: NewPayCancelHandler,
			wantType:   enum.MsgTypePayCancel,
			message:    func() *entity.OutboxMessage { return entity.NewPayCancelMessage(1001, "mock") },
			wantCalls:  func(f *fakePay) int { return f.cancelCalls },
		},
		{
			name:       "退款支付",
			newHandler: NewPayRefundHandler,
			wantType:   enum.MsgTypePayRefund,
			message: func() *entity.OutboxMessage {
				return entity.NewPayRefundMessage(1002, common.RequireFromString("19.90"), "mock")
			},
			wantCalls: func(f *fakePay) int { return f.refundCalls },
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			pay := &fakePay{}
			handler := tt.newHandler(pay)
			if handler.MessageType() != tt.wantType {
				t.Errorf("消息类型 = %d，期望 %d", handler.MessageType(), tt.wantType)
			}
			if err := handler.Handle(context.Background(), tt.message()); err != nil {
				t.Fatalf("投递支付任务失败: %v", err)
			}
			if got := tt.wantCalls(pay); got != 1 {
				t.Errorf("应调用支付方法一次，实际 %d", got)
			}
		})
	}
}

// TestPayTaskHandlerUnrecoverablePayload 支付任务 payload 解析失败包装不可重试错误
func TestPayTaskHandlerUnrecoverablePayload(t *testing.T) {
	pay := &fakePay{}
	handler := NewPayCancelHandler(pay)
	err := handler.Handle(context.Background(), &entity.OutboxMessage{
		MessageId: "1001:2", Payload: []byte("not-json"),
	})
	if !errors.Is(err, ErrUnrecoverable) {
		t.Fatalf("payload 解析失败应包装 ErrUnrecoverable，实际 %v", err)
	}
	if pay.cancelCalls != 0 || pay.refundCalls != 0 {
		t.Errorf("payload 非法不应调用支付接口，cancel=%d refund=%d", pay.cancelCalls, pay.refundCalls)
	}
}
