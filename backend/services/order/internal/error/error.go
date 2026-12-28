// Package error 定义 order 服务专属错误码段（4xxx）
package error

import (
	"errors"

	"github.com/swiftbit/ticketing-platform/pkg/common"
)

var (
	ErrUnrecoverable         = errors.New("不可重试的 outbox 消息")
	ErrOrderNotFound         = common.NewBizError(4001, "订单不存在：%d")
	ErrOrderExist            = common.NewBizError(4002, "订单已存在")
	ErrOrderStatusInvalid    = common.NewBizError(4003, "订单状态流转非法：%d")
	ErrOrderCancelled        = common.NewBizError(4004, "订单已取消")
	ErrPayPriceNotEqual      = common.NewBizError(4005, "支付金额不符")
	ErrPurchaseLimitExceeded = common.NewBizError(4006, "超出限购数量")
	ErrOrderPriceMismatch    = common.NewBizError(4007, "下单价格不符")
	ErrMessageNotFound       = common.NewBizError(4008, "本地消息不存在：%s")
)
