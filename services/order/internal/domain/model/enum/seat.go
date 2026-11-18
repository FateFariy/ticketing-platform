// Package enum 定义 order 域的取值枚举
package enum

// SeatSelectType 锁座方式，与 program 侧枚举值对齐
type SeatSelectType int32

const (
	SeatSelectSpecified SeatSelectType = 1 // 指定座位锁定
	SeatSelectAdjacent  SeatSelectType = 2 // 自动连座锁定
)

// IsValid 判断是否为合法锁座方式
func (t SeatSelectType) IsValid() bool {
	switch t {
	case SeatSelectSpecified, SeatSelectAdjacent:
		return true
	default:
		return false
	}
}

// SeatOperateType 座位操作类型，与 program 侧枚举值对齐
type SeatOperateType int32

const (
	SeatOperateRelease SeatOperateType = 2 // 释放锁定座位
	SeatOperateConfirm SeatOperateType = 3 // 确认座位已售
	SeatOperateRefund  SeatOperateType = 4 // 退款回补已售座位
)

// IsValid 判断是否为合法座位操作
func (t SeatOperateType) IsValid() bool {
	switch t {
	case SeatOperateRelease, SeatOperateConfirm, SeatOperateRefund:
		return true
	default:
		return false
	}
}

// MessageType 把座位操作映射为 outbox 消息类型，非法操作返回 false
func (t SeatOperateType) MessageType() (MsgType, bool) {
	switch t {
	case SeatOperateRelease:
		return MsgTypeSeatRelease, true
	case SeatOperateConfirm:
		return MsgTypeSeatConfirm, true
	case SeatOperateRefund:
		return MsgTypeSeatReclaim, true
	default:
		return 0, false
	}
}
