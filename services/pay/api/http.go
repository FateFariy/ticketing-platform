package api

import (
	"context"
	"net/http"

	"github.com/swiftbit/ticketing-platform/pkg/common"
)

// HTTPServer pay 服务 HTTP 接入层接口
type HTTPServer interface {
	// PayNotify 模拟渠道回调，供验收脚本触发支付回调链
	PayNotify(ctx context.Context, req *PayNotifyReq) error
}

// PayNotifyHandler POST /pay/notify —— 模拟渠道回调
func PayNotifyHandler(srv HTTPServer) http.HandlerFunc {
	return common.BindErrHandler(srv.PayNotify)
}
