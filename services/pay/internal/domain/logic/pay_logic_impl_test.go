package logic

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/services/pay/internal/domain/adapter"
)

type fakeNotifier struct {
	calls int
	err   error
}

var _ adapter.OrderNotifier = (*fakeNotifier)(nil)

func (f *fakeNotifier) NotifyPaid(_ context.Context, _ int64) error {
	f.calls++
	return f.err
}

func newTestLogic(notifier adapter.OrderNotifier) *PayLogicImpl {
	l, err := NewPayLogic(notifier, time.Now)
	if err != nil {
		panic(err)
	}
	return l
}

func TestInitiatePay(t *testing.T) {
	l := newTestLogic(&fakeNotifier{})
	payUrl, err := l.InitiatePay(context.Background(), 1001, "19.90", "mock")
	if err != nil {
		t.Fatalf("发起支付失败: %v", err)
	}
	if want := mockPayUrlPrefix + "1001"; payUrl != want {
		t.Errorf("支付链接 = %q，期望 %q", payUrl, want)
	}
	if _, err := l.InitiatePay(context.Background(), 0, "19.90", "mock"); !errors.Is(err, common.ErrInvalidParam) {
		t.Errorf("非法订单号应返回参数错误, 实际 %v", err)
	}
}

func TestPayNotify(t *testing.T) {
	bizErr := common.FromCode(4003, "订单状态流转非法")
	transportErr := errors.New("connection refused")

	tests := []struct {
		name     string
		tradeNo  string
		notifErr error
		wantErr  error
		wantCall int
	}{
		{name: "成功通知一次", tradeNo: "1001", wantCall: 1},
		{name: "业务错误原样上抛", tradeNo: "1001", notifErr: bizErr, wantErr: bizErr, wantCall: 1},
		{name: "传输错误映射不可用", tradeNo: "1001", notifErr: transportErr, wantErr: common.ErrUnavailable, wantCall: 1},
		{name: "非法交易号报错", tradeNo: "not-a-number", wantErr: common.NewBizError(41002, ""), wantCall: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			notifier := &fakeNotifier{err: tt.notifErr}
			gotErr := newTestLogic(notifier).PayNotify(context.Background(), tt.tradeNo)
			if notifier.calls != tt.wantCall {
				t.Errorf("通知调用次数 = %d, 期望 %d", notifier.calls, tt.wantCall)
			}
			if tt.wantErr == nil {
				if gotErr != nil {
					t.Errorf("期望无错误, 实际 %v", gotErr)
				}
				return
			}
			if !errors.Is(gotErr, tt.wantErr) {
				t.Errorf("错误 = %v, 期望匹配 %v", gotErr, tt.wantErr)
			}
		})
	}
}

func TestCancelPay(t *testing.T) {
	tests := []struct {
		name    string
		orderNo int64
		channel string
		wantErr error
	}{
		{name: "合法入参成功", orderNo: 1001, channel: "mock"},
		{name: "订单号为 0 返回参数错误", orderNo: 0, channel: "mock", wantErr: common.ErrInvalidParam},
		{name: "订单号为负数返回参数错误", orderNo: -1, channel: "mock", wantErr: common.ErrInvalidParam},
		{name: "渠道为空返回参数错误", orderNo: 1001, channel: "", wantErr: common.ErrInvalidParam},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotErr := newTestLogic(&fakeNotifier{}).CancelPay(context.Background(), tt.orderNo, tt.channel)
			if tt.wantErr == nil {
				if gotErr != nil {
					t.Errorf("期望无错误, 实际 %v", gotErr)
				}
				return
			}
			if !errors.Is(gotErr, tt.wantErr) {
				t.Errorf("错误 = %v, 期望匹配 %v", gotErr, tt.wantErr)
			}
		})
	}
}

func TestRefundPay(t *testing.T) {
	tests := []struct {
		name    string
		orderNo int64
		amount  string
		channel string
		wantErr error
	}{
		{name: "合法入参成功", orderNo: 1001, amount: "19.90", channel: "mock"},
		{name: "订单号为 0 返回参数错误", orderNo: 0, amount: "19.90", channel: "mock", wantErr: common.ErrInvalidParam},
		{name: "订单号为负数返回参数错误", orderNo: -1, amount: "19.90", channel: "mock", wantErr: common.ErrInvalidParam},
		{name: "渠道为空返回参数错误", orderNo: 1001, amount: "19.90", channel: "", wantErr: common.ErrInvalidParam},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotErr := newTestLogic(&fakeNotifier{}).RefundPay(context.Background(), tt.orderNo, tt.amount, tt.channel)
			if tt.wantErr == nil {
				if gotErr != nil {
					t.Errorf("期望无错误, 实际 %v", gotErr)
				}
				return
			}
			if !errors.Is(gotErr, tt.wantErr) {
				t.Errorf("错误 = %v, 期望匹配 %v", gotErr, tt.wantErr)
			}
		})
	}
}

func TestNewPayLogicNilDeps(t *testing.T) {
	if _, err := NewPayLogic(nil, time.Now); err == nil {
		t.Error("通知端口为空应返回错误")
	}
	if _, err := NewPayLogic(&fakeNotifier{}, nil); err == nil {
		t.Error("时钟为空应返回错误")
	}
}
