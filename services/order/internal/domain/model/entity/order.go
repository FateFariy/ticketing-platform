// Package entity 定义订单领域实体
package entity

import (
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
	errorx "github.com/swiftbit/ticketing-platform/services/order/internal/error"
)

// Order 订单头，持有订单身份、状态与金额，状态写入只经 TransitTo
type Order struct {
	ID               int64            `gorm:"column:id"`                         // 主键
	OrderNo          int64            `gorm:"column:order_no"`                   // 订单号
	UserId           int64            `gorm:"column:user_id"`                    // 下单用户 ID
	ProgramId        int64            `gorm:"column:program_id"`                 // 节目 ID
	TicketCategoryId int64            `gorm:"column:program_ticket_category_id"` // 票档 ID
	TicketCount      int32            `gorm:"column:ticket_count"`               // 订单票数
	OrderStatus      enum.OrderStatus `gorm:"column:order_status"`               // 订单状态
	OrderPrice       common.Decimal   `gorm:"column:order_price"`                // 订单总价（元）
	PayChannel       string           `gorm:"column:pay_channel"`                // 最近一次选择或尝试支付的渠道
	CreatedAt        time.Time        `gorm:"column:created_at"`                 // 创建时间
}

// TransitTo 把订单流转到目标状态；同状态幂等成功，非法迁移返回 4003
func (o *Order) TransitTo(to enum.OrderStatus) error {
	if o.OrderStatus == to {
		return nil
	}
	if !o.OrderStatus.CanTransit(to) {
		return errorx.ErrOrderStatusInvalid.Format(o.OrderNo)
	}
	o.OrderStatus = to
	return nil
}

// PayCancelMessage 构造支付取消消息，未持久化渠道时返回 nil
func (o *Order) PayCancelMessage() *OutboxMessage {
	if o.PayChannel == "" {
		return nil
	}
	return NewPayCancelMessage(o.OrderNo, o.PayChannel)
}

// PayRefundMessage 构造支付退款消息，渠道由写入端保证非空
func (o *Order) PayRefundMessage() *OutboxMessage {
	return NewPayRefundMessage(o.OrderNo, o.OrderPrice, o.PayChannel)
}
