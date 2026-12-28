// Package vo 定义支付渠道值对象
package vo

import "github.com/swiftbit/ticketing-platform/pkg/common"

// InitiatePayInput 发起支付入参
type InitiatePayInput struct {
	OrderNo int64
	Amount  common.Decimal // 金额（元）
}

// InitiatePayOutput 发起支付出参
type InitiatePayOutput struct {
	TradeNo string
	PayUrl  string
}

// NotifyEvent 渠道回调统一事件
type NotifyEvent struct {
	OrderNo int64
	TradeNo string
	Amount  common.Decimal
	Status  string
}

// ClosePayInput 关闭支付单入参
type ClosePayInput struct {
	TradeNo string
}

// RefundPayInput 发起退款入参
type RefundPayInput struct {
	OrderNo int64
	Amount  common.Decimal // 退款金额（元）
}

// RefundPayOutput 发起退款出参
type RefundPayOutput struct {
	RefundNo string
}
