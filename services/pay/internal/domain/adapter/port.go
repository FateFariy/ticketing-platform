package adapter

import "context"

// OrderNotifier 支付通知出站端口，通知订单服务推进支付后的订单状态
type OrderNotifier interface {
	// NotifyPaid 通知订单支付成功，重复通知由订单侧幂等处理
	NotifyPaid(ctx context.Context, orderNo int64) error
}
