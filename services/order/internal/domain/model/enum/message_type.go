package enum

// MsgType 本地消息类型
type MsgType int8

const (
	MsgTypeDelayCancel MsgType = 1 // 延迟取消订单
	MsgTypeSeatRelease MsgType = 2 // 取消订单释放锁定座位
	MsgTypeSeatConfirm MsgType = 3 // 支付成功确认已售座位
	MsgTypeSeatReclaim MsgType = 4 // 退款成功回补已售座位
)
