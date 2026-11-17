package error

import "github.com/swiftbit/ticketing-platform/pkg/common"

// pay 服务错误码段 41xxx。
var (
	ErrPayNotFound         = common.NewBizError(4001, "支付单不存在")
	ErrPayStatus           = common.NewBizError(4002, "支付状态不允许此操作")
	ErrPayCreateFail       = common.NewBizError(4003, "创建支付单失败")
	ErrChannelNotSupported = common.NewBizError(4004, "不支持的支付渠道")
)
