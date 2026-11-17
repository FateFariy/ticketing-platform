package logic

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/services/pay/internal/domain/adapter"
	errorx "github.com/swiftbit/ticketing-platform/services/pay/internal/error"
)

// mockPayUrlPrefix 模拟支付链接前缀
const mockPayUrlPrefix = "https://mock.pay.local/pay/"

// PayLogicImpl 支付领域用例实现
type PayLogicImpl struct {
	notifier adapter.OrderNotifier
	now      func() time.Time
}

var _ PayLogic = (*PayLogicImpl)(nil)

// NewPayLogic 构造支付用例，必选依赖缺失时返回错误
func NewPayLogic(notifier adapter.OrderNotifier, now func() time.Time) (*PayLogicImpl, error) {
	if notifier == nil {
		return nil, fmt.Errorf("构造支付用例失败: 订单通知端口不能为空")
	}
	if now == nil {
		return nil, fmt.Errorf("构造支付用例失败: 时钟不能为空")
	}
	return &PayLogicImpl{notifier: notifier, now: now}, nil
}

// InitiatePay 模拟发起第三方支付，返回包含订单号交易号的支付链接
func (l *PayLogicImpl) InitiatePay(ctx context.Context, orderNo int64, amount, channel string) (string, error) {
	if orderNo <= 0 {
		return "", common.ErrInvalidParam
	}
	tradeNo := strconv.FormatInt(orderNo, 10)
	return mockPayUrlPrefix + tradeNo, nil
}

// PayNotify 解析交易号为订单号后通知订单流转状态，业务错误原样上抛，传输失败映射为不可用
func (l *PayLogicImpl) PayNotify(ctx context.Context, tradeNo string) error {
	orderNo, err := strconv.ParseInt(tradeNo, 10, 64)
	if err != nil || orderNo <= 0 {
		return errorx.ErrPayStatus.Format(tradeNo)
	}
	if err := l.notifier.NotifyPaid(ctx, orderNo); err != nil {
		var bizErr *common.BizError
		if errors.As(err, &bizErr) {
			return bizErr
		}
		return common.ErrUnavailable.Wrap(err)
	}
	return nil
}

// CancelPay 模拟关闭支付单，仅做入参校验，无状态直接返回成功
func (l *PayLogicImpl) CancelPay(ctx context.Context, orderNo int64, channel string) error {
	if orderNo <= 0 || channel == "" {
		return common.ErrInvalidParam
	}
	return nil
}

// RefundPay 模拟发起退款，仅做订单号与渠道校验，无状态直接返回成功
func (l *PayLogicImpl) RefundPay(ctx context.Context, orderNo int64, amount, channel string) error {
	if orderNo <= 0 || channel == "" {
		return common.ErrInvalidParam
	}
	return nil
}
