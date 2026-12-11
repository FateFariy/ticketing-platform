package enum

// MsgStatus 本地消息状态
type MsgStatus int8

const (
	MsgStatusPending    MsgStatus = 0 // 已入库待投递
	MsgStatusDispatched MsgStatus = 1 // 已被抢占正在投递中，所有消息类型的瞬时中间态
	MsgStatusConsumed   MsgStatus = 2 // 投递成功
	MsgStatusFailed     MsgStatus = 3 // 投递失败待重试
)

// Dispatchable 判断消息是否处于可被抢占投递的状态
func (s MsgStatus) Dispatchable() bool {
	return s == MsgStatusPending || s == MsgStatusFailed
}
