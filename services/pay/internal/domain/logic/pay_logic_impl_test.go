package logic

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	adapter "github.com/swiftbit/ticketing-platform/services/pay/internal/domain/adapter"
	adaptervo "github.com/swiftbit/ticketing-platform/services/pay/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/pay/internal/error"
)

// --- fake 实现 ---

type fakeNotifier struct {
	calls    int
	orderNos []int64
	err      error
}

var _ adapter.OrderNotifier = (*fakeNotifier)(nil)

func (f *fakeNotifier) NotifyPaid(_ context.Context, orderNo int64) error {
	f.calls++
	f.orderNos = append(f.orderNos, orderNo)
	return f.err
}

type fakePayChannel struct {
	initiateOutput *adaptervo.InitiatePayOutput
	initiateErr    error
	notifyEvent    *adaptervo.NotifyEvent
	notifyErr      error
	closeErr       error
	refundErr      error
}

var _ adapter.PayChannel = (*fakePayChannel)(nil)

func (f *fakePayChannel) InitiatePay(_ context.Context, in *adaptervo.InitiatePayInput) (*adaptervo.InitiatePayOutput, error) {
	if f.initiateErr != nil {
		return nil, f.initiateErr
	}
	return f.initiateOutput, nil
}

func (f *fakePayChannel) ParseNotify(_ context.Context, rawBody []byte, headers http.Header) (*adaptervo.NotifyEvent, error) {
	if f.notifyErr != nil {
		return nil, f.notifyErr
	}
	return f.notifyEvent, nil
}

func (f *fakePayChannel) ClosePay(_ context.Context, in *adaptervo.ClosePayInput) error {
	return f.closeErr
}

func (f *fakePayChannel) Refund(_ context.Context, in *adaptervo.RefundPayInput) (*adaptervo.RefundPayOutput, error) {
	if f.refundErr != nil {
		return nil, f.refundErr
	}
	return &adaptervo.RefundPayOutput{}, nil
}

type fakePayChannelFactory struct {
	channels map[string]*fakePayChannel
	err      error
}

var _ adapter.PayChannelFactory = (*fakePayChannelFactory)(nil)

func newFakeFactory() *fakePayChannelFactory {
	return &fakePayChannelFactory{channels: make(map[string]*fakePayChannel)}
}

func (f *fakePayChannelFactory) register(channel string, ch *fakePayChannel) {
	f.channels[channel] = ch
}

func (f *fakePayChannelFactory) Get(channel string) (adapter.PayChannel, error) {
	if f.err != nil {
		return nil, f.err
	}
	ch, ok := f.channels[channel]
	if !ok {
		return nil, errorx.ErrChannelNotSupported
	}
	return ch, nil
}

// --- 测试辅助 ---

func newTestLogic(factory adapter.PayChannelFactory, notifier adapter.OrderNotifier) *PayLogicImpl {
	return NewPayLogic(factory, notifier, time.Now)
}

// --- TestInitiatePay ---

func TestInitiatePay(t *testing.T) {
	factory := newFakeFactory()
	fakeCh := &fakePayChannel{
		initiateOutput: &adaptervo.InitiatePayOutput{
			TradeNo: "123_mock",
			PayUrl:  "https://mock.pay.local/pay/123_mock",
		},
	}
	factory.register("mock", fakeCh)
	l := newTestLogic(factory, &fakeNotifier{})

	// 合法 orderNo + 已注册 channel → 返回 fake output
	out, err := l.InitiatePay(context.Background(), 1001, "19.90", "mock")
	if err != nil {
		t.Fatalf("发起支付失败: %v", err)
	}
	if out.TradeNo != "123_mock" {
		t.Errorf("TradeNo = %q, 期望 %q", out.TradeNo, "123_mock")
	}
	if out.PayUrl != "https://mock.pay.local/pay/123_mock" {
		t.Errorf("PayUrl = %q, 期望 %q", out.PayUrl, "https://mock.pay.local/pay/123_mock")
	}

	// 非法 orderNo → ErrInvalidParam
	if _, err := l.InitiatePay(context.Background(), 0, "19.90", "mock"); !errors.Is(err, common.ErrInvalidParam) {
		t.Errorf("非法订单号应返回参数错误, 实际 %v", err)
	}

	// 未注册 channel → ErrChannelNotSupported
	if _, err := l.InitiatePay(context.Background(), 1001, "19.90", "unknown"); !errors.Is(err, errorx.ErrChannelNotSupported) {
		t.Errorf("未注册渠道应返回不支持错误, 实际 %v", err)
	}
}

// --- TestPayNotify ---

func TestPayNotify(t *testing.T) {
	bizErr := common.FromCode(4003, "订单状态流转非法")
	transportErr := errors.New("connection refused")
	parseErr := errors.New("验签失败")

	factory := newFakeFactory()
	fakeCh := &fakePayChannel{
		notifyEvent: &adaptervo.NotifyEvent{OrderNo: 2002, TradeNo: "tx_abc", Amount: common.RequireFromString("19.90")},
	}
	factory.register("mock", fakeCh)

	t.Run("ParseNotify 成功 + notifier 成功 → notifier 被调用且 orderNo 来自 NotifyEvent", func(t *testing.T) {
		notifier := &fakeNotifier{}
		l := newTestLogic(factory, notifier)
		headers := http.Header{}
		headers.Set("X-Sign", "ok")
		err := l.PayNotify(context.Background(), "mock", []byte(`{}`), headers)
		if err != nil {
			t.Fatalf("期望无错误, 实际 %v", err)
		}
		if notifier.calls != 1 {
			t.Fatalf("notifier 调用次数 = %d, 期望 1", notifier.calls)
		}
		if len(notifier.orderNos) != 1 || notifier.orderNos[0] != 2002 {
			t.Errorf("notifier.OrderNo = %v, 期望 [2002] (来自 NotifyEvent.OrderNo)", notifier.orderNos)
		}
	})

	t.Run("ParseNotify 返回错误 → error 原样上抛", func(t *testing.T) {
		errFactory := newFakeFactory()
		errFactory.register("mock", &fakePayChannel{notifyErr: parseErr})
		notifier := &fakeNotifier{}
		l := newTestLogic(errFactory, notifier)
		err := l.PayNotify(context.Background(), "mock", []byte(`{}`), http.Header{})
		if !errors.Is(err, parseErr) {
			t.Errorf("错误 = %v, 期望匹配 parseErr", err)
		}
		if notifier.calls != 0 {
			t.Errorf("notifier 不应被调用, 实际调用 %d 次", notifier.calls)
		}
	})

	t.Run("notifier 返回 BizError → 原样上抛", func(t *testing.T) {
		notifier := &fakeNotifier{err: bizErr}
		l := newTestLogic(factory, notifier)
		err := l.PayNotify(context.Background(), "mock", []byte(`{}`), http.Header{})
		if !errors.Is(err, bizErr) {
			t.Errorf("错误 = %v, 期望匹配 bizErr", err)
		}
	})

	t.Run("notifier 返回传输错误 → ErrUnavailable 包装", func(t *testing.T) {
		notifier := &fakeNotifier{err: transportErr}
		l := newTestLogic(factory, notifier)
		err := l.PayNotify(context.Background(), "mock", []byte(`{}`), http.Header{})
		if !errors.Is(err, common.ErrUnavailable) {
			t.Errorf("错误 = %v, 期望被 ErrUnavailable 包装", err)
		}
	})

	t.Run("未注册 channel → ErrChannelNotSupported", func(t *testing.T) {
		notifier := &fakeNotifier{}
		l := newTestLogic(newFakeFactory(), notifier)
		err := l.PayNotify(context.Background(), "unknown", []byte(`{}`), http.Header{})
		if !errors.Is(err, errorx.ErrChannelNotSupported) {
			t.Errorf("未注册渠道应返回不支持错误, 实际 %v", err)
		}
		if notifier.calls != 0 {
			t.Errorf("notifier 不应被调用, 实际调用 %d 次", notifier.calls)
		}
	})
}

// --- TestCancelPay ---

func TestCancelPay(t *testing.T) {
	factory := newFakeFactory()
	factory.register("mock", &fakePayChannel{})
	l := newTestLogic(factory, &fakeNotifier{})

	t.Run("合法入参 + 已注册 channel → 成功", func(t *testing.T) {
		if err := l.CancelPay(context.Background(), 1001, "mock"); err != nil {
			t.Errorf("期望无错误, 实际 %v", err)
		}
	})

	t.Run("订单号 0 → ErrInvalidParam", func(t *testing.T) {
		if err := l.CancelPay(context.Background(), 0, "mock"); !errors.Is(err, common.ErrInvalidParam) {
			t.Errorf("错误 = %v, 期望 ErrInvalidParam", err)
		}
	})

	t.Run("订单号负数 → ErrInvalidParam", func(t *testing.T) {
		if err := l.CancelPay(context.Background(), -1, "mock"); !errors.Is(err, common.ErrInvalidParam) {
			t.Errorf("错误 = %v, 期望 ErrInvalidParam", err)
		}
	})

	t.Run("channel 空 → ErrInvalidParam", func(t *testing.T) {
		if err := l.CancelPay(context.Background(), 1001, ""); !errors.Is(err, common.ErrInvalidParam) {
			t.Errorf("错误 = %v, 期望 ErrInvalidParam", err)
		}
	})

	t.Run("未注册 channel → ErrChannelNotSupported", func(t *testing.T) {
		if err := l.CancelPay(context.Background(), 1001, "unknown"); !errors.Is(err, errorx.ErrChannelNotSupported) {
			t.Errorf("错误 = %v, 期望 ErrChannelNotSupported", err)
		}
	})
}

// --- TestRefundPay ---

func TestRefundPay(t *testing.T) {
	factory := newFakeFactory()
	factory.register("mock", &fakePayChannel{})
	l := newTestLogic(factory, &fakeNotifier{})

	t.Run("合法入参 + 已注册 channel → 成功", func(t *testing.T) {
		if err := l.RefundPay(context.Background(), 1001, "19.90", "mock"); err != nil {
			t.Errorf("期望无错误, 实际 %v", err)
		}
	})

	t.Run("订单号 0 → ErrInvalidParam", func(t *testing.T) {
		if err := l.RefundPay(context.Background(), 0, "19.90", "mock"); !errors.Is(err, common.ErrInvalidParam) {
			t.Errorf("错误 = %v, 期望 ErrInvalidParam", err)
		}
	})

	t.Run("订单号负数 → ErrInvalidParam", func(t *testing.T) {
		if err := l.RefundPay(context.Background(), -1, "19.90", "mock"); !errors.Is(err, common.ErrInvalidParam) {
			t.Errorf("错误 = %v, 期望 ErrInvalidParam", err)
		}
	})

	t.Run("amount 空 → ErrInvalidParam", func(t *testing.T) {
		if err := l.RefundPay(context.Background(), 1001, "", "mock"); !errors.Is(err, common.ErrInvalidParam) {
			t.Errorf("错误 = %v, 期望 ErrInvalidParam", err)
		}
	})

	t.Run("channel 空 → ErrInvalidParam", func(t *testing.T) {
		if err := l.RefundPay(context.Background(), 1001, "19.90", ""); !errors.Is(err, common.ErrInvalidParam) {
			t.Errorf("错误 = %v, 期望 ErrInvalidParam", err)
		}
	})

	t.Run("未注册 channel → ErrChannelNotSupported", func(t *testing.T) {
		if err := l.RefundPay(context.Background(), 1001, "19.90", "unknown"); !errors.Is(err, errorx.ErrChannelNotSupported) {
			t.Errorf("错误 = %v, 期望 ErrChannelNotSupported", err)
		}
	})
}
