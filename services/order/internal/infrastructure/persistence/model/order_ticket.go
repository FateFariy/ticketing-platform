package model

import "github.com/swiftbit/ticketing-platform/pkg/common"

// OrderTicket order_ticket 表行模型
type OrderTicket struct {
	common.Model
	OrderNo          int64          `gorm:"column:order_no;type:bigint"`
	UserId           int64          `gorm:"column:user_id;type:bigint"`
	ProgramId        int64          `gorm:"column:program_id;type:bigint"`
	TicketCategoryId int64          `gorm:"column:ticket_category_id;type:bigint"`
	SeatId           int64          `gorm:"column:seat_id;type:bigint"`
	SeatRow          int32          `gorm:"column:seat_row;type:int"`
	SeatCol          int32          `gorm:"column:seat_col;type:int"`
	Price            common.Decimal `gorm:"column:price;type:decimal(10,2)"`
	OrderStatus      int8           `gorm:"column:order_status;type:tinyint"`
}
