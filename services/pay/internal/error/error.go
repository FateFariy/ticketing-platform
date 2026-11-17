package error

import "github.com/swiftbit/ticketing-platform/pkg/common"

// pay 服务错误码段 41xxx。
var (
	ErrPayNotFound   = common.NewBizError(41001, "支付单不存在")
	ErrPayStatus     = common.NewBizError(41002, "支付状态不允许此操作")
	ErrPayCreateFail = common.NewBizError(41003, "创建支付单失败")
)
