package api

import (
	"github.com/swiftbit/ticketing-platform/pkg/common"
)

// Validate 校验模拟渠道回调请求：交易号不能为空
func (r *PayNotifyReq) Validate() error {
	if r.TradeNo == "" {
		return common.ErrInvalidParam
	}
	return nil
}
