// Package enum 定义 program 域的取值枚举
package enum

// SeatSelectType 锁座方式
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

// SeatOperateType 座位操作类型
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
