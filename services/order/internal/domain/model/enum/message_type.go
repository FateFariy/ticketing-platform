package enum

// MsgType 本地消息类型
type MsgType int8

const (
	MsgTypeDelayCancel    MsgType = 1 // 延迟取消订单
	MsgTypeOrderCreated   MsgType = 2 // 创建订单受理与后台落库
	MsgTypeOrderCancelled MsgType = 3 // 订单取消事件
	MsgTypeOrderPaid      MsgType = 4 // 订单支付成功事件
	MsgTypeOrderRefunded  MsgType = 5 // 订单退款事件
)

const (
	EventOrderCancelled = "cancelled" // 取消事件名称
	EventOrderPaid      = "paid"      // 支付成功事件名称
	EventOrderRefunded  = "refunded"  // 退款事件名称
)
