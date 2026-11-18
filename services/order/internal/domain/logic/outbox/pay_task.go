package outbox

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/vo"
)

// payOperate 支付操作函数，由处理器在装配期绑定
type payOperate func(ctx context.Context, orderNo int64, amount common.Decimal, channel string) error

// PayTaskHandler 支付任务处理器，按装配时绑定的支付操作执行一次投递
type PayTaskHandler struct {
	messageType enum.MsgType
	operate     payOperate
}

var _ Handler = (*PayTaskHandler)(nil)

// NewPayCancelHandler 构造支付取消处理器
func NewPayCancelHandler(pay adapter.PayClient) *PayTaskHandler {
	return &PayTaskHandler{
		messageType: enum.MsgTypePayCancel,
		operate: func(ctx context.Context, orderNo int64, _ common.Decimal, channel string) error {
			return pay.CancelPay(ctx, orderNo, channel)
		},
	}
}

// NewPayRefundHandler 构造支付退款处理器
func NewPayRefundHandler(pay adapter.PayClient) *PayTaskHandler {
	return &PayTaskHandler{
		messageType: enum.MsgTypePayRefund,
		operate:     pay.RefundPay,
	}
}

// MessageType 返回本处理器负责的支付任务消息类型
func (h *PayTaskHandler) MessageType() enum.MsgType { return h.messageType }

// Handle 从 payload 还原订单号、金额与渠道并调用绑定的支付操作
func (h *PayTaskHandler) Handle(ctx context.Context, message *entity.OutboxMessage) error {
	var payload vo.PayTaskPayload
	if err := json.Unmarshal(message.Payload, &payload); err != nil {
		return fmt.Errorf("%w: 支付任务 %s payload 解析失败: %v", ErrUnrecoverable, message.MessageId, err)
	}
	return h.operate(ctx, payload.OrderNo, payload.Amount, payload.Channel)
}
