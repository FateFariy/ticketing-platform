package handler

import (
	"context"
	"net/http"

	"github.com/swiftbit/ticketing-platform/services/pay/api"
	"github.com/swiftbit/ticketing-platform/services/pay/internal/domain/logic"
)

// PayService 实现 api.HTTPServer，串起领域用例与 HTTP 接入
type PayService struct {
	payLogic logic.PayLogic
}

var _ api.HTTPServer = (*PayService)(nil)

// NewPayService 构造 HTTP 业务实现
func NewPayService(payLogic logic.PayLogic) *PayService {
	return &PayService{payLogic: payLogic}
}

// PayNotify 渠道回调：把渠道、原始请求体与请求头透传给领域用例
func (s *PayService) PayNotify(ctx context.Context, channel string, body []byte, headers http.Header) error {
	return s.payLogic.PayNotify(ctx, channel, body, headers)
}
