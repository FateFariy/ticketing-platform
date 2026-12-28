package logic

import (
	"context"
	"net/http"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/services/pay/internal/domain/model/vo"
)

// PayLogic 支付领域用例
type PayLogic interface {
	// InitiatePay 发起第三方支付，返回包含 TradeNo 和 PayUrl 的 InitiatePayOutput
	InitiatePay(ctx context.Context, orderNo int64, amount common.Decimal, channel string) (*vo.InitiatePayOutput, error)

	// PayNotify 处理渠道回调：接收渠道标识 + 原始 payload + headers，由渠道适配器 ParseNotify 验签解析后推进订单
	PayNotify(ctx context.Context, channel string, rawBody []byte, headers http.Header) error

	// CancelPay 关闭支付单
	CancelPay(ctx context.Context, orderNo int64, channel string) error

	// RefundPay 发起退款
	RefundPay(ctx context.Context, orderNo int64, amount common.Decimal, channel string) error
}
