package vo

import (
	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
)

// SeatSelection 锁座入参
type SeatSelection struct {
	OrderNo          int64
	UserId           int64
	ProgramId        int64
	TicketCategoryId int64
	Type             enum.SeatSelectType
	SeatIds          []int64
	Count            int64
	Price            common.Decimal
}

// LockedSeat 锁座结果中的座位信息
type LockedSeat struct {
	SeatId           int64          `json:"seatId"`           // 座位 ID
	RowNo            int32          `json:"rowNo"`            // 排号
	ColNo            int32          `json:"colNo"`            // 列号
	Price            common.Decimal `json:"price"`            // 座位单价（元）
	TicketCategoryId int64          `json:"ticketCategoryId"` // 票档 ID
}
