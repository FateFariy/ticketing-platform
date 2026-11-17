package logic

import "context"

// PayLogic 支付领域用例
type PayLogic interface {
	// InitiatePay 模拟发起第三方支付，返回支付链接与交易号
	InitiatePay(ctx context.Context, orderNo int64, amount, channel string) (string, error)

	// PayNotify 模拟渠道回调，通知订单流转状态
	PayNotify(ctx context.Context, tradeNo string) error

	// CancelPay 模拟关闭支付单，仅校验入参，不持有状态
	CancelPay(ctx context.Context, orderNo int64, channel string) error

	// RefundPay 模拟发起退款，仅校验入参，不持有状态
	RefundPay(ctx context.Context, orderNo int64, amount, channel string) error
}
