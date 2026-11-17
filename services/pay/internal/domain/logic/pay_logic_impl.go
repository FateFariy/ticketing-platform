package logic

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	adapter "github.com/swiftbit/ticketing-platform/services/pay/internal/domain/adapter"
	adaptervo "github.com/swiftbit/ticketing-platform/services/pay/internal/domain/model/vo"
)

// PayLogicImpl 支付领域用例实现
type PayLogicImpl struct {
	factory  adapter.PayChannelFactory
	notifier adapter.OrderNotifier
	now      func() time.Time
}

var _ PayLogic = (*PayLogicImpl)(nil)

// NewPayLogic 构造支付用例
func NewPayLogic(factory adapter.PayChannelFactory, notifier adapter.OrderNotifier, now func() time.Time) *PayLogicImpl {
	return &PayLogicImpl{factory: factory, notifier: notifier, now: now}
}

// InitiatePay 发起第三方支付，通过 factory 路由到对应渠道
func (l *PayLogicImpl) InitiatePay(ctx context.Context, orderNo int64, amount, channel string) (*adaptervo.InitiatePayOutput, error) {
	if orderNo <= 0 || amount == "" || channel == "" {
		return nil, common.ErrInvalidParam
	}
	amountDec, err := common.NewFromString(amount)
	if err != nil {
		return nil, common.ErrInvalidParam
	}
	ch, err := l.factory.Get(channel)
	if err != nil {
		return nil, err
	}
	return ch.InitiatePay(ctx, &adaptervo.InitiatePayInput{OrderNo: orderNo, Amount: amountDec})
}

// PayNotify 处理渠道原始回调：factory.Get → ParseNotify 验签解析 → notifier.NotifyPaid
func (l *PayLogicImpl) PayNotify(ctx context.Context, channel string, rawBody []byte, headers http.Header) error {
	ch, err := l.factory.Get(channel)
	if err != nil {
		return err
	}
	event, err := ch.ParseNotify(ctx, rawBody, headers)
	if err != nil {
		return err
	}
	if err := l.notifier.NotifyPaid(ctx, event.OrderNo); err != nil {
		var bizErr *common.BizError
		if errors.As(err, &bizErr) {
			return bizErr
		}
		return common.ErrUnavailable.Wrap(err)
	}
	return nil
}

// CancelPay 关闭支付单，通过 factory 路由到对应渠道的 ClosePay
func (l *PayLogicImpl) CancelPay(ctx context.Context, orderNo int64, channel string) error {
	if orderNo <= 0 || channel == "" {
		return common.ErrInvalidParam
	}
	ch, err := l.factory.Get(channel)
	if err != nil {
		return err
	}
	return ch.ClosePay(ctx, &adaptervo.ClosePayInput{TradeNo: fmt.Sprintf("%d", orderNo)})
}

// RefundPay 发起退款，通过 factory 路由到对应渠道的 Refund
func (l *PayLogicImpl) RefundPay(ctx context.Context, orderNo int64, amount, channel string) error {
	if orderNo <= 0 || amount == "" || channel == "" {
		return common.ErrInvalidParam
	}
	amountDec, err := common.NewFromString(amount)
	if err != nil {
		return common.ErrInvalidParam
	}
	ch, err := l.factory.Get(channel)
	if err != nil {
		return err
	}
	_, err = ch.Refund(ctx, &adaptervo.RefundPayInput{OrderNo: orderNo, Amount: amountDec})
	return err
}
