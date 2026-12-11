// Package enum 定义 order 域的取值枚举
package enum

import (
	"strconv"
)

// SeatSelectType 锁座方式，与 program 侧枚举值对齐
type SeatSelectType int32

const (
	SeatSelectSpecified SeatSelectType = 1 // 指定座位锁定
	SeatSelectRandom    SeatSelectType = 2 // 随机分配锁定
)

// IsValid 判断是否为合法锁座方式
func (t SeatSelectType) IsValid() bool {
	switch t {
	case SeatSelectSpecified, SeatSelectRandom:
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

// MessageType 把座位操作映射为 outbox 消息类型
func (t SeatOperateType) MessageType() MsgType {
	switch t {
	case SeatOperateRelease:
		return MsgTypeOrderCancelled
	case SeatOperateConfirm:
		return MsgTypeOrderPaid
	case SeatOperateRefund:
		return MsgTypeOrderRefunded
	default:
		panic("未知的 SeatOperateType: " + strconv.Itoa(int(t)))
	}
}
