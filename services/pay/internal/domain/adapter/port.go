package adapter

import (
	"context"
	"net/http"

	"github.com/swiftbit/ticketing-platform/services/pay/internal/domain/model/vo"
)

// OrderNotifier 支付通知出站端口，通知订单服务推进支付后的订单状态
type OrderNotifier interface {
	// NotifyPaid 通知订单支付成功，重复通知由订单侧幂等处理
	NotifyPaid(ctx context.Context, orderNo int64) error
}

// PayChannel 支付渠道大接口，覆盖下单、回调解析、关单、退款四个核心能力
type PayChannel interface {
	// InitiatePay 调用渠道下单 API，返回 TradeNo + PayUrl
	InitiatePay(ctx context.Context, in *vo.InitiatePayInput) (*vo.InitiatePayOutput, error)

	// ParseNotify 验签并解析渠道原始回调 payload，返回统一 NotifyEvent
	ParseNotify(ctx context.Context, rawBody []byte, headers http.Header) (*vo.NotifyEvent, error)

	// ClosePay 调用渠道关闭支付单 API
	ClosePay(ctx context.Context, in *vo.ClosePayInput) error

	// Refund 调用渠道退款 API
	Refund(ctx context.Context, in *vo.RefundPayInput) (*vo.RefundPayOutput, error)
}

// PayChannelFactory 支付渠道工厂端口，按 channel 字符串路由到对应 PayChannel 实现
type PayChannelFactory interface {
	// Get 根据渠道标识返回对应的 PayChannel 实现；未注册的渠道返回不支持错误
	Get(channel string) (PayChannel, error)
}
