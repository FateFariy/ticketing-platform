package channel

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	adapter "github.com/swiftbit/ticketing-platform/services/pay/internal/domain/adapter"
	adaptervo "github.com/swiftbit/ticketing-platform/services/pay/internal/domain/model/vo"
)

// MockPayChannel 用于本地开发和测试的 Mock 支付渠道实现
type MockPayChannel struct{}

var _ adapter.PayChannel = (*MockPayChannel)(nil)

// NewMockPayChannel 构造 Mock 支付渠道
func NewMockPayChannel() *MockPayChannel {
	return &MockPayChannel{}
}

// InitiatePay 生成 mock 交易号和 mock 支付链接
func (m *MockPayChannel) InitiatePay(ctx context.Context, in *adaptervo.InitiatePayInput) (*adaptervo.InitiatePayOutput, error) {
	tradeNo := fmt.Sprintf("%d_mock", in.OrderNo)
	payUrl := fmt.Sprintf("https://mock.pay.local/pay/%s", tradeNo)
	return &adaptervo.InitiatePayOutput{
		TradeNo: tradeNo,
		PayUrl:  payUrl,
	}, nil
}

// ParseNotify 解析 mock 渠道回调，从 JSON 中提取 tradeNo 并还原 orderNo
func (m *MockPayChannel) ParseNotify(ctx context.Context, rawBody []byte, headers http.Header) (*adaptervo.NotifyEvent, error) {
	var payload struct {
		TradeNo string `json:"tradeNo"`
		Amount  string `json:"amount"`
	}
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return nil, err
	}

	// tradeNo 格式为 "<orderNo>_mock"，去掉后缀解析出 orderNo
	orderNoStr := strings.TrimSuffix(payload.TradeNo, "_mock")
	orderNo, err := strconv.ParseInt(orderNoStr, 10, 64)
	if err != nil {
		return nil, err
	}

	amountDec, err := common.NewFromString(payload.Amount)
	if err != nil {
		return nil, err
	}

	return &adaptervo.NotifyEvent{
		OrderNo: orderNo,
		TradeNo: payload.TradeNo,
		Amount:  amountDec,
		Status:  "success",
	}, nil
}

// ClosePay 校验参数后直接返回 nil，mock 渠道不执行真实关单
func (m *MockPayChannel) ClosePay(ctx context.Context, in *adaptervo.ClosePayInput) error {
	if in.TradeNo == "" {
		return fmt.Errorf("tradeNo must not be empty")
	}
	return nil
}

// Refund 校验参数后返回空结果，mock 渠道不执行真实退款
func (m *MockPayChannel) Refund(ctx context.Context, in *adaptervo.RefundPayInput) (*adaptervo.RefundPayOutput, error) {
	if in.OrderNo <= 0 || in.Amount.IsZero() {
		return nil, fmt.Errorf("orderNo must be positive and amount must not be empty")
	}
	return &adaptervo.RefundPayOutput{}, nil
}
