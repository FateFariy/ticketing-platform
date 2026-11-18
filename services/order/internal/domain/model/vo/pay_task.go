package vo

import "github.com/swiftbit/ticketing-platform/pkg/common"

// PayTaskPayload 支付任务消息 payload，订单号、退款金额与渠道在写入任务时固化，派发时不再回查订单
type PayTaskPayload struct {
	OrderNo int64          `json:"orderNo"` // 订单号
	Amount  common.Decimal `json:"amount"`  // 退款金额，取消任务为 0
	Channel string         `json:"channel"` // 支付渠道
}
