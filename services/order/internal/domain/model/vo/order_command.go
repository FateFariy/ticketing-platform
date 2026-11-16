// Package vo 定义订单领域值对象
package vo

import "github.com/swiftbit/ticketing-platform/pkg/common"

// OrderCommand 创建订单命令
type OrderCommand struct {
	UserId           int64
	ProgramId        int64
	TicketCategoryId int64
	Type             int32 // 1 指定座位 2 自动连座
	SeatIds          []int64
	Count            int64
	Price            common.Decimal // 座位单价（元）
	TicketUserIds    []int64
}

// SeatSelection 锁座入参，Identifier 为订单号
type SeatSelection struct {
	UserId           int64
	ProgramId        int64
	TicketCategoryId int64
	Type             int32
	SeatIds          []int64
	Count            int64
	Price            common.Decimal
	Identifier       string
}

// LockedSeat 锁座结果中的座位信息
type LockedSeat struct {
	SeatId           int64
	RowNo            int32
	ColNo            int32
	Price            common.Decimal
	TicketCategoryId int64
}
