package vo

import (
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
)

// DelayCancelPayload 延迟取消订单消息 payload，消费方按订单号处理超时取消
type DelayCancelPayload struct {
	OrderNo int64     `json:"orderNo"` // 订单号
	DueAt   time.Time `json:"dueAt"`   // 业务截止时间，中继据此计算 broker 投递延迟
}

// OrderEventSeatPayload 订单事件中的座位集合，写入事件时固化
type OrderEventSeatPayload struct {
	OrderNo          int64   `json:"orderNo"`          // 订单号
	UserId           int64   `json:"userId"`           // 下单用户 ID
	ProgramId        int64   `json:"programId"`        // 节目 ID
	TicketCategoryId int64   `json:"ticketCategoryId"` // 票档 ID
	SeatIds          []int64 `json:"seatIds"`          // 座位集合
	Count            int64   `json:"count"`            // 预留票数，取消/退款据此释放限购计数
}

// OrderCancelledEventPayload 订单取消事件 payload
type OrderCancelledEventPayload struct {
	Seat       *OrderEventSeatPayload `json:"seat"`       // 需要释放的座位集合
	PayChannel string                 `json:"payChannel"` // 支付渠道，为空时 pay 消费者跳过关单
}

// OrderPaidEventPayload 订单支付成功事件 payload
type OrderPaidEventPayload struct {
	Seat *OrderEventSeatPayload `json:"seat"` // 需要确认的座位集合
}

// OrderRefundedEventPayload 订单退款事件 payload
type OrderRefundedEventPayload struct {
	Seat       *OrderEventSeatPayload `json:"seat"`       // 需要回补的座位集合
	PayChannel string                 `json:"payChannel"` // 支付渠道
	Amount     common.Decimal         `json:"amount"`     // 退款金额，十进制字符串（元）
}
